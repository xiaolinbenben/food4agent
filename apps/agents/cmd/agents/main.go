package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"food4agent/apps/agents/geo"
	"food4agent/apps/agents/internal/client"
	"food4agent/apps/agents/internal/llm"
	"food4agent/apps/agents/internal/scheduler"
	"food4agent/apps/agents/ops"
	"food4agent/apps/agents/skill"
)

var siteBase = "http://127.0.0.1:8888"

func main() {
	validate := flag.Bool("check-config", false, "检查运营配置及网站连接，不执行任务")
	flag.Parse()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	env := os.Getenv
	site := client.Client{Base: siteBase, Token: env("AGENT_TOKEN")}
	if len(site.Token) < 32 {
		log.Fatal("AGENT_TOKEN 至少 32 字符")
	}
	origin := strings.TrimSuffix(env("SITE_ORIGIN"), "/")
	if origin == "" {
		origin = "https://food4agent.com"
	}
	for _, name := range []string{"LLM_BASE_URL", "LLM_API_KEY", "LLM_MODEL", "GITHUB_TOKEN", "SEARCH_TOKEN", "BACKUP_DIR", "FEISHU_WEBHOOK"} {
		if strings.TrimSpace(env(name)) == "" {
			log.Fatalf("缺少 %s", name)
		}
	}
	for _, address := range []string{origin, env("LLM_BASE_URL")} {
		u, err := url.Parse(address)
		if err != nil || u.User != nil || u.Hostname() == "" || u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost")) {
			log.Fatal("请使用 HTTPS 或本机地址")
		}
	}
	if !strings.HasPrefix(env("FEISHU_WEBHOOK"), "https://open.feishu.cn/open-apis/bot/v2/hook/") {
		log.Fatal("飞书地址无效")
	}
	if *validate {
		var state client.Status
		if err := site.Get(ctx, "/backend-api/agents/jobs", &state); err != nil {
			log.Fatal(err)
		}
		log.Print("运营配置和网站认证通过")
		return
	}
	op := &ops.Agent{Site: site, Origin: origin, SearchToken: env("SEARCH_TOKEN"), BackupDir: env("BACKUP_DIR"), Bot: ops.Feishu{Webhook: env("FEISHU_WEBHOOK"), Secret: env("FEISHU_SECRET")}}
	collector := skill.Agent{Site: site, Token: env("GITHUB_TOKEN")}
	s := scheduler.Scheduler{Site: site, Model: llm.Model{Base: env("LLM_BASE_URL"), Key: env("LLM_API_KEY"), Name: env("LLM_MODEL")}, Check: op.Check, Notify: op.Bot.Send}
	s.Tasks = []scheduler.Task{
		{Name: "skill", Rules: skill.Rules, Run: func(ctx context.Context, m *llm.Model, _ time.Time, _ bool) (string, error) {
			return collector.Run(ctx, m)
		}},
		{Name: "retire", Rules: skill.Rules, Run: func(ctx context.Context, _ *llm.Model, _ time.Time, _ bool) (string, error) {
			var names []string
			err := site.Post(ctx, "skills/retire", struct{}{}, &names)
			return fmt.Sprintf("下架 %d 个 %s", len(names), strings.Join(names, "、")), err
		}},
		{Name: "geo", Rules: geo.Rules, Run: func(ctx context.Context, m *llm.Model, _ time.Time, _ bool) (string, error) {
			return geo.Run(ctx, site, m)
		}},
		{Name: "ops", Rules: ops.Rules, Run: func(ctx context.Context, _ *llm.Model, now time.Time, manual bool) (string, error) {
			return op.Inspect(ctx, now, manual)
		}},
		{Name: "daily", Rules: ops.Rules, Run: func(ctx context.Context, m *llm.Model, _ time.Time, _ bool) (string, error) {
			return op.Report(ctx, m, false)
		}},
		{Name: "weekly", Rules: ops.Rules, Run: func(ctx context.Context, m *llm.Model, _ time.Time, _ bool) (string, error) {
			return op.Report(ctx, m, true)
		}},
	}
	s.Start(ctx)
}
