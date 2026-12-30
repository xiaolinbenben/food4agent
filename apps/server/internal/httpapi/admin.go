package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"food4agent/apps/server/internal/response"
	"food4agent/apps/server/internal/store"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func registerAdminRoutes(engine *gin.RouterGroup, encryptionKey string, passwordHash []byte, db *gorm.DB) *gin.RouterGroup {
	engine = engine.Group("/admin")
	if len(passwordHash) == 0 || encryptionKey == "" {
		engine.Use(func(c *gin.Context) {
			response.Error(c, http.StatusServiceUnavailable, "管理端尚未初始化")
			c.Abort()
		})
	}
	encryptionKey = string(sessionMAC(encryptionKey, "admin-session:"+string(passwordHash)))
	engine.POST("/login", func(c *gin.Context) {
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Error(c, http.StatusBadRequest, "请求格式错误")
			return
		}
		if strings.TrimSpace(req.Username) != adminUsername || bcrypt.CompareHashAndPassword(passwordHash, []byte(req.Password)) != nil {
			response.Error(c, http.StatusUnauthorized, "账号或密码错误")
			return
		}
		writeSession(c, encryptionKey)
		response.OK(c, gin.H{"username": adminUsername})
	})
	engine.GET("/session", func(c *gin.Context) {
		name, ok := currentAdmin(c, encryptionKey)
		if !ok {
			response.Error(c, http.StatusUnauthorized, "未登录")
			return
		}
		response.OK(c, gin.H{"username": name})
	})
	engine.POST("/logout", func(c *gin.Context) {
		clearSession(c)
		response.OK(c, gin.H{})
	})

	admin := engine.Group("")
	admin.Use(requireAdmin(encryptionKey))
	settings := store.NewSettingStore(db)
	admin.GET("/users", func(c *gin.Context) { listAdminUsers(c, db) })
	admin.GET("/settings", func(c *gin.Context) {
		items, err := settings.List(c.Request.Context())
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "读取系统配置失败")
			return
		}
		response.OK(c, gin.H{"items": items})
	})
	admin.POST("/settings", func(c *gin.Context) {
		var req struct {
			Key         string `json:"key"`
			Value       string `json:"value"`
			Description string `json:"description"`
			IsSecret    bool   `json:"is_secret"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Error(c, http.StatusBadRequest, "请求格式错误")
			return
		}
		item, err := settings.Upsert(c.Request.Context(), req.Key, req.Value, req.Description, req.IsSecret)
		if err != nil {
			if _, ok := err.(*store.InvalidError); ok {
				response.Error(c, http.StatusBadRequest, err.Error())
				return
			}
			response.Error(c, http.StatusInternalServerError, "保存系统配置失败")
			return
		}
		response.OK(c, item)
	})
	admin.POST("/settings/:key/delete", func(c *gin.Context) {
		if err := settings.Delete(c.Request.Context(), c.Param("key")); err != nil {
			response.Error(c, http.StatusInternalServerError, "删除系统配置失败")
			return
		}
		response.OK(c, gin.H{})
	})
	return admin
}

func requireAdmin(encryptionKey string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := currentAdmin(c, encryptionKey); !ok {
			response.Error(c, http.StatusUnauthorized, "未登录")
			c.Abort()
			return
		}
		c.Next()
	}
}

func listAdminUsers(c *gin.Context, db *gorm.DB) {
	page := parsePositiveInt(c.Query("page"), 1)
	pageSize := parsePositiveInt(c.Query("page_size"), 20)
	if pageSize > 100 {
		pageSize = 100
	}
	query := db.WithContext(c.Request.Context()).Table("accounts")
	if search := strings.TrimSpace(c.Query("q")); search != "" {
		like := "%" + strings.ReplaceAll(search, "%", "\\%") + "%"
		query = query.Where("user_id LIKE ? ESCAPE '\\' OR nickname LIKE ? ESCAPE '\\' OR email LIKE ? ESCAPE '\\'", like, like, like)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, "读取用户失败")
		return
	}
	var rows []struct {
		ID        uint      `json:"id"`
		UserID    string    `json:"user_id"`
		Nickname  string    `json:"nickname"`
		Email     string    `json:"email"`
		CreatedAt time.Time `json:"created_at"`
		UpdatedAt time.Time `json:"updated_at"`
	}
	if err := query.Select("id, user_id, nickname, email, created_at, updated_at").Order("created_at DESC, id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		response.Error(c, http.StatusInternalServerError, "读取用户失败")
		return
	}
	if rows == nil {
		rows = make([]struct {
			ID        uint      `json:"id"`
			UserID    string    `json:"user_id"`
			Nickname  string    `json:"nickname"`
			Email     string    `json:"email"`
			CreatedAt time.Time `json:"created_at"`
			UpdatedAt time.Time `json:"updated_at"`
		}, 0)
	}
	response.OK(c, gin.H{"items": rows, "total": total, "page": page, "page_size": pageSize})
}

func parsePositiveInt(value string, fallback int) int {
	number, err := strconv.Atoi(value)
	if err != nil || number < 1 {
		return fallback
	}
	return number
}
