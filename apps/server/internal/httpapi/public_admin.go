package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"food4agent/apps/server/internal/response"
	"food4agent/apps/server/internal/skillcategory"
	"food4agent/apps/server/internal/skillfs"
	"food4agent/apps/server/internal/store"
	"github.com/gin-gonic/gin"
)

func publicResult(c *gin.Context, data any, err error) {
	if errors.Is(err, store.ErrConflict) {
		response.Error(c, http.StatusConflict, "同名 Skill 已存在，未覆盖，请检查草稿")
		return
	}
	if err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, data)
}

func (r *publicRegistry) register(admin *gin.RouterGroup) {
	routes := admin.Group("/skills", func(c *gin.Context) { c.Header("Cache-Control", "private, no-store"); c.Next() })
	routes.GET("", func(c *gin.Context) {
		p, size := parsePositiveInt(c.Query("page"), 1), min(parsePositiveInt(c.Query("page_size"), 20), 100)
		items, count, err := r.skills.List(c.Query("q"), c.Query("category"), c.Query("status"), p, size)
		publicResult(c, gin.H{"items": items, "total": count, "page": p, "page_size": size, "categories": skillcategory.Presets}, err)
	})
	routes.GET("/:name", func(c *gin.Context) {
		item, err := r.skills.Detail(c.Param("name"))
		publicResult(c, item, err)
	})
	routes.GET("/:name/versions", func(c *gin.Context) {
		items, err := r.skills.Versions(c.Param("name"))
		publicResult(c, items, err)
	})
	routes.GET("/:name/file", func(c *gin.Context) {
		data, err := r.skills.AdminAsset(c.Param("name"), "files/"+c.Query("path"), 0)
		if err != nil {
			publicResult(c, nil, err)
			return
		}
		c.Header("X-Content-Type-Options", "nosniff")
		c.Data(http.StatusOK, "text/plain; charset=utf-8", data)
	})
	routes.GET("/:name/download", func(c *gin.Context) {
		id, err := strconv.ParseUint(c.DefaultQuery("id", "0"), 10, 64)
		if err != nil {
			response.Error(c, 400, "版本无效")
			return
		}
		name := c.Param("name")
		data, err := r.skills.AdminAsset(name, "archive.zip", uint(id))
		if err != nil {
			publicResult(c, nil, err)
			return
		}
		c.Header("Content-Disposition", "attachment; filename="+name+".zip")
		c.Data(http.StatusOK, "application/zip", data)
	})
	routes.POST("", r.uploadDraft(false))
	routes.POST("/import", r.importUpload())
	routes.POST("/:name/upload", r.uploadDraft(true))
	routes.POST("/:name/update", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
		var in store.PublicEdit
		if c.ShouldBindJSON(&in) != nil {
			response.Error(c, 400, "请求格式错误")
			return
		}
		err := r.skills.UpdateDraft(c.Param("name"), in.Summary, in.CategoryID)
		publicResult(c, gin.H{}, err)
	})
	routes.POST("/:name/publish", func(c *gin.Context) {
		err := r.skills.Publish(c.Param("name"), time.Now().UTC())
		publicResult(c, gin.H{}, err)
	})
}

func (r *publicRegistry) uploadDraft(replace bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		pkg, err := r.parseUpload(c)
		if err != nil {
			response.Error(c, 400, err.Error())
			return
		}
		if replace && pkg.Name != c.Param("name") {
			response.Error(c, 400, "上传包中的 name 必须与原 Skill 一致")
			return
		}
		if err := r.skills.SaveDraft(pkg, replace); err != nil {
			publicResult(c, nil, err)
			return
		}
		publicResult(c, gin.H{"name": pkg.Name, "skipped": false, "digest": pkg.Digest, "version": pkg.Version}, nil)
	}
}

func (r *publicRegistry) importUpload() gin.HandlerFunc {
	return func(c *gin.Context) {
		pkg, err := r.parseUpload(c)
		if err != nil {
			response.Error(c, 400, err.Error())
			return
		}
		if pkg.Name != c.PostForm("name") {
			response.Error(c, 400, "文件夹名称必须与 SKILL.md 中的 name 一致")
			return
		}
		skipped, err := r.skills.Import(pkg, time.Now().UTC())
		publicResult(c, gin.H{"name": pkg.Name, "skipped": skipped, "digest": pkg.Digest, "version": pkg.Version}, err)
	}
}

func (r *publicRegistry) parseUpload(c *gin.Context) (*store.PublicPackage, error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, skillfs.MaxTreeBytes+(2<<20))
	if err := c.Request.ParseMultipartForm(4 << 20); err != nil {
		return nil, errors.New("请上传有效的 ZIP 或文件夹，文件总大小上限 32 MiB")
	}
	defer c.Request.MultipartForm.RemoveAll()
	files, err := publicUploadFiles(c)
	if err != nil {
		return nil, err
	}
	return store.PreparePublic(files, c.PostForm("categoryId"))
}

func publicUploadFiles(c *gin.Context) ([]skillfs.File, error) {
	form := c.Request.MultipartForm
	uploads := form.File["file"]
	paths := form.Value["path"]
	zip := len(paths) == 0
	if len(uploads) == 0 || len(uploads) > skillfs.MaxFiles || zip && len(uploads) != 1 || !zip && len(uploads) != len(paths) {
		return nil, errors.New("文件数量或路径无效")
	}
	files := make([]skillfs.File, 0, len(uploads))
	for i, h := range uploads {
		limit := int64(skillfs.MaxFileBytes)
		if zip {
			limit = skillfs.MaxZipBytes
		}
		if h.Size > limit {
			return nil, errors.New("文件超过大小限制")
		}
		f, err := h.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(f, limit+1))
		f.Close()
		if err != nil {
			return nil, err
		}
		if int64(len(data)) > limit {
			return nil, errors.New("文件超过大小限制")
		}
		if zip {
			return skillfs.ReadPublicZip(data)
		}
		files = append(files, skillfs.File{Path: paths[i], Data: data})
	}
	return files, nil
}
