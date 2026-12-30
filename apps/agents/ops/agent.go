package ops

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"food4agent/apps/agents/internal/client"
	"food4agent/apps/agents/internal/llm"
)

//go:embed RULES.md
var Rules string

type Alert struct {
	Failures int
	Sent     bool
}
type Agent struct {
	Site                           client.Client
	Bot                            Feishu
	Origin, SearchToken, BackupDir string
	mu                             sync.Mutex
	alerts                         map[string]Alert
}

func (a *Agent) Check(ctx context.Context, name string, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.alerts == nil {
		a.alerts = map[string]Alert{}
	}
	state := a.alerts[name]
	if err != nil {
		state.Failures++
	} else {
		state.Failures = 0
	}
	text := ""
	if state.Failures >= 2 && !state.Sent {
		text = "告警 · " + name + " 连续失败，请检查 " + err.Error()
	}
	if err == nil && state.Sent {
		text = "已恢复 · " + name
	}
	if text != "" {
		if e := a.Bot.Send(ctx, text); e != nil {
			log.Print(e)
		} else {
			state.Sent = err != nil
		}
	}
	a.alerts[name] = state
}

func (a *Agent) get(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", a.Origin+path, nil)
	if err != nil {
		return nil, errors.New("站点地址无效")
	}
	req.Header.Set("User-Agent", "food4agent-ops")
	if strings.HasPrefix(path, "/api/search") {
		req.Header.Set("Authorization", "Bearer "+a.SearchToken)
	}
	return client.Fetch(req, 40<<20)
}

func (a *Agent) packages(ctx context.Context) error {
	raw, err := a.get(ctx, "/.well-known/agent-skills/index.json")
	if err != nil {
		return err
	}
	var doc struct {
		Skills []struct{ Name, URL, Digest string }
	}
	if json.Unmarshal(raw, &doc) != nil || len(doc.Skills) == 0 {
		return errors.New("索引为空或无效")
	}
	s := doc.Skills[0]
	if s.URL != "/.well-known/agent-skills/"+s.Name+".zip" {
		return errors.New("安装地址不一致")
	}
	raw, err = a.get(ctx, s.URL)
	if err != nil {
		return err
	}
	if fmt.Sprintf("sha256:%x", sha256.Sum256(raw)) != s.Digest {
		return errors.New("安装包摘要不一致")
	}
	raw, err = a.get(ctx, "/api/search?q="+s.Name+"&limit=1")
	if err != nil {
		return err
	}
	var search struct {
		Success bool
		Data    struct{ Total int }
	}
	if json.Unmarshal(raw, &search) != nil || !search.Success || search.Data.Total < 1 {
		return errors.New("搜索结果异常")
	}
	return nil
}

func (a *Agent) backup() error {
	entries, err := os.ReadDir(a.BackupDir)
	if err != nil {
		return errors.New("未配置或无法读取备份目录")
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".tar.gz") {
			continue
		}
		info, err := entry.Info()
		if err == nil && info.Mode().IsRegular() && info.Size() > 0 && time.Since(info.ModTime()) < 7*24*time.Hour {
			return nil
		}
	}
	return errors.New("最近七天无有效大小的备份文件")
}

func (a *Agent) certificate(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, "GET", a.Origin+"/healthz", nil)
	if err != nil {
		return errors.New("域名无效")
	}
	res, err := client.HTTP.Do(req)
	if err != nil {
		return errors.New("TLS 握手失败")
	}
	defer res.Body.Close()
	if res.TLS == nil || len(res.TLS.PeerCertificates) == 0 || time.Until(res.TLS.PeerCertificates[0].NotAfter) < 14*24*time.Hour {
		return errors.New("请检查证书，剩余有效期不足 14 天")
	}
	return nil
}

func (a *Agent) Inspect(ctx context.Context, now time.Time, manual bool) (string, error) {
	var failures []string
	check := func(label string, err error) {
		a.Check(ctx, label, err)
		if err != nil {
			failures = append(failures, label+" "+err.Error())
		}
	}
	fetch := func(label, path, marker string) {
		data, err := a.get(ctx, path)
		if err == nil && !strings.Contains(string(data), marker) {
			err = errors.New("内容异常")
		}
		check(label, err)
	}
	fetch("首页", "/", "<html")
	fetch("健康检查", "/healthz", `"status":"ok"`)
	var status client.Status
	err := a.Site.Get(ctx, "/backend-api/agents/jobs", &status)
	if err == nil {
		for _, run := range status.Runs {
			if run.Status == "running" && time.Since(run.Started) > 25*time.Minute {
				err = errors.New(run.Job + " 超时")
				break
			}
		}
	}
	check("任务状态", err)
	if manual || now.Minute()%15 < 5 {
		fetch("Wiki", "/wiki", "/wiki/")
		check("索引、下载与搜索", a.packages(ctx))
	}
	if manual || now.Hour() == 8 && now.Minute() < 5 {
		var stat syscall.Statfs_t
		err := syscall.Statfs(".", &stat)
		if err == nil && stat.Bavail*10 < stat.Blocks {
			err = errors.New("可用空间不足 10%")
		}
		check("磁盘", err)
		check("备份", a.backup())
		check("证书", a.certificate(ctx))
	}
	if len(failures) > 0 {
		return "", errors.New(strings.Join(failures, "，"))
	}
	return "巡检正常", nil
}

func top(count map[string]int64) string {
	var names []string
	for name := range count {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if count[names[i]] == count[names[j]] {
			return names[i] < names[j]
		}
		return count[names[i]] > count[names[j]]
	})
	var lines []string
	for _, n := range names[:min(5, len(names))] {
		lines = append(lines, fmt.Sprintf("%s  %d", n, count[n]))
	}
	if len(lines) == 0 {
		return "暂无下载"
	}
	return strings.Join(lines, " · ")
}

func summary(d client.Dashboard, days int) string {
	today, _ := time.Parse("2006-01-02", d.Today)
	start := today.AddDate(0, 0, -days).Format("2006-01-02")
	prior := today.AddDate(0, 0, -days*2).Format("2006-01-02")
	downloads, categories, kinds := map[string]int64{}, map[string]int64{}, map[string]int64{}
	category := map[string]string{}
	for _, s := range d.Skills {
		category[s.Name] = s.Category
		if s.Status == "published" {
			kinds["online"]++
		}
	}
	for _, row := range d.Metrics {
		if row.Day >= d.Today {
			continue
		}
		if row.Day < start {
			if row.Day >= prior && row.Kind == "download" {
				kinds["previous"] += row.Count
			}
			continue
		}
		kinds[row.Kind] += row.Count
		if row.Kind == "download" {
			downloads[row.Name] += row.Count
			categories[category[row.Name]] += row.Count
		}
	}
	for _, e := range d.Events {
		if e.Day >= start && e.Day < d.Today {
			kinds[e.Action]++
		}
	}
	return fmt.Sprintf("截至 %s 前 %d 个完整日\n在线 %d · 新增 %d · 更新 %d · 下架 %d\n下载 %d（前期 %d） · 详情访问 %d · 复制 %d\n热门技能　%s\n热门分类　%s\nWiki 访问 %d · AI 爬虫 %d · 核验引用 %d · 发稿 %d", d.Today, days, kinds["online"], kinds["collect"], kinds["update"], kinds["retire"]+kinds["offline"], kinds["download"], kinds["previous"], kinds["view"], kinds["intent"], top(downloads), top(categories), kinds["wiki"], kinds["crawler"], kinds["citation"], kinds["wiki_publish"])
}

func (a *Agent) Report(ctx context.Context, m *llm.Model, weekly bool) (string, error) {
	var d client.Dashboard
	if err := a.Site.Get(ctx, "/backend-api/agents/operations", &d); err != nil {
		return "", err
	}
	text := "运营日报\n" + summary(d, 1)
	if weekly {
		text = "运营周报\n" + summary(d, 7)
		var out struct{ Analysis string }
		if err := m.Ask(ctx, Rules, text, &out); err != nil {
			return "", err
		}
		text += "\n" + out.Analysis
	}
	return text, a.Bot.Send(ctx, text)
}
