package store

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"food4agent/apps/server/internal/model"
	"food4agent/apps/server/internal/skillcategory"
	"food4agent/apps/server/internal/skillfs"
)

type PublicPackage struct {
	Name string
	model.PublicSnapshot
	manifest skillfs.Manifest
	files    []skillfs.File
	archive  []byte
}

func validCategory(id string) bool {
	for _, v := range skillcategory.Presets {
		if id == v.ID {
			return true
		}
	}
	return false
}

// Accept folded descriptions and indented continuation lines in legacy SKILL.md.
var descriptionBlock = regexp.MustCompile("^[>|][+-]?[0-9]*$")

func markdownSummary(markdown string) string {
	lines := strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")
	for i, line := range lines[1:] {
		if line == "---" {
			break
		}
		value, ok := strings.CutPrefix(line, "description:")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if descriptionBlock.MatchString(value) {
			value = ""
		}
		parts := []string{value}
		for _, next := range lines[i+2:] {
			if strings.TrimSpace(next) == "" {
				continue
			}
			if next[0] != ' ' && next[0] != '\t' {
				break
			}
			parts = append(parts, strings.TrimSpace(next))
		}
		value = strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		return strings.TrimSpace(value)
	}
	return ""
}

func PreparePublic(files []skillfs.File, category string) (*PublicPackage, error) {
	if !validCategory(category) {
		return nil, invalid("请选择有效分类")
	}
	hash, entries, err := skillfs.ContentHash(files)
	if err != nil {
		return nil, invalid(err.Error())
	}
	md, ok := skillfs.SkillMarkdown(files)
	if !ok || !utf8.ValidString(md) || len(md) > skillfs.MaxTextBytes {
		return nil, invalid("需要 UTF-8 编码的 SKILL.md，最大 1 MiB")
	}
	md = strings.TrimPrefix(md, "\ufeff")
	name, ok := skillfs.FrontmatterValue(md, "name")
	if !ok || !skillfs.ValidPublicName(name) {
		return nil, invalid("SKILL.md 的 name 需要 2 到 64 位小写字母、数字或短横线")
	}
	summary := markdownSummary(md)
	if summary == "" {
		return nil, invalid("SKILL.md 缺少 description")
	}
	archive, err := skillfs.Zip(files)
	if err != nil {
		return nil, invalid(err.Error())
	}
	snap := model.PublicSnapshot{Summary: summary, CategoryID: category, Hash: hash, Version: hash[:12], FileCount: len(files), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(archive))}
	for _, f := range files {
		snap.SizeBytes += len(f.Data)
	}
	return &PublicPackage{Name: name, PublicSnapshot: snap, manifest: skillfs.Manifest{Name: name, Version: snap.Version, Files: entries}, files: files, archive: archive}, nil
}

func (s *PublicStore) versionsDir(name string) string { return filepath.Join(s.root, name, "versions") }
func (s *PublicStore) dir(name, hash string) string   { return filepath.Join(s.versionsDir(name), hash) }

// Drafts and published versions may reference the same immutable directory.
func (s *PublicStore) stage(p *PublicPackage) error {
	parent := s.versionsDir(p.Name)
	if err := os.MkdirAll(parent, 0750); err != nil {
		return err
	}
	final := s.dir(p.Name, p.Hash)
	if _, err := os.Stat(final); err == nil {
		return s.verify(p.Name, p.PublicSnapshot)
	}
	tmp, err := os.MkdirTemp(parent, "upload-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for _, f := range p.files {
		path := filepath.Join(tmp, "files", f.Path)
		if err = os.MkdirAll(filepath.Dir(path), 0750); err != nil {
			return invalid("目录和文件路径冲突")
		}
		out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0640)
		if os.IsExist(err) {
			return invalid("文件路径重复或与目录冲突")
		}
		if err != nil {
			return err
		}
		_, err = out.Write(f.Data)
		closeErr := out.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	data, err := json.Marshal(p.manifest)
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(tmp, "manifest.json"), data, 0640); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(tmp, "archive.zip"), p.archive, 0640); err != nil {
		return err
	}
	return os.Rename(tmp, final)
}

func (s *PublicStore) read(name, hash, asset string) ([]byte, error) {
	if !skillfs.ValidPublicName(name) || !skillfs.ContentHashPath(hash) {
		return nil, ErrNotFound
	}
	if asset != "archive.zip" && asset != "manifest.json" {
		path, ok := strings.CutPrefix(asset, "files/")
		if !ok || skillfs.ValidateFilePath(path) != nil {
			return nil, ErrNotFound
		}
	}
	b, err := os.ReadFile(filepath.Join(s.dir(name, hash), asset))
	if os.IsNotExist(err) {
		return nil, ErrNotFound
	}
	return b, err
}

func (s *PublicStore) verify(name string, snap model.PublicSnapshot) error {
	b, err := s.read(name, snap.Hash, "archive.zip")
	if err != nil {
		return err
	}
	if fmt.Sprintf("sha256:%x", sha256.Sum256(b)) != snap.Digest {
		return invalid("安装包校验失败")
	}
	data, err := s.read(name, snap.Hash, "manifest.json")
	if err != nil {
		return err
	}
	var m skillfs.Manifest
	if json.Unmarshal(data, &m) != nil || m.Name != name || m.Version != snap.Version || len(m.Files) != snap.FileCount {
		return invalid("文件清单校验失败")
	}
	files := make([]skillfs.File, 0, len(m.Files))
	for _, f := range m.Files {
		body, err := s.read(name, snap.Hash, "files/"+f.Path)
		if err != nil {
			return err
		}
		files = append(files, skillfs.File{Path: f.Path, Data: body})
	}
	// The stored ZIP and source tree each have a digest from the same upload.
	hash, entries, err := skillfs.ContentHash(files)
	if err != nil || hash != snap.Hash || !slices.Equal(entries, m.Files) {
		return invalid("目录或清单校验失败")
	}
	return nil
}
