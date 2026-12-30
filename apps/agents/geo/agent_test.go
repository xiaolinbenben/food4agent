package geo

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"food4agent/apps/agents/internal/client"
	"food4agent/apps/agents/internal/llm"
)

func TestRejectInternalDestinations(t *testing.T) {
	for _, s := range []string{"::1", "::ffff:127.0.0.1", "169.254.169.254", "192.168.0.1", "100.64.2.4", "fd00::1", "0.0.0.0"} {
		if publicIP(netip.MustParseAddr(s)) {
			t.Fatal(s)
		}
	}
	if !publicIP(netip.MustParseAddr("1.1.1.1")) {
		t.Fatal("public address")
	}
	for _, s := range []string{"file:///tmp", "http://127.0.0.1/test", "https://user:pass@localhost/", "http://[::1]:8888"} {
		if _, err := page(context.Background(), s); err == nil {
			t.Fatal(s)
		}
	}
}

func TestPublisherUsesCurrentIDAndEvidence(t *testing.T) {
	posted := 0
	quote := "verified product facts"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/chat/completions":
			data, _ := json.Marshal(map[string]any{"publish": true, "slug": "changed", "title": "文章", "body": "更新资料", "evidence": quote})
			json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": string(data)}}}})
		case "/backend-api/agents/wiki":
			var article Article
			if json.NewDecoder(r.Body).Decode(&article) != nil || article.ID != 5 || article.Slug != "existing" || article.CampaignID != 3 || article.Source != "https://example.com" {
				t.Error("incorrect ownership")
			}
			posted++
			io.WriteString(w, `{"success":true,"data":{}}`)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer server.Close()
	m := llm.Model{Base: server.URL, Key: "test", Name: "demo"}
	site := client.Client{Base: server.URL}
	publish := func(facts string) (bool, error) {
		return write(context.Background(), site, &m, Target{ID: 3, ProductURL: "https://example.com"}, Article{ID: 5, Slug: "existing"}, facts, "")
	}
	if ok, err := publish("unrelated input"); err == nil || ok {
		t.Fatal("unverified draft accepted")
	}
	if ok, err := publish(quote); err != nil || !ok || posted != 1 {
		t.Fatal(err, ok, posted)
	}
}
