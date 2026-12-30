package httpapi

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"food4agent/apps/server/internal/config"
	"food4agent/apps/server/internal/database"
	"golang.org/x/crypto/bcrypt"
)

func testHandler(t *testing.T) http.Handler {
	t.Helper()
	handler, _ := testApp(t)
	return handler
}

func testApp(t *testing.T) (http.Handler, string) {
	t.Helper()
	var cfg config.Config
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	if err := database.Migrate(db); err != nil {
		t.Fatalf("迁移测试库失败: %v", err)
	}
	t.Cleanup(func() {
		if err := database.Close(db); err != nil {
			t.Errorf("关闭测试库失败: %v", err)
		}
	})
	root := filepath.Join(dir, "skills")
	webFS := fstest.MapFS{
		"public/geo/cases/demo/index.html": &fstest.MapFile{Data: []byte("<html>public</html>")},
		"public/index.html":                &fstest.MapFile{Data: []byte("<html>public</html>")},
		"public/wiki/index.html":           &fstest.MapFile{Data: []byte("<title>WIKITITLE</title><main>WIKICONTENT</main>")},
		"public/assets/app.js":             &fstest.MapFile{Data: []byte("console.log('app')")},
		"admin/index.html":                 &fstest.MapFile{Data: []byte("<html>admin</html>")},
	}
	cfg.Addr = ":8000"
	cfg.DatabasePath = filepath.Join(dir, "test.db")
	cfg.SkillRoot = root
	cfg.AdminPasswordHash = adminHashForTest(t, "test-admin-password")
	cfg.EncryptionKey = "test-key"
	return New(cfg, db, webFS), root
}

func TestHealthz(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	testHandler(t).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("healthz status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("content type = %q", got)
	}
	if body := recorder.Body.String(); body != `{"success":true,"message":"","data":{"status":"ok"}}` {
		t.Fatalf("unexpected body: %s", body)
	}
}

func TestFrontendFallbacks(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{path: "/", want: "public"},
		{path: "/api", want: "public"},
		{path: "/api/docs", want: "public"},
		{path: "/api/docs?id=resize", want: "public"},
		{path: "/app/settings", want: "public"},
		{path: "/admin/", want: "admin"},
		{path: "/admin/users", want: "admin"},
		{path: "/assets/app.js", want: "console.log('app')"},
	}

	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			testHandler(t).ServeHTTP(recorder, request)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d", recorder.Code)
			}
			if body := recorder.Body.String(); !strings.Contains(body, test.want) {
				t.Fatalf("body %q does not contain %q", body, test.want)
			}
		})
	}
}

func TestUnknownAPI(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/backend-api/unknown", nil)
	testHandler(t).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
	if body := recorder.Body.String(); body != `{"success":false,"message":"接口不存在","data":{}}` {
		t.Fatalf("unexpected body: %s", body)
	}
}

func TestGeoFrontendAndLegacyEffectRedirect(t *testing.T) {
	handler := testHandler(t)
	for _, path := range []string{"/geo", "/geo/orders", "/geo/cases", "/geo/cases/demo", "/geo/effect/0123456789abcdef"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "public") {
			t.Fatalf("geo path %s status = %d body = %q", path, recorder.Code, recorder.Body.String())
		}
	}
	for _, path := range []string{"/geo/cases/unknown", "/geo/other", "/geo/effect/bad"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != 404 {
			t.Fatalf("%s: got %d", path, recorder.Code)
		}
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/effect/0123456789abcdef", nil))
	if recorder.Code != http.StatusMovedPermanently || recorder.Header().Get("Location") != "/geo/effect/0123456789abcdef" {
		t.Fatalf("legacy effect status = %d location = %q", recorder.Code, recorder.Header().Get("Location"))
	}
}

func TestHealthzRejectsUnsupportedMethod(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	testHandler(t).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusMethodNotAllowed)
	}
	if body := recorder.Body.String(); body != `{"success":false,"message":"请求方法不支持","data":{}}` {
		t.Fatalf("unexpected body: %s", body)
	}
}

func testCatalog(t *testing.T) http.Handler {
	h := testHandler(t)
	cookies := loginAdmin(t, h)
	pack := zipBytes(t, map[string]string{"SKILL.md": "---\nname: demo\ndescription: 图片检索\n---\n"})
	if r := sendPublic(t, h, cookies[0].String(), adminSkills+"/import", "demo", "images", pack); r.Code != 200 {
		t.Fatal(r.Body)
	}
	return h
}
func TestRegistryFiles(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/registry/skills/demo/SKILL.md", nil)
	testCatalog(t).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "name: demo") {
		t.Fatalf("status = %d, body = %q", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("cache control = %q", got)
	}
	if got := recorder.Header().Get("Content-Type"); got != "text/markdown; charset=utf-8" {
		t.Fatalf("content type = %q", got)
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/registry/skills/missing/SKILL.md", nil)
	testHandler(t).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("missing registry status = %d", recorder.Code)
	}
}

func TestWellKnownIndexIsNotTheSitePage(t *testing.T) {
	handler := testHandler(t)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/.well-known/agent-skills/index.json", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"skills":[]`) {
		t.Fatalf("status = %d body = %q", recorder.Code, recorder.Body.String())
	}
	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/.well-known/agent-skills/missing.json", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound || strings.Contains(recorder.Body.String(), "<html>") {
		t.Fatalf("missing status = %d body = %q", recorder.Code, recorder.Body.String())
	}
}

func TestWikiPages(t *testing.T) {
	handler := testHandler(t)
	for target, want := range map[string]string{
		"/wiki":                         "food4agent Wiki",
		"/wiki/":                        "food4agent Wiki",
		"/wiki/install-public-skills":   "在项目目录安装",
		"/wiki/install-public-skills/":  "在项目目录安装",
		"/wiki/update-installed-skills": "备份并重新安装",
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
		if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), want) {
			t.Fatalf("%s: status = %d body = %q", target, recorder.Code, recorder.Body.String())
		}
		if recorder.Header().Get("Cache-Control") != "no-cache" || !strings.HasPrefix(recorder.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("%s: headers = %v", target, recorder.Header())
		}
	}
	for _, target := range []string{"/wiki/missing", "/wiki/install-public-skills/missing", "/wiki/.."} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("%s: status = %d", target, recorder.Code)
		}
	}
}

func TestAgentAPI(t *testing.T) {
	handler := testCatalog(t)
	cookie := registerAccount(t, handler, "api-user", "password-test")
	token := createSkillKey(t, handler, cookie)
	auth := "Bearer " + token
	const search = "/api/search?q=图片"
	for _, target := range []struct{ method, path string }{
		{"GET", search}, {"POST", "/api/resize"}, {"POST", "/api/email"},
	} {
		for _, credential := range []string{"", cookie, "Bearer invalid"} {
			got := callJSON(handler, target.method, target.path, "", credential)
			if got.Code != http.StatusUnauthorized || got.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatalf("%s without valid token: %d", target.path, got.Code)
			}
		}
	}
	recorder := getSkillFile(t, handler, search, auth)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "demo") {
		t.Fatalf("search status = %d body = %q", recorder.Code, recorder.Body.String())
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 2))); err != nil {
		t.Fatal(err)
	}
	recorder = httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/resize?size=2", &buf)
	request.Header.Set("Content-Type", "image/png")
	request.Header.Set("Authorization", auth)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"width":2`) {
		t.Fatalf("resize status = %d body = %q", recorder.Code, recorder.Body.String())
	}
	recorder = callJSON(handler, "POST", "/api/email", `{"to":"you@example.com","subject":"你好","body":"正文"}`, auth)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"sent":false`) {
		t.Fatalf("email status = %d body = %q", recorder.Code, recorder.Body.String())
	}
	revokeSkillKey(t, handler, cookie)
	if got := getSkillFile(t, handler, search, auth); got.Code != http.StatusUnauthorized {
		t.Fatalf("old token after reset: %d", got.Code)
	}
	if got := getSkillFile(t, handler, search, "Bearer "+createSkillKey(t, handler, cookie)); got.Code != http.StatusOK {
		t.Fatalf("new token after reset: %d", got.Code)
	}
	for _, path := range []string{"/api/openapi.json", "/api/docs/unknown", "/api/unknown", "/backend-api/unknown"} {
		recorder = httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("unknown %s status = %d", path, recorder.Code)
		}
	}
}

func adminHashForTest(t *testing.T, password string) []byte {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return hash
}
