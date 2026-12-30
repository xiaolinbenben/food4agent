package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"food4agent/apps/server/internal/config"
	"food4agent/apps/server/internal/database"
	"food4agent/apps/server/internal/model"
)

func TestOperationsAndWiki(t *testing.T) {
	cfg := config.Config{AgentToken: strings.Repeat("x", 32), DatabasePath: filepath.Join(t.TempDir(), "test.db"), EncryptionKey: "key", AdminPasswordHash: adminHashForTest(t, "pass")}
	db, err := database.Open(cfg.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close(db)
	if err = database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	h := New(cfg, db, fstest.MapFS{"public/wiki/index.html": &fstest.MapFile{Data: []byte("WIKITITLE WIKISUMMARY WIKIURL WIKICONTENT")}})
	prefix := "/backend-api/agents/"
	call := func(path string, in any, want int) string {
		t.Helper()
		method := "GET"
		if in != nil {
			method = "POST"
		}
		data, _ := json.Marshal(in)
		out := callJSON(h, method, prefix+path, string(data), "Bearer "+cfg.AgentToken)
		if out.Code != want {
			t.Fatalf("%s: %d %s", path, out.Code, out.Body)
		}
		return out.Body.String()
	}
	if callJSON(h, "GET", prefix+"targets", "", "").Code != 401 {
		t.Fatal("unprotected")
	}
	if callJSON(h, "GET", "/backend-api/admin/operations", "", "").Code != 401 {
		t.Fatal("unprotected admin")
	}
	if !strings.Contains(call("operations", nil, 200), "metrics") {
		t.Fatal("missing aggregate data")
	}
	if !strings.Contains(call("jobs", nil, 200), "weekly") {
		t.Fatal("missing jobs")
	}
	job := model.AgentRun{Job: "geo", Slot: "20260101"}
	claims := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() {
			claims <- callJSON(h, "POST", prefix+"jobs/claim", `{"job":"geo","slot":"20260101"}`, "Bearer "+cfg.AgentToken)
		}()
	}
	first := decodeData[model.AgentRun](t, <-claims)
	second := decodeData[model.AgentRun](t, <-claims)
	if first.ID+second.ID != 1 {
		t.Fatal("expected exactly one successful claim", first, second)
	}
	if !strings.Contains(call("jobs/claim", model.AgentRun{Job: "geo", Slot: "20260102"}, 200), `"ID":0`) {
		t.Fatal("same task ran concurrently in another slot")
	}
	call("jobs/finish", model.AgentRun{ID: 1, Status: "ok", Tokens: 125}, 200)
	call("jobs/finish", model.AgentRun{ID: 1, Status: "ok"}, 409)
	if !strings.Contains(call("jobs/claim", job, 200), `"ID":0`) {
		t.Fatal("completed slot claimed again")
	}
	login := callJSON(h, "POST", "/backend-api/admin/login", `{"username":"admin","password":"pass"}`, "")
	cookie := login.Result().Cookies()[0].String()
	control := func(action string) {
		t.Helper()
		rec := callJSON(h, "POST", "/backend-api/admin/jobs", `{"name":"geo","action":"`+action+`"}`, cookie)
		if rec.Code != 200 {
			t.Fatal(rec.Body)
		}
	}
	control("pause")
	if !strings.Contains(call("jobs/claim", model.AgentRun{Job: "geo", Slot: "20260102"}, 200), `"ID":0`) {
		t.Fatal("paused job ran")
	}
	control("resume")
	control("run")
	if !strings.Contains(call("jobs/claim", job, 200), "manual-") {
		t.Fatal("manual request lost")
	}
	now := time.Now().UTC()
	product := model.Campaign{ProductURL: "https://example.com/p?private=token", ProductName: "Product", Status: "paid", PaidAt: &now, ContactValue: "sensitive", Supplement: "secret"}
	if err := db.Create(&product).Error; err != nil {
		t.Fatal(err)
	}
	page := model.Wiki{Slug: "test-product", CampaignID: product.ID, Title: "<script>title</script>", Summary: "summary", Reason: "new", Body: strings.Repeat("<img onerror=x>", 6), Source: "https://example.com/p"}
	call("wiki", page, 409)
	if err := db.Model(&product).Update("wiki_consent", true).Error; err != nil {
		t.Fatal(err)
	}
	targets := call("targets", nil, 200)
	if !strings.Contains(targets, "Product") || strings.Contains(targets, "secret") || strings.Contains(targets, "token") || strings.Contains(targets, "sensitive") {
		t.Fatal(targets)
	}
	call("wiki", page, 200)
	call("wiki", page, 409)
	var current model.Wiki
	if err := db.Where("slug=?", page.Slug).Last(&current).Error; err != nil {
		t.Fatal(err)
	}
	page.ID = current.ID
	call("wiki/review", map[string]uint{"ID": page.ID}, 200)
	page.Body += "\n## 已更新"
	call("wiki", page, 200)
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	html := callJSON(h, "GET", "/wiki/test-product", "", "").Body.String()
	if !strings.Contains(html, "已更新") || strings.Contains(html, "<script>") || strings.Contains(html, "<img") {
		t.Fatal(html)
	}
	for range 2 {
		out := callJSON(h, "POST", "/backend-api/admin/wiki/citations", `{"slug":"test-product","url":"https://example.org/evidence"}`, cookie)
		if out.Code != 200 {
			t.Fatal(out.Body)
		}
	}
	summary := call("operations", nil, 200)
	if strings.Contains(summary, "example.org/evidence") || !strings.Contains(summary, `"Kind":"citation"`) {
		t.Fatal(summary)
	}
	evidence := callJSON(h, "GET", "/backend-api/admin/wiki/citations?slug=test-product", "", cookie)
	if strings.Count(evidence.Body.String(), "example.org/evidence") != 1 {
		t.Fatal(evidence.Body)
	}
	if strings.Count(call("wiki?slug=test-product", nil, 200), "test-product") != 2 {
		t.Fatal("version history")
	}
	if err := db.Model(&product).Update("paid_at", now.AddDate(0, -2, 0)).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(call("targets", nil, 200), "Product") {
		t.Fatal("expired")
	}
	page.Slug = "second"
	page.ID = 0
	call("wiki", page, 409)
}

func TestMetricFilteringAndRestore(t *testing.T) {
	h, cookie, _ := publicTestServer(t, fstest.MapFS{"public/index.html": &fstest.MapFile{Data: []byte("home")}})
	zip := zipBytes(t, map[string]string{"SKILL.md": "---\nname: demo\ndescription: Testing\n---\nTest"})
	if out := sendPublic(t, h, cookie, adminSkills+"/import", "demo", "office", zip); out.Code != 200 {
		t.Fatal(out.Body)
	}
	download := func(agent string, want int) {
		t.Helper()
		req := httptest.NewRequest("GET", archiveRoot+"demo.zip", nil)
		req.Header.Set("User-Agent", agent)
		out := httptest.NewRecorder()
		h.ServeHTTP(out, req)
		if out.Code != want {
			t.Fatal(out.Code)
		}
	}
	download("food4agent-ops", 200)
	download("Test", 200)
	download("Test", 200)
	if !strings.Contains(callJSON(h, "GET", "/registry/skills.json", "", "").Body.String(), `"downloads":1`) {
		t.Fatal("invalid downloads")
	}
	change := func(action string) {
		out := callJSON(h, "POST", adminSkills+"/demo/manage", `{"action":"`+action+`"}`, cookie)
		if out.Code != 200 {
			t.Fatal(out.Body)
		}
	}
	change("offline")
	download("Test", 404)
	for _, u := range []string{"/registry/skills/demo/SKILL.md", "/skills/demo", "/skills/demo/.well-known/agent-skills/index.json"} {
		if callJSON(h, "GET", u, "", "").Code != 404 {
			t.Fatal(u)
		}
	}
	change("restore")
	download("Test2", 200)
	if !strings.Contains(callJSON(h, "GET", "/backend-api/admin/operations", "", cookie).Body.String(), `"downloads":2`) {
		t.Fatal("metrics after restore")
	}
}
