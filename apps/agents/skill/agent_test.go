package skill

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"food4agent/apps/agents/internal/client"
	"food4agent/apps/agents/internal/llm"
)

func archive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, data := range files {
		file, err := w.Create("repo/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(file, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestStaticFilter(t *testing.T) {
	for _, bad := range []string{"../escape", "bin.exe", ".env", "script.sh"} {
		z := archive(t, map[string]string{"LICENSE": "MIT", "demo/SKILL.md": "demo", "demo/" + bad: "rm -rf /"})
		if _, err := readFiles(z, "demo"); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	z := archive(t, map[string]string{"LICENSE": "MIT", "demo/SKILL.md": "ok", "another/key": "private"})
	files, err := readFiles(z, "demo")
	if err != nil || len(files) != 2 || files["LICENSE"] != "MIT" {
		t.Fatal(files, err)
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestCollect(t *testing.T) {
	old := client.HTTP.Transport
	defer func() { client.HTTP.Transport = old }()
	uploaded := false
	conflict := ""
	expected := map[string]string{"LICENSE": "MIT", "SKILL.md": "---\nname: demo\ndescription: test\n---\nDemo"}
	client.HTTP.Transport = transport(func(req *http.Request) (*http.Response, error) {
		path := req.URL.Path
		if path == conflict {
			return &http.Response{StatusCode: http.StatusConflict, Body: http.NoBody}, nil
		}
		var body string
		switch path {
		case "/backend-api/agents/skills":
			body = `{"success":true,"data":[]}`
		case "/backend-api/skill-categories":
			body = `{"success":true,"data":[{"id":"office"}]}`
		case "/search/code":
			body = `{"items":[{"path":"demo/SKILL.md","repository":{"full_name":"org/project"}}]}`
		case "/repos/org/project":
			body = `{"license":{"spdx_id":"MIT"}}`
		case "/repos/org/project/commits/HEAD":
			body = `{"sha":"1111111111111111111111111111111111111111"}`
		case "/org/project/zip/1111111111111111111111111111111111111111":
			body = string(archive(t, map[string]string{"LICENSE": expected["LICENSE"], "demo/SKILL.md": expected["SKILL.md"]}))
		case "/chat/completions":
			var input struct{ Messages []struct{ Content string } }
			if json.NewDecoder(req.Body).Decode(&input) != nil || len(input.Messages) < 2 || !strings.Contains(input.Messages[1].Content, "office") {
				t.Fatal("missing categories")
			}
			body = `{"choices":[{"message":{"content":"{\"approved\":true,\"categoryId\":\"office\",\"summary\":\"简介\"}"}}],"usage":{"total_tokens":35}}`
		case "/backend-api/agents/skills/publish":
			if req.Header.Get("Authorization") != "Bearer agent-key" || req.ParseMultipartForm(100000) != nil || req.FormValue("categoryId") != "office" || req.FormValue("summary") != "简介" || req.FormValue("source") != "https://github.com/org/project/tree/HEAD/demo" {
				t.Fatal("invalid upload")
			}
			paths := req.MultipartForm.Value["path"]
			files := req.MultipartForm.File["file"]
			if len(paths) != 2 || len(files) != len(paths) {
				t.Fatalf("invalid files: %v", paths)
			}
			for i, path := range paths {
				f, err := files[i].Open()
				if err != nil {
					t.Fatal(err)
				}
				data, err := io.ReadAll(f)
				f.Close()
				if err != nil || string(data) != expected[path] {
					t.Fatalf("unreviewed file %s", path)
				}
			}
			uploaded = true
			body = `{"success":true,"data":{"action":"collect"}}`
		default:
			t.Fatal(path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	a := Agent{Site: client.Client{Base: "http://test", Token: "agent-key"}, Token: "github-key"}
	m := &llm.Model{Base: "https://model", Key: "llm-key", Name: "model"}
	result, err := a.Run(t.Context(), m)
	if err != nil || !uploaded || !strings.Contains(result, "新增 1") || m.Tokens != 35 {
		t.Fatal(result, err, m.Tokens)
	}

	conflict = "/backend-api/agents/skills/publish"
	if result, err := a.Run(t.Context(), m); err != nil || !strings.Contains(result, "跳过 1") {
		t.Fatal(result, err)
	}
	conflict = "/chat/completions"
	if _, err := a.Run(t.Context(), m); err == nil {
		t.Fatal("model error counted as a duplicate skill")
	}
}
