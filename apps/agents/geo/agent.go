package geo

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"

	"food4agent/apps/agents/internal/client"
	"food4agent/apps/agents/internal/llm"
	"golang.org/x/net/html"
)

//go:embed RULES.md
var Rules string

type Article struct {
	ID, CampaignID                             uint
	Slug, Title, Summary, Body, Source, Reason string
	CreatedAt                                  time.Time
	Performance                                map[string]int64 `json:"-"`
}
type Target struct {
	ID                                                    uint
	ProductURL, ProductName, Industry, Market, Supplement string
}

func publicIP(addr netip.Addr) bool {
	ip := addr.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return false
	}
	for _, block := range []string{"100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "64:ff9b::/96", "2002::/16", "2001::/32"} {
		if netip.MustParsePrefix(block).Contains(ip) {
			return false
		}
	}
	return true
}

// Dial the checked address directly. Redirects pass through the same checks.
func dial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || port != "80" && port != "443" {
		return nil, errors.New("不支持的地址")
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("域名解析失败")
	}
	for _, ip := range ips {
		if !publicIP(ip) {
			return nil, errors.New("非公网地址")
		}
	}
	return (&net.Dialer{Timeout: 8 * time.Second}).DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
}

func page(ctx context.Context, address string) (string, error) {
	h := http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{DialContext: dial, DisableKeepAlives: true}, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 || r.URL.User != nil {
			return errors.New("无效跳转")
		}
		return nil
	}}
	u, err := url.Parse(address)
	if err != nil || u.User != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("产品链接无效")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return "", errors.New("产品链接无效")
	}
	req.Header.Set("User-Agent", "food4agent-ops")
	res, err := h.Do(req)
	if err != nil {
		return "", errors.New("无法读取产品官网")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
		return "", errors.New("官网未返回网页")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return "", errors.New("网页读取失败")
	}
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if b.Len() > 24000 {
			return
		}
		if n.Type == html.ElementNode {
			switch n.Data {
			case "script", "style", "noscript", "svg", "template", "form":
				return
			}
		}
		if n.Type == html.TextNode && len(n.Data) <= 24000 {
			b.WriteString(n.Data)
			b.WriteByte(' ')
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	text := strings.Join(strings.Fields(b.String()), " ")
	if len(text) < 80 {
		return "", errors.New("官网缺少可验证资料")
	}
	return text, nil
}

var contact = regexp.MustCompile(`(?i)(https?://|[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]+|1[3-9][0-9]{9}|<[^>]+>)`)

func write(ctx context.Context, site client.Client, m *llm.Model, t Target, previous Article, facts, topics string) (bool, error) {
	return writeWithAudit(ctx, site, m, t, previous, facts, topics, nil)
}

func writeWithAudit(ctx context.Context, site client.Client, m *llm.Model, t Target, previous Article, facts, topics string, audit *AuditReport) (bool, error) {
	var out struct {
		Publish                                      *bool
		Slug, Title, Summary, Body, Reason, Evidence string
	}
	input := map[string]any{"product": t.ProductName, "industry": t.Industry, "market": t.Market, "supplement": t.Supplement, "facts": facts, "topics": topics, "previous": previous.Body, "currentSlug": previous.Slug, "last60days": previous.Performance}
	if audit != nil {
		input["geoAudit"] = audit
	}
	if err := m.Ask(ctx, Rules, input, &out); err != nil {
		return false, err
	}
	unchanged := func() (bool, error) {
		if previous.ID == 0 {
			return false, nil
		}
		return false, site.Post(ctx, "wiki/review", map[string]uint{"ID": previous.ID}, nil)
	}
	if out.Publish == nil {
		return false, errors.New("缺少发稿判断")
	}
	if !*out.Publish {
		return unchanged()
	}
	// Preserve verified examples in the original guides without accepting new commands.
	text := out.Body
	for _, line := range strings.Split(previous.Body, "\n") {
		if strings.HasPrefix(line, "CODE ") {
			if !strings.Contains(out.Body, line) {
				return false, errors.New("原文命令未保留")
			}
			text = strings.ReplaceAll(text, line, "")
		}
	}
	if len([]rune(strings.TrimSpace(out.Evidence))) < 8 || !strings.Contains(facts, out.Evidence) || contact.MatchString(text+out.Title+out.Summary) || strings.Contains(text, "CODE ") {
		return false, errors.New("稿件依据或隐私检查未通过")
	}
	if previous.ID != 0 {
		out.Slug = previous.Slug
	}
	if previous.Body == out.Body && previous.Title == out.Title && previous.Summary == out.Summary {
		return unchanged()
	}
	p := Article{ID: previous.ID, Slug: out.Slug, CampaignID: t.ID, Title: out.Title, Summary: out.Summary, Body: out.Body, Source: t.ProductURL, Reason: out.Reason}
	err := site.Post(ctx, "wiki", p, nil)
	return err == nil, err
}

func Run(ctx context.Context, site client.Client, m *llm.Model) (string, error) {
	var targets []Target
	var pages []Article
	if err := site.Get(ctx, "/backend-api/agents/targets", &targets); err != nil {
		return "", err
	}
	if err := site.Get(ctx, "/backend-api/agents/wiki", &pages); err != nil {
		return "", err
	}
	var dashboard client.Dashboard
	if err := site.Get(ctx, "/backend-api/agents/operations", &dashboard); err != nil {
		return "", err
	}
	stats := map[string]map[string]int64{}
	for _, row := range dashboard.Metrics {
		if row.Kind != "wiki" && row.Kind != "crawler" && row.Kind != "citation" || row.Day >= dashboard.Today {
			continue
		}
		if stats[row.Name] == nil {
			stats[row.Name] = map[string]int64{}
		}
		stats[row.Name][row.Kind] += row.Count
	}
	today, err := time.Parse("2006-01-02", dashboard.Today)
	if err != nil {
		return "", err
	}
	recent := map[string]bool{}
	for _, e := range dashboard.Events {
		if e.Action == "wiki_review" && e.Day > today.AddDate(0, 0, -7).Format("2006-01-02") {
			recent[e.Name] = true
		}
	}
	current := map[uint]Article{}
	var topics strings.Builder
	for i, p := range pages {
		p.Performance = stats[p.Slug]
		pages[i] = p
		if p.CampaignID != 0 {
			current[p.CampaignID] = p
			continue
		}
		if topics.Len() < 12000 {
			fmt.Fprintf(&topics, "%s %s\n", p.Slug, p.Title)
		}
	}
	changed, failed, audited, auditScore := 0, 0, 0, 0
	var last error
	record := func(ok bool, err error) {
		if err != nil {
			failed++
			last = err
		} else if ok {
			changed++
		}
	}
	for _, t := range targets {
		old := current[t.ID]
		if old.ID != 0 && (recent[old.Slug] || time.Since(old.CreatedAt) < 7*24*time.Hour) {
			continue
		}
		text := strings.TrimSpace(strings.Join([]string{t.ProductName, t.Industry, t.Market, t.Supplement}, "\n"))
		var err error
		var audit *AuditReport
		if t.ProductURL != "" {
			text, err = page(ctx, t.ProductURL)
			if err != nil {
				record(false, err)
				continue
			}
			// The audit is diagnostic context only. Product claims still need an
			// exact excerpt from the fetched page in the model's evidence field.
			if report, auditErr := AuditURL(ctx, t.ProductURL); auditErr == nil {
				audit = &report
				audited++
				auditScore += report.Score
			}
		} else if text == "" {
			record(false, errors.New("产品信息为空"))
			continue
		}
		record(writeWithAudit(ctx, site, m, t, old, text, "", audit))
	}
	var catalog struct {
		Skills []struct{ Name, Summary string }
	}
	if err := site.Get(ctx, "/registry/skills.json", &catalog); err != nil {
		return "", err
	}
	// One topic per day. Revisit the oldest eligible site article on alternate days.
	var old Article
	var facts strings.Builder
	source := "https://food4agent.com/skills"
	day := int(time.Now().Add(8*time.Hour).Unix() / 86400)
	if day%2 == 0 {
		for _, p := range pages {
			if p.CampaignID == 0 && !recent[p.Slug] && time.Since(p.CreatedAt) >= 7*24*time.Hour && (old.ID == 0 || p.Performance["citation"] <= old.Performance["citation"]) {
				old = p
			}
		}
	}
	if old.ID != 0 {
		facts.WriteString(old.Body + "\n")
		if old.Source != "" {
			source = old.Source
		}
	}
	for i := 0; i < min(len(catalog.Skills), 25); i++ {
		s := catalog.Skills[(day*25+i)%len(catalog.Skills)]
		if facts.Len() > 24000 || len(s.Summary) > 2000 {
			continue
		}
		fmt.Fprintf(&facts, "%s %s\n", s.Name, s.Summary)
	}
	if facts.Len() > 0 {
		record(write(ctx, site, m, Target{ProductURL: source, ProductName: "food4agent"}, old, facts.String(), topics.String()))
	}
	result := fmt.Sprintf("服务期内订单 %d，发布或更新 %d，异常 %d", len(targets), changed, failed)
	if audited > 0 {
		result += fmt.Sprintf("，GEO 审计 %d 个，平均 %d 分", audited, auditScore/audited)
	}
	return result, last
}
