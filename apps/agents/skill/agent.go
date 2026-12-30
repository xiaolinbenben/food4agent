package skill

import (
	"archive/zip"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"food4agent/apps/agents/internal/client"
	"food4agent/apps/agents/internal/llm"
)

//go:embed RULES.md
var Rules string

type Agent struct {
	Site  client.Client
	Token string
}
type candidate struct{ Repo, Dir, Revision string }

func (c candidate) source() string {
	base := "https://github.com/" + c.Repo
	if c.Dir != "" {
		base += "/tree/HEAD/" + c.Dir
	}
	return base
}

func (a Agent) github(ctx context.Context, route string, out any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/"+route, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.Token)
	data, err := client.Fetch(req, 4<<20)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

var repoName = regexp.MustCompile(`^[a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+$`)
var directory = regexp.MustCompile(`^[a-zA-Z0-9_./-]*$`)
var notice = regexp.MustCompile(`(?i)^(license|notice)([.](txt|md))?$`)
var risky = regexp.MustCompile(`(?i)(ignore (all )?previous instructions|-----BEGIN [A-Z ]*PRIVATE KEY|curl.{0,200}\|\s*(ba)?sh|rm\s+-rf\s+/|\.ssh/|\.aws/|eval\s*\(|frombase64string|[A-Za-z0-9+/]{200,})`)

// Read only the selected directory from a pinned GitHub archive. Never extract it to disk.
func readFiles(raw []byte, dir string) (map[string]string, error) {
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	total := int64(48 << 10)
	license := false
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		_, p, ok := strings.Cut(f.Name, "/")
		if !ok {
			continue
		}
		rootNotice := notice.MatchString(p)
		if dir != "" && !rootNotice {
			var inside bool
			p, inside = strings.CutPrefix(p, dir+"/")
			if !inside {
				continue
			}
		}
		if !f.Mode().IsRegular() || p == "" || path.Clean(p) != p || strings.Contains(p, "..") || strings.ContainsAny(p, "\\:") || strings.HasPrefix(p, ".") || strings.Contains(p, "/.") || strings.HasPrefix(p, "/") || len(files) >= 200 {
			return nil, errors.New("目录不符合自动收录条件")
		}
		if _, ok := files[p]; ok {
			return nil, errors.New("重复文件")
		}
		if rootNotice && strings.HasPrefix(strings.ToUpper(p), "LICENSE") {
			license = true
		}
		if !rootNotice {
			if notice.MatchString(path.Base(p)) {
				return nil, errors.New("技能含单独许可，需核实")
			}
			switch strings.ToLower(path.Ext(p)) {
			case ".md", ".txt", ".json", ".yaml", ".yml", ".csv", ".py", ".js", ".ts", ".sh", ".toml":
			default:
				return nil, errors.New("文件格式需人工检查")
			}
		}
		reader, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(reader, total+1))
		reader.Close()
		total -= int64(len(data))
		if err != nil || total < 0 || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 || risky.Match(data) {
			return nil, errors.New("无法安全审查")
		}
		files[p] = string(data)
	}
	if !license || files["SKILL.md"] == "" {
		return nil, errors.New("缺少许可或技能说明")
	}
	return files, nil
}

func (a Agent) inspect(ctx context.Context, m *llm.Model, c candidate, categories json.RawMessage) (string, error) {
	if !repoName.MatchString(c.Repo) || !directory.MatchString(c.Dir) || strings.Contains(c.Repo+c.Dir, "..") {
		return "skip", nil
	}
	var info struct {
		License struct {
			ID string `json:"spdx_id"`
		}
		Private, Archived, Fork bool
	}
	if err := a.github(ctx, "repos/"+c.Repo, &info); err != nil {
		return "", err
	}
	if info.Private || info.Archived || info.Fork {
		return "skip", nil
	}
	switch info.License.ID {
	case "MIT", "BSD-3-Clause", "BSD-2-Clause", "Apache-2.0":
	default:
		return "skip", nil
	}
	var head struct{ SHA string }
	if err := a.github(ctx, "repos/"+c.Repo+"/commits/HEAD", &head); err != nil {
		return "", err
	}
	if head.SHA == c.Revision || len(head.SHA) != 40 {
		return "skip", nil
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://codeload.github.com/"+c.Repo+"/zip/"+head.SHA, nil)
	if err != nil {
		return "", err
	}
	raw, err := client.Fetch(req, 20<<20)
	if err != nil {
		return "", err
	}
	files, err := readFiles(raw, c.Dir)
	if err != nil {
		return "skip", nil
	}
	var decision struct {
		Approved            bool
		Summary, CategoryID string
	}
	if err := m.Ask(ctx, Rules, map[string]any{"categories": categories, "files": files, "license": info.License.ID}, &decision); err != nil {
		return "", err
	}
	if !decision.Approved {
		return "skip", nil
	}
	return a.Site.Upload(ctx, map[string]string{
		"source": c.source(), "revision": head.SHA, "license": info.License.ID,
		"summary": decision.Summary, "categoryId": decision.CategoryID,
	}, files)
}

func (a Agent) Run(ctx context.Context, m *llm.Model) (string, error) {
	if a.Token == "" {
		return "", errors.New("未配置 GitHub 只读令牌")
	}
	var existing []client.Skill
	if err := a.Site.Get(ctx, "/backend-api/agents/skills", &existing); err != nil {
		return "", err
	}
	var categories json.RawMessage
	if err := a.Site.Get(ctx, "/backend-api/skill-categories", &categories); err != nil {
		return "", err
	}
	seen := map[string]bool{}
	var updates []candidate
	for _, s := range existing {
		if s.Source == "" {
			continue
		}
		seen[s.Source] = true
		if s.Status != "published" {
			continue
		}
		repo, dir, _ := strings.Cut(strings.TrimPrefix(s.Source, "https://github.com/"), "/tree/HEAD/")
		updates = append(updates, candidate{repo, dir, s.Revision})
	}
	var list []candidate
	for i := 0; i < min(40, len(updates)); i++ {
		list = append(list, updates[(int(time.Now().Unix()/86400)*40+i)%len(updates)])
	}
	var hits struct {
		Items []struct {
			Path       string
			Repository struct {
				Full string `json:"full_name"`
			}
		}
	}
	day := time.Now().YearDay()
	failure := a.github(ctx, fmt.Sprintf("search/code?q=description+filename%%3ASKILL.md+in%%3Afile&per_page=100&page=%d", day%10+1), &hits)
	for _, hit := range hits.Items {
		if path.Base(hit.Path) != "SKILL.md" {
			continue
		}
		c := candidate{Repo: hit.Repository.Full, Dir: strings.TrimSuffix(strings.TrimSuffix(hit.Path, "SKILL.md"), "/")}
		if !seen[c.source()] {
			list = append(list, c)
			seen[c.source()] = true
		}
	}
	counts := map[string]int{}
	for _, c := range list {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if counts["collect"] >= 20 {
			break
		}
		action, err := a.inspect(ctx, m, c, categories)
		if err != nil {
			counts["error"]++
			failure = err
			if counts["error"] >= 5 {
				break
			}
			continue
		}
		counts[action]++
	}
	return fmt.Sprintf("发现 %d，新增 %d，更新 %d，跳过 %d，异常 %d", len(hits.Items), counts["collect"], counts["update"], counts["skip"], counts["error"]), failure
}
