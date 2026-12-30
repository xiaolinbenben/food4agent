package httpapi

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"strconv"
	"strings"

	"food4agent/apps/server/internal/response"
	"food4agent/apps/server/internal/store"
	"github.com/gin-gonic/gin"
	"golang.org/x/image/draw"
)

func (a *API) requireAgentToken(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	scheme, raw, _ := strings.Cut(c.GetHeader("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		raw = ""
	}
	token, err := a.tokens.Lookup(c.Request.Context(), raw)
	if err != nil {
		c.Abort()
		if errors.Is(err, store.ErrNotFound) {
			c.Header("WWW-Authenticate", "Bearer")
			response.Error(c, http.StatusUnauthorized, "请提供有效的账号访问令牌")
		} else {
			respondError(c, err)
		}
		return
	}
	_ = a.tokens.Touch(c.Request.Context(), token.ID)
}

func registerAgentRoutes(routes *gin.RouterGroup, registry *publicRegistry, settings store.SettingStore) {
	routes.GET("/search", publicSearch(registry))
	// Limit simultaneous decodes as well as the dimensions of each image.
	slots := make(chan struct{}, 2)
	routes.POST("/resize", func(c *gin.Context) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
			resizeImage(c)
		default:
			response.Error(c, http.StatusTooManyRequests, "图片处理繁忙，请稍后重试")
		}
	})
	routes.POST("/email", agentEmail(settings, sendNotification))
}

type publicSkill struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
	URL     string `json:"url"`
}

func publicSearch(registry *publicRegistry) gin.HandlerFunc {
	return func(c *gin.Context) {
		rows, err := registry.skills.Index()
		if err != nil {
			response.Error(c, http.StatusServiceUnavailable, "公共技能索引不可用")
			return
		}
		q := strings.TrimSpace(c.Query("q"))
		limit, err := strconv.Atoi(c.DefaultQuery("limit", "5"))
		if q == "" || len([]rune(q)) > 100 || err != nil || limit < 1 || limit > 20 {
			response.Error(c, http.StatusBadRequest, "q 需要 1 至 100 个字符，limit 需要 1 至 20 的整数")
			return
		}
		terms := strings.Fields(strings.ToLower(q))
		if len(terms) == 0 {
			response.Error(c, http.StatusBadRequest, "q 需要包含搜索关键词")
			return
		}
		items := make([]publicSkill, 0, limit)
		total := 0
	search:
		for _, skill := range rows {
			text := strings.ToLower(skill.Name + " " + skill.Summary)
			for _, term := range terms {
				if !strings.Contains(text, term) {
					continue search
				}
			}
			total++
			if len(items) < limit {
				items = append(items, publicSkill{Name: skill.Name, Summary: skill.Summary, URL: "https://food4agent.com/skills/" + skill.Name})
			}
		}
		response.OK(c, gin.H{"items": items, "total": total})
	}
}

func resizeImage(c *gin.Context) {
	size, err := strconv.Atoi(c.DefaultQuery("size", "800"))
	if err != nil || size < 1 || size > 1600 {
		response.Error(c, http.StatusBadRequest, "size 需要 1 至 1600 的整数")
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 5<<20))
	if err != nil {
		response.Error(c, http.StatusRequestEntityTooLarge, "请上传不超过 5 MiB 的图片")
		return
	}
	info, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || info.Width <= 0 || info.Height <= 0 {
		response.Error(c, http.StatusBadRequest, "请在请求体中直接上传 PNG 或 JPEG 文件")
		return
	}
	if int64(info.Width)*int64(info.Height) > 12_000_000 || max(info.Width, info.Height) > 16384 {
		response.Error(c, http.StatusRequestEntityTooLarge, "图片最多 1200 万像素，单边不超过 16384 像素")
		return
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "无法读取图片")
		return
	}
	long := max(info.Width, info.Height)
	if long > size {
		w := max(1, (info.Width*size+long/2)/long)
		h := max(1, (info.Height*size+long/2)/long)
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
		src = dst
	}
	var out bytes.Buffer
	if err := png.Encode(&out, src); err != nil {
		response.Error(c, http.StatusInternalServerError, "图片编码失败")
		return
	}
	response.OK(c, gin.H{"width": src.Bounds().Dx(), "height": src.Bounds().Dy(), "png_base64": out.Bytes()})
}
