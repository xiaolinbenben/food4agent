package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"food4agent/apps/server/internal/config"
	"food4agent/apps/server/internal/database"
)

const adminSkills = "/backend-api/admin/skills"

func publicTestServer(t *testing.T, assets fs.FS) (http.Handler, string, func(string) http.Handler) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Config{DatabasePath: filepath.Join(dir, "app.db"), EncryptionKey: "test"}
	db, err := database.Open(cfg.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close(db) })
	if err = database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	hashes := map[string][]byte{"test-secret": adminHashForTest(t, "test-secret"), "rotated": adminHashForTest(t, "rotated")}
	start := func(password string) http.Handler {
		cfg.AdminPasswordHash = hashes[password]
		return New(cfg, db, assets)
	}
	h := start("test-secret")
	login := callJSON(h, "POST", "/backend-api/admin/login", `{"username":"admin","password":"test-secret"}`, "")
	if login.Code != 200 {
		t.Fatal(login.Body)
	}
	return h, login.Result().Cookies()[0].String(), start
}

func sendPublic(t *testing.T, h http.Handler, cookie, path, name, category string, zip []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	w.WriteField("name", name)
	w.WriteField("categoryId", category)
	f, err := w.CreateFormFile("file", "upload.zip")
	if err != nil {
		t.Fatal(err)
	}
	f.Write(zip)
	w.Close()
	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Cookie", cookie)
	out := httptest.NewRecorder()
	h.ServeHTTP(out, req)
	return out
}

func TestPublicLifecycle(t *testing.T) {
	h, cookie, restart := publicTestServer(t, fstest.MapFS{"public/index.html": &fstest.MapFile{Data: []byte("home")}, "public/registry/skills/long-name/SKILL.md": &fstest.MapFile{Data: []byte("legacy")}})
	if callJSON(h, "POST", adminSkills, "", "").Code != 401 {
		t.Fatal("unauthenticated upload allowed")
	}
	if getSkillFile(t, restart("rotated"), adminSkills, cookie).Code != 401 {
		t.Fatal("old password session valid")
	}
	if getSkillFile(t, restart(""), adminSkills, cookie).Code != 503 {
		t.Fatal("missing password")
	}
	name := "public-skill-with-a-name-longer-than-32"
	detail := adminSkills + "/" + name
	registry := "/registry/skills/" + name + "/"
	page := "/skills/" + name
	auth := "Bearer " + createSkillKey(t, h, registerAccount(t, h, "reader", "password-reader"))
	check := func(path string, status int, want string) {
		t.Helper()
		credential := cookie
		if strings.HasPrefix(path, "/api/search?") {
			credential = auth
		}
		got := getSkillFile(t, h, path, credential)
		if got.Code != status || !strings.Contains(got.Body.String(), want) {
			t.Fatalf("GET %s: %d %s", path, got.Code, got.Body)
		}
	}
	post := func(action, body string) {
		t.Helper()
		got := callJSON(h, "POST", detail+"/"+action, body, cookie)
		if got.Code != 200 {
			t.Fatalf("%s: %d %s", action, got.Code, got.Body)
		}
	}
	pack := func(body string) []byte {
		return zipBytes(t, map[string]string{
			"SKILL.md":      "---\nname: " + name + "\ndescription: >\n  测试\n  简介\n---\n" + body,
			"manifest.json": "original", "脚本/index.html": "<script></script>",
		})
	}
	check("/registry/skills/long-name/SKILL.md", 404, "")
	check("/registry/skills.json", 200, `"skills":[]`)
	if got := sendPublic(t, h, cookie, adminSkills, name, "office", pack("v1")); got.Code != 200 {
		t.Fatal(got.Body)
	}
	check(detail, 200, `"status":"draft"`)
	check(detail, 200, `"dirty":true`)
	check(page, 404, "")
	check(registry+"SKILL.md", 404, "")
	post("publish", "")
	check(detail, 200, `"status":"published"`)
	check(page, 200, "home")
	check(registry+"SKILL.md", 200, "v1")
	var paginated struct {
		Skills []struct {
			Name string `json:"name"`
		} `json:"skills"`
		Pagination struct {
			Page      int   `json:"page"`
			PageSize  int   `json:"page_size"`
			PageCount int64 `json:"page_count"`
			Total     int64 `json:"total"`
		} `json:"pagination"`
	}
	if got := getSkillFile(t, h, "/registry/skills.json?page=1&size=1", ""); got.Code != 200 || json.Unmarshal(got.Body.Bytes(), &paginated) != nil || len(paginated.Skills) != 1 || paginated.Skills[0].Name != name || paginated.Pagination.Page != 1 || paginated.Pagination.PageSize != 1 || paginated.Pagination.PageCount != 1 || paginated.Pagination.Total != 1 {
		t.Fatalf("invalid paginated registry response: %s", got.Body)
	}
	if got := getSkillFile(t, h, "/registry/skills.json?page=999&size=1", ""); got.Code != 200 || json.Unmarshal(got.Body.Bytes(), &paginated) != nil || paginated.Pagination.Page != 1 || len(paginated.Skills) != 1 {
		t.Fatalf("out-of-range page was not clamped: %s", got.Body)
	}
	checkRelease := func() string {
		t.Helper()
		var manifest struct{ Name, Version string }
		raw := getSkillFile(t, h, registry+"manifest.json", "")
		if err := json.Unmarshal(raw.Body.Bytes(), &manifest); err != nil || manifest.Name != name || len(manifest.Version) != 12 {
			t.Fatalf("invalid manifest: %s", raw.Body)
		}
		check("/registry/skills.json", 200, `"version":"`+manifest.Version+`"`)
		url := archiveRoot + name + ".zip"
		zip := getSkillFile(t, h, url, "")
		if zip.Code != 200 || !bytes.HasPrefix(zip.Body.Bytes(), []byte("PK")) {
			t.Fatal("invalid public ZIP")
		}
		digest := fmt.Sprintf("sha256:%x", sha256.Sum256(zip.Body.Bytes()))
		check("/registry/skills.json", 200, digest)
		for _, prefix := range []string{"", page} {
			var doc discoveryDocument
			index := getSkillFile(t, h, prefix+archiveRoot+"index.json", "")
			if err := json.Unmarshal(index.Body.Bytes(), &doc); err != nil || len(doc.Skills) != 1 || doc.Skills[0].URL != url || doc.Skills[0].Digest != digest || doc.Skills[0].Name != name {
				t.Fatalf("invalid discovery: %s", index.Body)
			}
		}
		return manifest.Version
	}
	firstVersion := checkRelease()
	check(registry+"manifest.json", 200, "sha256")
	check(registry+"manifest.json?raw=1", 200, "original")
	check("/api/search?q=测试", 200, name)
	if got := getSkillFile(t, h, registry+"脚本/index.html", ""); got.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatal(got.Header())
	}
	if got := sendPublic(t, h, cookie, detail+"/upload", name, "images", pack("v2")); got.Code != 200 {
		t.Fatal(got.Body)
	}
	check(detail, 200, `"status":"published"`)
	check(detail, 200, `"dirty":true`)
	check(detail+"/file?path=SKILL.md", 200, "v2")
	check(registry+"SKILL.md", 200, "v1")
	post("update", `{"summary":"新简介","categoryId":"images"}`)
	check(detail, 200, `"status":"published"`)
	check(detail, 200, `"status":"修改"`)
	check(registry+"SKILL.md", 200, "v1")
	check("/api/search?q=新简介", 200, `"total":0`)
	post("publish", "")
	h = restart("test-secret")
	if checkRelease() == firstVersion {
		t.Fatal("content changed without a new release version")
	}
	check(registry+"SKILL.md", 200, "v2")
	check("/api/search?q=新简介", 200, name)
	check(detail+"/versions", 200, `"id":2`)
	for _, action := range []string{"unpublish", "delete", "restore", "rollback"} {
		if got := callJSON(h, "POST", detail+"/"+action, "{}", cookie); got.Code != 404 {
			t.Fatalf("removed action %s: %d %s", action, got.Code, got.Body)
		}
	}
	for i := 0; i < 12; i++ {
		post("update", fmt.Sprintf(`{"summary":"revision %d","categoryId":"office"}`, i))
		post("publish", "")
	}
	var versions struct{ Data []any }
	json.Unmarshal(getSkillFile(t, h, detail+"/versions", cookie).Body.Bytes(), &versions)
	if len(versions.Data) != 10 {
		t.Fatalf("retained %d versions", len(versions.Data))
	}
	check(registry+"SKILL.md", 200, "v2")
}

func TestBatchImport(t *testing.T) {
	h, cookie, restart := publicTestServer(t, fstest.MapFS{})
	pack := zipBytes(t, map[string]string{"SKILL.md": "---\nname: sample\ndescription: 示例\n---\n"})
	for _, item := range []struct {
		name, category string
		code           int
		want           string
	}{
		{"wrong", "office", 400, "文件夹名称"},
		{"sample", "bad-category", 400, "分类"},
		{"sample", "office", 200, `"skipped":false`},
		{"sample", "office", 200, `"skipped":true`},
		{"sample", "images", 409, "未覆盖"},
	} {
		got := sendPublic(t, h, cookie, adminSkills+"/import", item.name, item.category, pack)
		if got.Code != item.code || !strings.Contains(got.Body.String(), item.want) {
			t.Fatalf("import %d %s", got.Code, got.Body)
		}
	}
	for _, handler := range []http.Handler{h, restart("test-secret")} {
		if got := getSkillFile(t, handler, "/registry/skills.json", ""); !strings.Contains(got.Body.String(), `"name":"sample"`) {
			t.Fatal(got.Body)
		}
	}
}

func TestPublicUploadValidation(t *testing.T) {
	h, cookie, _ := publicTestServer(t, fstest.MapFS{})
	md := "---\nname: sample\ndescription: test\n---\n"
	for _, files := range []map[string]string{
		{"SKILL.md": "---\nname: sample\n---"},
		{"SKILL.md": md, "../outside": "bad"},
		{"SKILL.md": md, ".secret": "bad"},
		{"SKILL.md": md, "/absolute": "bad"},
		{"SKILL.md": md, "dir": "bad", "dir/b": "bad"},
	} {
		got := sendPublic(t, h, cookie, adminSkills, "", "office", zipBytes(t, files))
		if got.Code != 400 {
			t.Fatalf("unsafe upload: %d %s", got.Code, got.Body)
		}
	}
	pkg := zipBytes(t, map[string]string{"sample/SKILL.md": md})
	for _, expected := range []int{200, 409} {
		got := sendPublic(t, h, cookie, adminSkills, "", "office", pkg)
		if got.Code != expected {
			t.Fatalf("create/duplicate: %d %s", got.Code, got.Body)
		}
	}
	for _, action := range []string{"update", "upload", "publish"} {
		if callJSON(h, "POST", adminSkills+"/sample/"+action, "{}", "").Code != 401 {
			t.Fatal("unprotected admin route", action)
		}
	}
}
