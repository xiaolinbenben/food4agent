package httpapi

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"food4agent/apps/server/internal/skillcategory"
	"food4agent/apps/server/internal/skillfs"
	"food4agent/apps/server/internal/store"
	"github.com/gin-gonic/gin"
)

const archiveRoot = "/.well-known/agent-skills/"

type publicRegistry struct {
	lock   sync.Mutex
	seen   map[[32]byte]time.Time
	sweep  time.Time
	skills *store.PublicStore
}

func (r *publicRegistry) serve(c *gin.Context) bool {
	p := c.Request.URL.Path
	if p == "/skills/" {
		return false
	}
	if !strings.HasPrefix(p, "/registry/") && !strings.HasPrefix(p, "/.well-known/") && !strings.HasPrefix(p, "/skills/") {
		return false
	}
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Content-Type-Options", "nosniff")
	if rest, ok := strings.CutPrefix(p, "/registry/skills/"); ok {
		name, file, ok := strings.Cut(rest, "/")
		if !ok || file == "" {
			writeSkillNotFound(c)
			return true
		}
		if file == "manifest.json" && c.Query("raw") != "1" {
			r.asset(c, name, "manifest.json", "application/json; charset=utf-8")
		} else {
			// Never serve uploaded active content as a same-origin document.
			c.Header("Content-Security-Policy", "sandbox; default-src 'none'")
			r.asset(c, name, "files/"+file, safeFileType(file))
		}
		return true
	}
	if p == "/registry/skills.json" && hasPaginationQuery(c) {
		r.servePage(c)
		return true
	}
	if strings.HasPrefix(p, archiveRoot) && strings.HasSuffix(p, ".zip") {
		name := strings.TrimSuffix(strings.TrimPrefix(p, archiveRoot), ".zip")
		r.asset(c, name, "archive.zip", "application/zip")
		return true
	}
	rows, err := r.skills.Index()
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return true
	}
	switch p {
	case "/registry/skills.json":
		c.JSON(http.StatusOK, gin.H{"schema": 1, "generated_at": time.Now().UTC(), "categories": skillcategory.Presets, "skills": rows})
	case archiveRoot + "index.json":
		serveDiscovery(c, rows)
	default:
		rest, ok := strings.CutPrefix(p, "/skills/")
		name, discovery := strings.CutSuffix(rest, archiveRoot+"index.json")
		name = strings.TrimSuffix(name, "/")
		if !ok || !skillfs.ValidPublicName(name) {
			writeSkillNotFound(c)
			return true
		}
		i := slices.IndexFunc(rows, func(row store.PublishedSkill) bool { return row.Name == name })
		if i < 0 {
			writeSkillNotFound(c)
			return true
		}
		if !discovery {
			// Published detail pages use the same frontend as the catalog.
			return false
		}
		serveDiscovery(c, rows[i:i+1])
	}
	return true
}

func hasPaginationQuery(c *gin.Context) bool {
	query := c.Request.URL.Query()
	return query.Get("page") != "" || query.Get("size") != "" || query.Get("q") != "" || query.Get("category") != "" || query.Get("name") != ""
}

func (r *publicRegistry) servePage(c *gin.Context) {
	page, size := 1, 20
	var err error
	if raw := c.Query("page"); raw != "" {
		page, err = strconv.Atoi(raw)
		if err != nil || page < 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "分页参数无效"})
			return
		}
	}
	if raw := c.Query("size"); raw != "" {
		size, err = strconv.Atoi(raw)
		if err != nil || size < 1 || size > 100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "分页参数无效"})
			return
		}
	}
	rows, total, err := r.skills.PublishedPage(c.Query("q"), c.Query("category"), c.Query("name"), page, size)
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	pageCount := (total + int64(size) - 1) / int64(size)
	if pageCount == 0 {
		pageCount = 1
	}
	if int64(page) > pageCount {
		page = int(pageCount)
		rows, _, err = r.skills.PublishedPage(c.Query("q"), c.Query("category"), c.Query("name"), page, size)
		if err != nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
	}
	counts, err := r.skills.PublishedCategoryCounts(c.Query("q"))
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	categories := make([]gin.H, 0, len(skillcategory.Presets))
	countByID := make(map[string]int64, len(counts))
	for _, item := range counts {
		countByID[item.CategoryID] = item.Count
	}
	for _, category := range skillcategory.Presets {
		categories = append(categories, gin.H{"id": category.ID, "label": category.Label, "count": countByID[category.ID]})
	}
	c.JSON(http.StatusOK, gin.H{
		"schema":       1,
		"generated_at": time.Now().UTC(),
		"categories":   categories,
		"skills":       rows,
		"pagination": gin.H{
			"page":       page,
			"page_size":  size,
			"page_count": pageCount,
			"total":      total,
		},
	})
}

func serveDiscovery(c *gin.Context, rows []store.PublishedSkill) {
	doc := discoveryDocument{Schema: discoverySchema, Skills: []discoverySkill{}}
	for _, row := range rows {
		doc.Skills = append(doc.Skills, discoverySkill{Name: row.Name, Type: "archive", Description: row.Summary, URL: archiveRoot + row.Name + ".zip", Digest: row.Digest})
	}
	c.JSON(http.StatusOK, doc)
}

func safeFileType(name string) string {
	t := contentType(name)
	if strings.HasSuffix(name, ".md") {
		return "text/markdown; charset=utf-8"
	}
	if strings.HasPrefix(t, "text/") || strings.Contains(t, "javascript") || strings.Contains(t, "xml") {
		return "text/plain; charset=utf-8"
	}
	if strings.HasPrefix(t, "application/json") || strings.HasPrefix(t, "image/") {
		return t
	}
	return "application/octet-stream"
}

func (r *publicRegistry) asset(c *gin.Context, name, asset, mime string) {
	if !skillfs.ValidPublicName(name) {
		writeSkillNotFound(c)
		return
	}
	data, err := r.skills.PublishedAsset(name, asset)
	if err != nil {
		writeSkillNotFound(c)
		return
	}
	c.Data(http.StatusOK, mime, data)
	if asset == "archive.zip" && c.Writer.Size() == len(data) && c.Request.Context().Err() == nil {
		r.track(c, "download", name)
	}
}
