package scheduler

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"food4agent/apps/agents/internal/client"
	"food4agent/apps/agents/internal/llm"
)

type Task struct {
	Name, Rules string
	Run         func(context.Context, *llm.Model, time.Time, bool) (string, error)
}
type Scheduler struct {
	Site   client.Client
	Model  llm.Model
	Tasks  []Task
	Check  func(context.Context, string, error)
	Notify func(context.Context, string) error
	wg     sync.WaitGroup
}

func slot(name string, t time.Time) string {
	hour := map[string]int{"skill": 2, "geo": 4, "retire": 6, "daily": 9, "weekly": 9}
	if name == "ops" {
		return t.Truncate(5 * time.Minute).Format("20060102-1504")
	}
	if t.Hour() < hour[name] || name == "weekly" && (t.Weekday() != time.Monday || t.Hour() == 9 && t.Minute() < 30) {
		return ""
	}
	return t.Format("20060102")
}

func (s *Scheduler) run(ctx context.Context, t Task, now time.Time, key string) {
	limit := 25 * time.Minute
	if t.Name == "ops" {
		limit = 4 * time.Minute
	}
	timed, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	m := s.Model
	in := client.Run{Job: t.Name, Slot: key, Model: m.Name, Rules: fmt.Sprintf("%x", sha256.Sum256([]byte(t.Rules)))[:12]}
	var run client.Run
	if err := s.Site.Post(timed, "jobs/claim", in, &run); err != nil {
		log.Print(err)
		return
	}
	if run.ID == 0 {
		return
	}
	summary, err := t.Run(timed, &m, now, strings.Contains(run.Slot, "/manual-"))
	run.Status = "ok"
	if err != nil {
		run.Status = "failed"
		summary += " " + err.Error()
		if t.Name != "ops" {
			if e := s.Notify(ctx, "任务失败 · "+t.Name+" "+summary); e != nil {
				log.Print(e)
			}
		}
	}
	run.Tokens = m.Tokens
	runes := []rune(summary)
	run.Result = string(runes[:min(2000, len(runes))])
	log.Printf("%s %s %s", t.Name, run.Status, run.Result)
	finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer stop()
	if err := s.Site.Post(finish, "jobs/finish", run, nil); err != nil {
		log.Print(err)
	}
}

func (s *Scheduler) tick(ctx context.Context, now time.Time) {
	var state client.Status
	err := s.Site.Get(ctx, "/backend-api/agents/jobs", &state)
	s.Check(ctx, "网站运营接口", err)
	if err != nil {
		log.Print(err)
		return
	}
	jobs := make(map[string]client.Job, len(state.Jobs))
	for _, job := range state.Jobs {
		jobs[job.Name] = job
	}
	claimed := make(map[string]bool, len(state.Runs))
	for _, run := range state.Runs {
		claimed[run.Slot] = true
	}
	for _, task := range s.Tasks {
		job := jobs[task.Name]
		key := slot(task.Name, now)
		due := key != "" && !claimed[task.Name+"/"+key]
		if !job.Paused && (job.Requested || due) {
			// The server atomically excludes concurrent claims, including manual runs.
			s.wg.Go(func() { s.run(ctx, task, now, key) })
		}
	}
}

func (s *Scheduler) Start(ctx context.Context) {
	timer := time.NewTicker(time.Minute)
	defer timer.Stop()
	zone := time.FixedZone("UTC+8", 8*3600)
	for {
		s.tick(ctx, time.Now().In(zone))
		select {
		case <-ctx.Done():
			s.wg.Wait()
			return
		case <-timer.C:
		}
	}
}
