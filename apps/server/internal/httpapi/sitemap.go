package httpapi

import (
	"encoding/xml"
	"errors"
	"io/fs"
	"net/http"
	"sort"
	"strings"
	"time"

	"food4agent/apps/server/internal/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const canonicalOrigin = "https://food4agent.com"

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

type sitemapDocument struct {
	XMLName xml.Name     `xml:"urlset"`
	XMLNS   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

func registerDiscoveryRoutes(engine *gin.Engine, db *gorm.DB, registry *publicRegistry, web fs.FS) {
	engine.GET("/sitemap.xml", func(c *gin.Context) { serveSitemap(c, db, registry, web) })
	engine.GET("/robots.txt", serveRobots)
}

func serveRobots(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=3600")
	c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(strings.TrimSpace(`User-agent: *
Allow: /

Disallow: /admin/
Disallow: /backend-api/
Disallow: /api/geo/
Disallow: /api/search
Disallow: /api/resize
Disallow: /api/email
Disallow: /geo/orders
Disallow: /geo/effect/

Sitemap: https://food4agent.com/sitemap.xml
`)+"\n"))
}

func serveSitemap(c *gin.Context, db *gorm.DB, registry *publicRegistry, web fs.FS) {
	urls, err := buildSitemap(db, registry, web)
	if err != nil {
		c.String(http.StatusServiceUnavailable, "sitemap unavailable")
		return
	}
	document := sitemapDocument{
		XMLNS: "http://www.sitemaps.org/schemas/sitemap/0.9",
		URLs:  urls,
	}
	data, err := xml.Marshal(document)
	if err != nil {
		c.String(http.StatusServiceUnavailable, "sitemap unavailable")
		return
	}
	c.Header("Cache-Control", "public, max-age=300, must-revalidate")
	c.Data(http.StatusOK, "application/xml; charset=utf-8", append([]byte(xml.Header), data...))
}

func buildSitemap(db *gorm.DB, registry *publicRegistry, web fs.FS) ([]sitemapURL, error) {
	entries := []sitemapEntry{
		{path: "/"},
		{path: "/skills"},
		{path: "/api"},
		{path: "/api/docs"},
		{path: "/geo"},
		{path: "/geo/cases"},
		{path: "/wiki"},
	}

	if registry != nil && registry.skills != nil {
		skills, err := registry.skills.Index()
		if err != nil {
			return nil, err
		}
		for _, skill := range skills {
			entries = append(entries, sitemapEntry{path: "/skills/" + skill.Name, modified: skill.UpdatedAt})
		}
	}
	if web != nil {
		err := fs.WalkDir(web, "public/geo/cases", func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || !strings.HasSuffix(path, "/index.html") {
				return nil
			}
			relative := strings.TrimSuffix(strings.TrimPrefix(path, "public/geo/cases/"), "/index.html")
			if articleSlug.MatchString(relative) {
				entries = append(entries, sitemapEntry{path: "/geo/cases/" + relative})
			}
			return nil
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}

	var pages []model.Wiki
	if err := latestWiki(db).Select("slug,created_at").Find(&pages).Error; err != nil {
		return nil, err
	}
	for index, page := range pages {
		entries = append(entries, sitemapEntry{path: "/wiki/" + page.Slug, modified: page.CreatedAt})
		if index == 0 {
			for i := range entries {
				if entries[i].path == "/wiki" {
					entries[i].modified = page.CreatedAt
					break
				}
			}
		}
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].path < entries[j].path })
	urls := make([]sitemapURL, 0, len(entries))
	for _, entry := range entries {
		item := sitemapURL{Loc: canonicalOrigin + entry.path}
		if !entry.modified.IsZero() {
			item.LastMod = entry.modified.UTC().Format(time.RFC3339)
		}
		urls = append(urls, item)
	}
	return urls, nil
}

type sitemapEntry struct {
	path     string
	modified time.Time
}
