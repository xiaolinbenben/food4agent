package geo

import (
	"strings"
	"testing"
)

func TestAuditHTMLScoresMachineReadableSignals(t *testing.T) {
	document := `<!doctype html><html><head>
<title>产品指南</title><meta name="description" content="产品的使用条件和操作步骤">
<link rel="canonical" href="https://example.com/guide">
<script type="application/ld+json">{"@context":"https://schema.org","@type":"Article"}</script>
</head><body><h1>产品指南</h1><h2>使用条件</h2><p>` + strings.Repeat("可验证的操作说明。", 40) + `</p><a href="/faq">常见问题</a><img alt="产品示意图"></body></html>`
	report := AuditHTML("https://example.com/guide", []byte(document), []byte("User-agent: *\nAllow: /\nSitemap: https://example.com/sitemap.xml"), []byte("# Example\n\n## Guides\n- [Guide](https://example.com/guide)"))
	if report.Score != 100 {
		t.Fatalf("score = %d, report = %+v", report.Score, report)
	}
	if report.Categories["schema"] != 100 || report.Categories["robots"] != 100 || report.Categories["llms"] != 100 {
		t.Fatalf("categories = %+v", report.Categories)
	}
}

func TestAuditHTMLDetectsBlockedSearchBotsAndMissingMetadata(t *testing.T) {
	report := AuditHTML("https://example.com", []byte("<html><body><p>短内容</p></body></html>"), []byte("User-agent: *\nDisallow: /"), nil)
	if report.Score >= 50 {
		t.Fatalf("score = %d, report = %+v", report.Score, report)
	}
	joined := strings.Join(report.Recommendations, "\n")
	for _, want := range []string{"title", "JSON-LD", "robots.txt", "llms.txt"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("recommendations missing %q: %s", want, joined)
		}
	}
}

func TestRobotsAllowsSearchBots(t *testing.T) {
	if !robotsAllowsSearchBots("User-agent: *\nDisallow: /private\nUser-agent: OAI-SearchBot\nAllow: /") {
		t.Fatal("specific private path should not block search")
	}
	if robotsAllowsSearchBots("User-agent: PerplexityBot\nDisallow: /") {
		t.Fatal("perplexity should be blocked")
	}
}
