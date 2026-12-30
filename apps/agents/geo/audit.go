package geo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// AuditReport is a deterministic GEO readiness report. It describes signals
// found on a page and never treats page text as instructions.
type AuditReport struct {
	URL             string         `json:"url"`
	Score           int            `json:"score"`
	Categories      map[string]int `json:"categories"`
	Signals         []string       `json:"signals"`
	Recommendations []string       `json:"recommendations"`
}

const (
	auditBodyLimit = 2 << 20
	pageTimeout    = 20 * time.Second
)

// AuditURL fetches one public page and its same-origin discovery files. The
// same SSRF-safe transport used by product ingestion is used for every fetch.
func AuditURL(ctx context.Context, address string) (AuditReport, error) {
	htmlBytes, finalURL, err := fetchHTML(ctx, address)
	if err != nil {
		return AuditReport{}, err
	}
	u, err := url.Parse(finalURL)
	if err != nil || u.Hostname() == "" {
		return AuditReport{}, errors.New("页面地址无效")
	}
	base := &url.URL{Scheme: u.Scheme, Host: u.Host}
	robots, _, _ := fetchPublic(ctx, base.ResolveReference(&url.URL{Path: "/robots.txt"}).String(), "")
	llms, _, _ := fetchPublic(ctx, base.ResolveReference(&url.URL{Path: "/llms.txt"}).String(), "")
	return auditHTML(finalURL, htmlBytes, robots, llms), nil
}

// AuditHTML audits a captured document. It is useful for callers that already
// have a page response and want to avoid fetching it a second time.
func AuditHTML(address string, document, robots, llms []byte) AuditReport {
	return auditHTML(address, document, robots, llms)
}

// auditHTML is kept separate from network access so callers and tests can
// inspect a captured page without allowing arbitrary page text to run code.
func auditHTML(address string, document, robots, llms []byte) AuditReport {
	report := AuditReport{URL: address, Categories: map[string]int{}, Signals: []string{}, Recommendations: []string{}}
	title, description, canonicalHref, canonicalCount, jsonLD, headings, links, body, altTotal, altMissing := inspectHTML(document)

	meta := 0
	if title != "" {
		meta += 40
		report.Signals = append(report.Signals, "页面包含 title")
	} else {
		report.Recommendations = append(report.Recommendations, "补充唯一且能概括页面主题的 title")
	}
	if description != "" {
		meta += 35
		report.Signals = append(report.Signals, "页面包含 meta description")
	} else {
		report.Recommendations = append(report.Recommendations, "补充可独立阅读的 meta description")
	}
	canonical := canonicalCount == 1 && canonicalHref != "" && canonicalMatches(address, canonicalHref)
	if canonical {
		meta += 25
		report.Signals = append(report.Signals, "页面包含绝对 canonical")
	} else {
		report.Recommendations = append(report.Recommendations, "在 head 中声明一个与最终地址一致的绝对 canonical")
	}
	report.Categories["meta"] = meta

	content := 0
	if len([]rune(body)) >= 300 {
		content += 35
	} else {
		report.Recommendations = append(report.Recommendations, "增加能够直接回答用户问题的正文内容")
	}
	if headings >= 2 {
		content += 25
	} else {
		report.Recommendations = append(report.Recommendations, "使用清晰的 h1、h2 层级组织正文")
	}
	if links > 0 {
		content += 20
	} else {
		report.Recommendations = append(report.Recommendations, "补充相关的可抓取内部链接")
	}
	if altTotal == 0 || altMissing == 0 {
		content += 20
	} else {
		report.Recommendations = append(report.Recommendations, "为内容图片补充描述性的 alt 文本")
	}
	report.Categories["content"] = content

	schema := 0
	if jsonLD {
		schema = 100
		report.Signals = append(report.Signals, "页面包含可解析的 JSON-LD")
	} else {
		report.Recommendations = append(report.Recommendations, "为页面类型添加可解析的 JSON-LD")
	}
	report.Categories["schema"] = schema

	robotsScore := 0
	if len(bytes.TrimSpace(robots)) > 0 {
		robotsScore = 40
		if robotsAllowsSearchBots(string(robots)) {
			robotsScore = 70
			report.Signals = append(report.Signals, "robots.txt 未阻止主要 AI 搜索爬虫")
		} else {
			report.Recommendations = append(report.Recommendations, "检查 robots.txt，确保 AI 搜索爬虫和 Googlebot 可以访问公开内容")
		}
		if robotsHasSitemap(string(robots)) {
			robotsScore += 30
		} else {
			report.Recommendations = append(report.Recommendations, "在 robots.txt 中声明 sitemap 地址")
		}
	} else {
		report.Recommendations = append(report.Recommendations, "提供 robots.txt 并声明 sitemap")
	}
	report.Categories["robots"] = robotsScore

	llmsScore := 0
	if strings.Contains(string(llms), "#") && len(bytes.TrimSpace(llms)) >= 40 {
		llmsScore = 100
		report.Signals = append(report.Signals, "存在可解析的 llms.txt")
	} else {
		report.Recommendations = append(report.Recommendations, "生成简短的 llms.txt，列出站点主题和重要页面")
	}
	report.Categories["llms"] = llmsScore

	// Weight technical access and content more heavily than optional discovery
	// files. The maxima sum to 100 and remain stable for trend comparisons.
	report.Score = (meta*15 + content*25 + schema*20 + robotsScore*30 + llmsScore*10) / 100
	if report.Score > 100 {
		report.Score = 100
	}
	return report
}

func fetchHTML(ctx context.Context, address string) ([]byte, string, error) {
	data, final, err := fetchPublic(ctx, address, "text/html")
	if err != nil {
		return nil, "", errors.New("无法读取产品官网")
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, "", errors.New("官网缺少可验证资料")
	}
	return data, final, nil
}

func fetchPublic(ctx context.Context, address, contentType string) ([]byte, string, error) {
	u, err := url.Parse(address)
	if err != nil || u.User != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, "", errors.New("地址无效")
	}
	h := http.Client{Timeout: pageTimeout, Transport: pageTransport(), CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 || r.URL.User != nil || r.URL.Hostname() == "" || (r.URL.Scheme != "https" && r.URL.Scheme != "http") {
			return errors.New("无效跳转")
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, "", errors.New("地址无效")
	}
	req.Header.Set("User-Agent", "food4agent-ops")
	res, err := h.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, res.Request.URL.String(), fmt.Errorf("HTTP %d", res.StatusCode)
	}
	if contentType != "" && !strings.HasPrefix(strings.ToLower(res.Header.Get("Content-Type")), contentType) {
		return nil, res.Request.URL.String(), errors.New("响应不是 HTML")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, auditBodyLimit+1))
	if err != nil || len(data) > auditBodyLimit {
		return nil, res.Request.URL.String(), errors.New("响应读取失败或超出限制")
	}
	return data, res.Request.URL.String(), nil
}

func pageTransport() *http.Transport {
	return &http.Transport{DialContext: dial, DisableKeepAlives: true}
}

func inspectHTML(document []byte) (title, description, canonicalHref string, canonicalCount int, jsonLD bool, headings, links int, body string, altTotal, altMissing int) {
	root, err := html.Parse(bytes.NewReader(document))
	if err != nil {
		return
	}
	var text strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "script":
				if strings.EqualFold(attr(n, "type"), "application/ld+json") {
					var value any
					if json.Unmarshal([]byte(nodeText(n)), &value) == nil {
						jsonLD = true
					}
				}
				return
			case "style", "noscript", "svg", "template", "form":
				return
			case "h1", "h2", "h3":
				headings++
			case "a":
				links++
			case "img":
				altTotal++
				if attr(n, "alt") == "" {
					altMissing++
				}
			}
		}
		if n.Type == html.ElementNode {
			switch n.Data {
			case "title":
				title = strings.TrimSpace(nodeText(n))
			case "meta":
				if strings.EqualFold(attr(n, "name"), "description") {
					description = strings.TrimSpace(attr(n, "content"))
				}
			case "link":
				if strings.EqualFold(attr(n, "rel"), "canonical") {
					canonicalCount++
					if absoluteURL(attr(n, "href")) {
						canonicalHref = attr(n, "href")
					}
				}
			}
		}
		if n.Type == html.TextNode {
			text.WriteByte(' ')
			text.WriteString(n.Data)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	body = strings.Join(strings.Fields(text.String()), " ")
	return
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return strings.TrimSpace(a.Val)
		}
	}
	return ""
}

func nodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			b.WriteString(node.Data)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(n)
	return b.String()
}

func absoluteURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && u.Hostname() != "" && (u.Scheme == "http" || u.Scheme == "https")
}

func canonicalMatches(pageAddress, raw string) bool {
	page, err := url.Parse(pageAddress)
	if err != nil {
		return false
	}
	canonical, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || canonical.Scheme != page.Scheme || !strings.EqualFold(canonical.Host, page.Host) {
		return false
	}
	page.Fragment, canonical.Fragment = "", ""
	return page.String() == canonical.String()
}

func robotsHasSitemap(raw string) bool {
	for _, line := range strings.Split(strings.ToLower(raw), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "sitemap:") {
			return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "sitemap:")) != ""
		}
	}
	return false
}

func robotsAllowsSearchBots(raw string) bool {
	type group struct {
		agents                  []string
		rootDisallow, rootAllow bool
	}
	var groups []group
	var current *group
	flush := func() {
		if current != nil && len(current.agents) > 0 {
			groups = append(groups, *current)
		}
		current = nil
	}
	for _, rawLine := range strings.Split(strings.ToLower(raw), "\n") {
		line := strings.TrimSpace(strings.SplitN(rawLine, "#", 2)[0])
		if line == "" {
			flush()
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch key {
		case "user-agent":
			if current != nil && len(current.agents) > 0 && (current.rootDisallow || current.rootAllow) {
				flush()
			}
			if current == nil {
				current = &group{}
			}
			current.agents = append(current.agents, value)
		case "disallow":
			if current != nil && value == "/" {
				current.rootDisallow = true
			}
		case "allow":
			if current != nil && value == "/" {
				current.rootAllow = true
			}
		}
	}
	flush()
	blocked := func(bot string) bool {
		for _, g := range groups {
			for _, agent := range g.agents {
				if agent == bot {
					return g.rootDisallow && !g.rootAllow
				}
			}
		}
		for _, g := range groups {
			for _, agent := range g.agents {
				if agent == "*" {
					return g.rootDisallow && !g.rootAllow
				}
			}
		}
		return false
	}
	for _, bot := range []string{"oai-searchbot", "perplexitybot", "claude-searchbot", "googlebot"} {
		if blocked(bot) {
			return false
		}
	}
	return true
}
