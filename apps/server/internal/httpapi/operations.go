package httpapi

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"slices"
	"time"

	"food4agent/apps/server/internal/model"
	"food4agent/apps/server/internal/response"
	"food4agent/apps/server/internal/store"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var jobs = []string{"skill", "retire", "geo", "ops", "daily", "weekly"}

func registerOperations(backend, admin *gin.RouterGroup, key string, db *gorm.DB, r *publicRegistry) {
	agents := backend.Group("/agents", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		if len(key) < 32 || subtle.ConstantTimeCompare([]byte(c.GetHeader("Authorization")), []byte("Bearer "+key)) != 1 {
			c.Abort()
			response.Error(c, 401, "运营凭据无效")
			return
		}
		// parseUpload enforces its own multipart request limit.
		if c.FullPath() != "/backend-api/agents/skills/publish" {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
		}
	})
	backend.POST("/skill-intent/:name", func(c *gin.Context) {
		name := c.Param("name")
		rows, err := r.skills.Index()
		if err != nil {
			respondError(c, err)
			return
		}
		if !slices.ContainsFunc(rows, func(row store.PublishedSkill) bool { return row.Name == name }) {
			response.Error(c, 404, "未发布")
			return
		}
		r.track(c, "intent", name)
		response.OK(c, gin.H{})
	})
	admin.POST("/wiki/citations", func(c *gin.Context) { citation(db, c) })
	admin.GET("/wiki/citations", func(c *gin.Context) {
		var rows []model.Metric
		err := db.Where("kind='citation' AND name=?", c.Query("slug")).Order("day desc").Find(&rows).Error
		result(c, rows, err)
	})
	admin.POST("/skills/:name/manage", func(c *gin.Context) {
		var in struct{ Action string }
		if c.ShouldBindJSON(&in) != nil {
			response.Error(c, 400, "操作无效")
			return
		}
		err := r.skills.Manage(c.Param("name"), in.Action, time.Now().UTC())
		if err != nil {
			response.Error(c, 409, "请检查发布状态及未发布的草稿")
			return
		}
		response.OK(c, gin.H{})
	})
	agents.GET("/skills", func(c *gin.Context) {
		var rows []model.PublicSkill
		err := db.Select("name,status,revision,source").Order("name").Find(&rows).Error
		result(c, rows, err)
	})
	agents.POST("/skills/publish", func(c *gin.Context) {
		pkg, err := r.parseUpload(c)
		if err != nil {
			response.Error(c, 400, err.Error())
			return
		}
		action, err := r.skills.PublishCollected(pkg, c.PostForm("source"), c.PostForm("revision"), c.PostForm("license"), c.PostForm("summary"), time.Now().UTC())
		publicResult(c, gin.H{"action": action}, err)
	})
	agents.POST("/skills/retire", func(c *gin.Context) {
		names, err := r.skills.Retire(time.Now().UTC())
		result(c, names, err)
	})
	agents.GET("/targets", func(c *gin.Context) { rows, err := authorized(db, time.Now()); result(c, rows, err) })
	agents.POST("/wiki", func(c *gin.Context) { wikiPublish(db, c) })
	agents.POST("/wiki/review", func(c *gin.Context) {
		var in struct{ ID uint }
		if c.ShouldBindJSON(&in) != nil || in.ID == 0 {
			response.Error(c, 400, "版本无效")
			return
		}
		var p model.Wiki
		if err := latestWiki(db).Where("id=?", in.ID).Take(&p).Error; err != nil {
			response.Error(c, 409, "文章版本已变化")
			return
		}
		event := model.OperationEvent{Day: model.Day(time.Now()), Name: p.Slug, Action: "wiki_review", Reason: "复查无变更"}
		result(c, gin.H{}, db.Where(event).FirstOrCreate(&event).Error)
	})
	for _, group := range []*gin.RouterGroup{agents, admin} {
		group.GET("/wiki", func(c *gin.Context) {
			var pages []model.Wiki
			query := latestWiki(db)
			if slug := c.Query("slug"); slug != "" {
				query = db.Where("slug=?", slug).Order("id desc")
			}
			err := query.Find(&pages).Error
			result(c, pages, err)
		})
		group.GET("/operations", func(c *gin.Context) { dashboard(db, c) })
		group.GET("/jobs", func(c *gin.Context) { jobStatus(db, c) })
	}
	admin.POST("/jobs", func(c *gin.Context) {
		var cmd struct{ Name, Action string }
		if c.ShouldBindJSON(&cmd) != nil || !slices.Contains(jobs, cmd.Name) || !slices.Contains([]string{"pause", "resume", "run"}, cmd.Action) {
			response.Error(c, 400, "任务无效")
			return
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			j := model.AgentJob{Name: cmd.Name}
			if err := tx.FirstOrCreate(&j).Error; err != nil {
				return err
			}
			if cmd.Action == "run" {
				if j.Paused {
					return store.ErrConflict
				}
				j.Requested = true
			} else {
				j.Paused = cmd.Action == "pause"
				j.Requested = false
			}
			return tx.Save(&j).Error
		})
		result(c, gin.H{}, err)
	})
	agents.POST("/jobs/claim", func(c *gin.Context) { claim(db, c) })
	agents.POST("/jobs/finish", func(c *gin.Context) {
		var in model.AgentRun
		if c.ShouldBindJSON(&in) != nil || in.ID == 0 || !slices.Contains([]string{"ok", "failed"}, in.Status) || len(in.Result) > 8192 || in.Tokens < 0 {
			response.Error(c, 400, "执行结果无效")
			return
		}
		res := db.Model(&model.AgentRun{}).Where("id=? AND status='running'", in.ID).Updates(map[string]any{"status": in.Status, "result": in.Result, "tokens": in.Tokens, "finished": time.Now().UTC()})
		if res.Error == nil && res.RowsAffected == 0 {
			response.Error(c, 409, "任务已结束")
			return
		}
		result(c, gin.H{}, res.Error)
	})
}

func result(c *gin.Context, data any, err error) {
	if err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, data)
}

func claim(db *gorm.DB, c *gin.Context) {
	var in model.AgentRun
	if c.ShouldBindJSON(&in) != nil || !slices.Contains(jobs, in.Job) || len(in.Slot) > 64 || len(in.Model) > 150 || len(in.Rules) > 80 {
		response.Error(c, 400, "任务无效")
		return
	}
	now := time.Now().UTC()
	var run model.AgentRun
	err := db.Transaction(func(tx *gorm.DB) error {
		j := model.AgentJob{Name: in.Job}
		if err := tx.FirstOrCreate(&j).Error; err != nil {
			return err
		}
		if j.Paused || !j.Requested && in.Slot == "" {
			return nil
		}
		if err := tx.Model(&model.AgentRun{}).Where("status='running' AND started<?", now.Add(-30*time.Minute)).Updates(map[string]any{"status": "failed", "finished": now, "result": "任务超时"}).Error; err != nil {
			return err
		}
		slot := in.Job + "/" + in.Slot
		if j.Requested {
			slot = fmt.Sprintf("%s/manual-%d", in.Job, now.UnixNano())
		}
		var n int64
		if err := tx.Model(&model.AgentRun{}).Where("slot=? OR (job=? AND status='running')", slot, in.Job).Count(&n).Error; err != nil || n > 0 {
			return err
		}
		if j.Requested {
			j.Requested = false
			if err := tx.Save(&j).Error; err != nil {
				return err
			}
		}
		run = model.AgentRun{Slot: slot, Job: in.Job, Started: now, Status: "running", Rules: in.Rules, Model: in.Model}
		return tx.Create(&run).Error
	})
	result(c, run, err)
}

func jobStatus(db *gorm.DB, c *gin.Context) {
	var config []model.AgentJob
	var runs []model.AgentRun
	if err := db.Find(&config).Error; err != nil {
		respondError(c, err)
		return
	}
	for _, name := range jobs {
		if !slices.ContainsFunc(config, func(j model.AgentJob) bool { return j.Name == name }) {
			config = append(config, model.AgentJob{Name: name})
		}
	}
	query := db.Order("id desc")
	if c.FullPath() == "/backend-api/agents/jobs" {
		query = query.Select("id,job,slot,status,started").Where("started >= ? OR status='running'", time.Now().UTC().Add(-24*time.Hour))
	} else {
		query = query.Where("id IN (SELECT id FROM agent_runs ORDER BY id DESC LIMIT 100) OR id IN (SELECT MAX(id) FROM agent_runs GROUP BY job)")
	}
	err := query.Find(&runs).Error
	result(c, gin.H{"jobs": config, "runs": runs}, err)
}

func dashboard(db *gorm.DB, c *gin.Context) {
	var metrics []model.Metric
	var events []model.OperationEvent
	var observation model.Observation
	type item struct {
		model.PublicSkill
		Category string
	}
	var skills []item
	now := time.Now()
	since := model.Day(now.AddDate(0, 0, -60))
	query := db.Where("day>=?", since)
	if c.FullPath() == "/backend-api/agents/operations" {
		query = query.Select("day,kind,name,sum(count) as count").Group("day,kind,name")
	}
	if err := query.Order("day").Find(&metrics).Error; err != nil {
		respondError(c, err)
		return
	}
	if err := db.Where("day>=?", since).Order("id desc").Find(&events).Error; err != nil {
		respondError(c, err)
		return
	}
	if err := db.Where("id=1").Find(&observation).Error; err != nil {
		respondError(c, err)
		return
	}
	err := db.Table("public_skills s").Joins("JOIN public_skill_versions v ON v.id=s.current_id").Select("s.*,v.category_id as category").Order("s.downloads desc,s.name").Scan(&skills).Error
	result(c, gin.H{"today": model.Day(now), "observation": observation, "metrics": metrics, "events": events, "skills": skills}, err)
}
