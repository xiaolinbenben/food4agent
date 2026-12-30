package httpapi

import (
	"io/fs"
	"log"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strings"

	"food4agent/apps/server/internal/config"
	"food4agent/apps/server/internal/middleware"
	"food4agent/apps/server/internal/response"
	"food4agent/apps/server/internal/skillcategory"
	"food4agent/apps/server/internal/skillfs"
	"food4agent/apps/server/internal/store"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func New(cfg config.Config, db *gorm.DB, webFS fs.FS) *gin.Engine {
	engine := gin.New()
	engine.Use(
		gin.CustomRecovery(func(c *gin.Context, _ any) {
			response.Error(c, http.StatusInternalServerError, "服务器内部错误")
			c.Abort()
		}),
		middleware.RequestLog(),
	)
	engine.HandleMethodNotAllowed = true

	engine.GET("/healthz", func(c *gin.Context) {
		response.OK(c, gin.H{"status": "ok"})
	})
	backend := engine.Group("/backend-api")
	settings := store.NewSettingStore(db)
	admin := registerAdminRoutes(backend, cfg.EncryptionKey, cfg.AdminPasswordHash, db)
	api := newAPI(cfg, db)
	registerGeoRoutes(engine, admin, api, store.NewCampaignStore(db), settings, store.NewPaymentStore(db, cfg.EncryptionKey))
	publicStore := store.NewPublicStore(db, filepath.Join(filepath.Dir(cfg.DatabasePath), "public-skills"))
	if err := publicStore.Cleanup(); err != nil {
		log.Printf("清理公共技能文件失败: %v", err)
	}
	registry := &publicRegistry{skills: publicStore}
	registry.register(admin)
	registerOperations(backend, admin, cfg.AgentToken, db, registry)
	registerAccountRoutes(backend, api)
	registerDiscoveryRoutes(engine, db, registry, webFS)
	backend.GET("/skill-categories", func(c *gin.Context) { response.OK(c, skillcategory.Presets) })
	engine.GET("/api", func(c *gin.Context) { serveFrontend(c, webFS) })
	engine.GET("/api/docs", func(c *gin.Context) { serveFrontend(c, webFS) })
	registerAgentRoutes(engine.Group("/api", api.requireAgentToken), registry, settings)
	engine.GET("/skill/:name", func(c *gin.Context) {
		name := strings.ToLower(strings.TrimSpace(c.Param("name")))
		if !skillfs.ValidPublicName(name) {
			writeSkillNotFound(c)
			return
		}
		c.Redirect(http.StatusMovedPermanently, "/skills/"+name)
	})
	engine.GET("/effect/:code", func(c *gin.Context) {
		code := strings.ToLower(c.Param("code"))
		if !validPublicCode(code) {
			c.String(http.StatusNotFound, "not found")
			return
		}
		c.Redirect(http.StatusMovedPermanently, "/geo/effect/"+code)
	})
	engine.NoMethod(func(c *gin.Context) {
		response.Error(c, http.StatusMethodNotAllowed, "请求方法不支持")
	})
	engine.NoRoute(func(c *gin.Context) {
		p := c.Request.URL.Path
		if p == "/backend-api" || strings.HasPrefix(p, "/backend-api/") || strings.HasPrefix(p, "/api/") {
			response.Error(c, http.StatusNotFound, "接口不存在")
			return
		}
		if c.Request.Method != http.MethodGet {
			c.Status(http.StatusMethodNotAllowed)
			return
		}
		if p != "/" && !fs.ValidPath(strings.TrimSuffix(strings.TrimPrefix(p, "/"), "/")) {
			writeSkillNotFound(c)
			return
		}
		if p == "/wiki" || strings.HasPrefix(p, "/wiki/") {
			wikiPage(c, db, webFS, registry)
			return
		}
		if registry.serve(c) || api.handleAccountSkill(c) {
			return
		}
		serveFrontend(c, webFS)
		if strings.HasPrefix(p, "/skills/") && p != "/skills/" {
			registry.track(c, "view", strings.Trim(strings.TrimPrefix(p, "/skills/"), "/"))
		}
	})

	return engine
}

func serveFrontend(c *gin.Context, webFS fs.FS) {
	fsPrefix, urlPrefix := frontendTarget(c.Request.URL.Path)
	if fsPrefix == "admin" || strings.TrimSuffix(c.Request.URL.Path, "/") == "/login" {
		c.Header("X-Robots-Tag", "noindex, nofollow")
	}
	relative := strings.TrimPrefix(c.Request.URL.Path, urlPrefix)
	name := strings.TrimPrefix(relative, "/")
	geoCase := false
	if fsPrefix == "public" && strings.HasPrefix(name, "geo/") {
		route := strings.TrimSuffix(name, "/")
		switch {
		case route == "geo", route == "geo/cases":
			name = "index.html"
		case route == "geo/orders", strings.HasPrefix(route, "geo/effect/") && validPublicCode(strings.ToLower(strings.TrimPrefix(route, "geo/effect/"))):
			c.Header("X-Robots-Tag", "noindex, nofollow")
			c.Header("Referrer-Policy", "no-referrer")
			name = "index.html"
		case strings.HasPrefix(route, "geo/cases/") && strings.Count(route, "/") == 2:
			geoCase = true
			name = route + "/index.html"
		default:
			c.String(http.StatusNotFound, "not found")
			return
		}
	}
	if name == "" || (strings.HasPrefix(name, ".") && !strings.HasPrefix(name, ".well-known/")) {
		name = "index.html"
	}

	assetName := path.Join(fsPrefix, name)
	info, err := fs.Stat(webFS, assetName)
	wellKnown := strings.HasPrefix(name, ".well-known/") || strings.Contains(name, "/.well-known/")
	if err != nil || info.IsDir() {
		if wellKnown || geoCase {
			c.String(http.StatusNotFound, "not found")
			return
		}
		name = "index.html"
		assetName = path.Join(fsPrefix, name)
	}

	content, err := fs.ReadFile(webFS, assetName)
	if err != nil {
		response.Error(c, http.StatusServiceUnavailable, "前端构建产物不存在，请先执行前端构建")
		return
	}

	// 这些地址不带内容哈希，必须每次校验，避免客户端拿到旧版本。
	if name == "index.html" || wellKnown || geoCase {
		c.Header("Cache-Control", "no-cache")
	} else {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
	}
	c.Data(http.StatusOK, contentType(name), content)
}

func frontendTarget(requestPath string) (string, string) {
	if requestPath == "/admin" || strings.HasPrefix(requestPath, "/admin/") {
		return "admin", "/admin"
	}
	return "public", ""
}

func contentType(name string) string {
	if value := mime.TypeByExtension(path.Ext(name)); value != "" {
		return value
	}
	if path.Ext(name) == ".md" {
		return "text/markdown; charset=utf-8"
	}
	return "application/octet-stream"
}
