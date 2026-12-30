package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"food4agent/apps/server/internal/model"
	"food4agent/apps/server/internal/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var articleSlug = regexp.MustCompile("^[a-z0-9]+(-[a-z0-9]+)*$")
var wikiLink = regexp.MustCompile(`\[([^\[\]]+)\]\((/(?:[a-zA-Z0-9._-]+/?)+)\)`)

func latestWiki(db *gorm.DB) *gorm.DB {
	return db.Model(&model.Wiki{}).Where("id IN (SELECT MAX(id) FROM wikis GROUP BY slug)").Order("id desc")
}

func wikiPage(c *gin.Context, db *gorm.DB, web fs.FS, r *publicRegistry) {
	route := strings.TrimSuffix(strings.TrimSuffix(c.Request.URL.Path, "/index.html"), "/")
	slug := strings.TrimPrefix(strings.TrimPrefix(route, "/wiki"), "/")
	title, summary := "food4agent Wiki", "查阅 AI Agent 技能指南和产品资料"
	var content strings.Builder
	var modified time.Time
	schema := ""
	if route == "/wiki" {
		var pages []model.Wiki
		if err := latestWiki(db).Select("slug,title,summary,created_at").Find(&pages).Error; err != nil {
			respondError(c, err)
			return
		}
		if len(pages) > 0 {
			modified = pages[0].CreatedAt
		}
		content.WriteString(`<h1>food4agent Wiki</h1><p>查阅 AI Agent 技能指南和产品资料。 <a href="/geo">申请收录 →</a></p>`)
		for _, p := range pages {
			fmt.Fprintf(&content, `<article class="bk-shadow"><h2><a href="/wiki/%s">%s</a></h2><p>%s</p></article>`, p.Slug, html.EscapeString(p.Title), html.EscapeString(p.Summary))
		}
	} else {
		var p model.Wiki
		if !articleSlug.MatchString(slug) {
			c.String(404, "not found")
			return
		}
		err := db.Where("slug=?", slug).Last(&p).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.String(404, "not found")
			return
		}
		if err != nil {
			respondError(c, err)
			return
		}
		title = p.Title + " · food4agent Wiki"
		summary = p.Summary
		modified = p.CreatedAt
		if data, err := json.Marshal(map[string]any{
			"@context":         "https://schema.org",
			"@type":            "TechArticle",
			"headline":         p.Title,
			"description":      p.Summary,
			"datePublished":    p.CreatedAt.UTC().Format(time.RFC3339),
			"dateModified":     p.CreatedAt.UTC().Format(time.RFC3339),
			"mainEntityOfPage": canonicalOrigin + route,
			"author": map[string]string{
				"@type": "Organization",
				"name":  "food4agent",
			},
		}); err == nil {
			schema = `<script type="application/ld+json">` + string(data) + `</script>`
		}
		fmt.Fprintf(&content, `<article class="bk-shadow"><h1>%s</h1>`, html.EscapeString(p.Title))
		for _, line := range strings.Split(p.Body, "\n") {
			text := html.EscapeString(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(text, "## "):
				fmt.Fprintf(&content, "<h2>%s</h2>", text[3:])
			case strings.HasPrefix(text, "CODE "):
				fmt.Fprintf(&content, "<pre><code>%s</code></pre>", text[5:])
			case text != "":
				fmt.Fprintf(&content, "<p>%s</p>", wikiLink.ReplaceAllString(text, `<a href="$2">$1</a>`))
			}
		}
		if p.Source != "" {
			fmt.Fprintf(&content, `<p>参考资料　<a rel="noopener noreferrer" href="%s">%s</a></p>`, html.EscapeString(p.Source), html.EscapeString(p.Source))
		}
		content.WriteString(`</article><a href="/wiki">← 返回 Wiki 首页</a>`)
	}
	layout, err := fs.ReadFile(web, "public/wiki/index.html")
	if err != nil {
		c.String(503, "Wiki template missing")
		return
	}
	page := strings.NewReplacer("WIKITITLE", html.EscapeString(title), "WIKISUMMARY", html.EscapeString(summary), "WIKIURL", canonicalOrigin+route, "WIKISCHEMA", schema, "WIKICONTENT", content.String()).Replace(string(layout))
	c.Header("Cache-Control", "no-cache")
	if !modified.IsZero() {
		c.Header("Last-Modified", modified.UTC().Format(http.TimeFormat))
	}
	c.Data(200, "text/html; charset=utf-8", []byte(page))
	if slug != "" {
		r.track(c, "wiki", slug)
	}
}

type target struct {
	ID                                                    uint
	ProductURL, ProductName, Industry, Market, Supplement string
	PaidAt                                                time.Time
}

func serviceEnd(start time.Time) time.Time {
	local := start.In(model.Beijing)
	last := time.Date(local.Year(), local.Month()+2, 0, 0, 0, 0, 0, model.Beijing)
	return time.Date(local.Year(), local.Month()+1, min(local.Day(), last.Day()), local.Hour(), local.Minute(), local.Second(), local.Nanosecond(), model.Beijing)
}

func authorized(db *gorm.DB, now time.Time) ([]target, error) {
	rows := []target{}
	err := db.Model(&model.Campaign{}).Select("id,product_url,product_name,industry,market,supplement,paid_at").Where("status='paid' AND wiki_consent=true AND paid_at IS NOT NULL").Scan(&rows).Error
	out := []target{}
	for _, row := range rows {
		if row.PaidAt.After(now) || !serviceEnd(row.PaidAt).After(now) {
			continue
		}
		if row.ProductURL != "" {
			u, e := url.Parse(row.ProductURL)
			if e != nil || u.User != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
				continue
			}
			u.RawQuery = ""
			u.Fragment = ""
			row.ProductURL = u.String()
			row.Supplement = ""
		} else if row.ProductName == "" && row.Industry == "" && row.Supplement == "" {
			continue
		}
		out = append(out, row)
	}
	return out, err
}

func wikiPublish(db *gorm.DB, c *gin.Context) {
	var p model.Wiki
	if c.ShouldBindJSON(&p) != nil || !articleSlug.MatchString(p.Slug) || len(p.Slug) > 100 || strings.TrimSpace(p.Title) == "" || len(p.Title) > 300 || strings.TrimSpace(p.Summary) == "" || len(p.Summary) > 1500 || len(strings.TrimSpace(p.Body)) < 60 || len(p.Body) > 32000 || strings.TrimSpace(p.Reason) == "" || len(p.Reason) > 1000 {
		response.Error(c, 400, "稿件格式无效")
		return
	}
	now := time.Now().UTC()
	err := db.Transaction(func(tx *gorm.DB) error {
		if p.CampaignID != 0 {
			products, err := authorized(tx, now)
			if err != nil {
				return err
			}
			ok := false
			for _, t := range products {
				if t.ID == p.CampaignID && t.ProductURL == p.Source {
					ok = true
				}
			}
			if !ok {
				return errors.New("订单未授权")
			}
			var other int64
			if err := tx.Model(&model.Wiki{}).Where("campaign_id=? AND slug<>?", p.CampaignID, p.Slug).Count(&other).Error; err != nil {
				return err
			}
			if other > 0 {
				return errors.New("订单已有文章")
			}
		} else {
			u, err := url.Parse(p.Source)
			if err != nil || u.Scheme != "https" || u.Host != "food4agent.com" || u.User != nil || u.RawQuery != "" || strings.Contains(u.Path, "..") || !(u.Path == "/wiki" || u.Path == "/skills" || strings.HasPrefix(u.Path, "/skills/") || strings.HasPrefix(u.Path, "/wiki/")) {
				return errors.New("站内来源无效")
			}
		}
		var old model.Wiki
		if err := tx.Where("slug=?", p.Slug).Order("id desc").Limit(1).Find(&old).Error; err != nil {
			return err
		}
		if old.ID != p.ID || old.ID != 0 && old.CampaignID != p.CampaignID {
			return errors.New("文章版本或归属冲突")
		}
		if old.ID != 0 && old.Title == p.Title && old.Body == p.Body && old.Summary == p.Summary {
			return nil
		}
		var dup int64
		if err := latestWiki(tx).Where("slug<>? AND (title=? OR body=?)", p.Slug, p.Title, p.Body).Count(&dup).Error; err != nil {
			return err
		}
		if dup > 0 {
			return errors.New("文章重复")
		}
		p.ID = 0
		p.CreatedAt = now
		if err := tx.Create(&p).Error; err != nil {
			return err
		}
		return tx.Create(&model.OperationEvent{Name: p.Slug, Action: "wiki_publish", Day: model.Day(now), Reason: p.Reason}).Error
	})
	if err != nil {
		response.Error(c, 409, "请核对版本、来源、重复内容及订单授权")
		return
	}
	response.OK(c, gin.H{"slug": p.Slug})
}

// Citation URLs are evidence recorded by an administrator, never inferred from crawler visits.
func citation(db *gorm.DB, c *gin.Context) {
	var in struct{ Slug, URL string }
	if c.ShouldBindJSON(&in) != nil || !articleSlug.MatchString(in.Slug) || len(in.URL) > 2048 {
		response.Error(c, 400, "无效记录")
		return
	}
	u, err := url.Parse(in.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		response.Error(c, 400, "请填写公开 HTTPS 引用凭证链接")
		return
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		var article model.Wiki
		if err := tx.Where("slug=?", in.Slug).Last(&article).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&model.Metric{}).Where("kind='citation' AND name=? AND source=?", in.Slug, in.URL).Count(&count).Error; err != nil || count > 0 {
			return err
		}
		return tx.Create(&model.Metric{Kind: "citation", Name: in.Slug, Source: in.URL, Day: model.Day(time.Now()), Count: 1}).Error
	})
	result(c, gin.H{}, err)
}
