package httpapi

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSitemapContainsPublicAndCurrentWikiURLs(t *testing.T) {
	recorder := httptest.NewRecorder()
	testHandler(t).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %q", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/xml; charset=utf-8" {
		t.Fatalf("content type = %q", got)
	}
	if !strings.HasPrefix(recorder.Body.String(), xml.Header) {
		t.Fatalf("missing XML header: %q", recorder.Body.String())
	}

	var document struct {
		URLs []struct {
			Loc     string `xml:"loc"`
			LastMod string `xml:"lastmod"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal(recorder.Body.Bytes(), &document); err != nil {
		t.Fatalf("invalid sitemap XML: %v", err)
	}
	want := map[string]bool{
		"https://food4agent.com/":                           false,
		"https://food4agent.com/skills":                     false,
		"https://food4agent.com/geo/cases/demo":             false,
		"https://food4agent.com/wiki":                       false,
		"https://food4agent.com/wiki/install-public-skills": false,
	}
	for _, item := range document.URLs {
		if _, ok := want[item.Loc]; ok {
			want[item.Loc] = true
		}
		if strings.Contains(item.Loc, "geo/orders") || strings.Contains(item.Loc, "backend-api") {
			t.Errorf("private URL in sitemap: %s", item.Loc)
		}
	}
	for loc, found := range want {
		if !found {
			t.Errorf("missing sitemap URL: %s", loc)
		}
	}
	for _, item := range document.URLs {
		if item.Loc == "https://food4agent.com/wiki/install-public-skills" && item.LastMod == "" {
			t.Error("wiki article is missing lastmod")
		}
	}
}

func TestRobotsPointsToSitemap(t *testing.T) {
	recorder := httptest.NewRecorder()
	testHandler(t).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/robots.txt", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "Sitemap: https://food4agent.com/sitemap.xml") {
		t.Error("robots.txt does not point to sitemap")
	}
	if strings.Contains(body, "Disallow: /wiki") {
		t.Error("robots.txt blocks wiki")
	}
}

func TestPrivateFrontendRoutesHaveRobotsHeader(t *testing.T) {
	handler := testHandler(t)
	for _, path := range []string{"/admin/", "/login", "/geo/orders", "/geo/effect/0123456789abcdef"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if got := recorder.Header().Get("X-Robots-Tag"); got != "noindex, nofollow" {
			t.Errorf("%s X-Robots-Tag = %q", path, got)
		}
	}
}
