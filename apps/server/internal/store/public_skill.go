package store

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"food4agent/apps/server/internal/model"
	"food4agent/apps/server/internal/skillfs"
	"gorm.io/gorm"
)

type PublicStore struct {
	db    *gorm.DB
	root  string
	mu    sync.Mutex
	index []PublishedSkill
}

func NewPublicStore(db *gorm.DB, root string) *PublicStore {
	return &PublicStore{db: db, root: root}
}

type PublishedSkill struct {
	Downloads int64  `json:"downloads"`
	Name      string `json:"name"`
	model.PublicSnapshot
	UpdatedAt time.Time `json:"updated_at"`
}

type PublishedCategoryCount struct {
	CategoryID string `json:"id"`
	Count      int64  `json:"count"`
}

func (s *PublicStore) published() *gorm.DB {
	return s.db.Table("public_skills s").
		Joins("JOIN public_skill_versions v ON v.id=s.current_id AND v.name=s.name").
		Where("s.status = ?", model.PublicStatusPublished)
}

func (s *PublicStore) Index() ([]PublishedSkill, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.index == nil {
		rows := []PublishedSkill{}
		err := s.published().Select("v.*, s.downloads, v.published_at AS updated_at").Order("s.name").Scan(&rows).Error
		if err != nil {
			return nil, err
		}
		if rows == nil {
			rows = []PublishedSkill{}
		}
		s.index = rows
	}
	rows := make([]PublishedSkill, len(s.index))
	copy(rows, s.index)
	return rows, nil
}

func (s *PublicStore) PublishedPage(q, category, name string, page, size int) ([]PublishedSkill, int64, error) {
	if page < 1 || size < 1 {
		return nil, 0, invalid("分页参数无效")
	}
	query := s.published()
	if category != "" {
		query = query.Where("v.category_id = ?", category)
	}
	if name != "" {
		query = query.Where("s.name = ?", name)
	}
	if q = strings.TrimSpace(q); q != "" {
		query = query.Where("instr(lower(s.name || ' ' || coalesce(v.summary, '')), lower(?)) > 0", q)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := []PublishedSkill{}
	err := query.Select("v.*, s.downloads, v.published_at AS updated_at").
		Order("s.name").Offset((page - 1) * size).Limit(size).Scan(&rows).Error
	return rows, total, err
}

func (s *PublicStore) PublishedCategoryCounts(q string) ([]PublishedCategoryCount, error) {
	query := s.published()
	if q = strings.TrimSpace(q); q != "" {
		query = query.Where("instr(lower(s.name || ' ' || coalesce(v.summary, '')), lower(?)) > 0", q)
	}
	rows := []PublishedCategoryCount{}
	err := query.Select("v.category_id AS id, count(*) AS count").Group("v.category_id").Scan(&rows).Error
	return rows, err
}

type PublicRow struct {
	model.PublicSkill
	model.PublicSnapshot
	Dirty bool `json:"dirty"`
}

func (s *PublicStore) List(q, category, status string, page, size int) ([]PublicRow, int64, error) {
	if status != "" && status != model.PublicStatusDraft && status != model.PublicStatusPublished && status != model.PublicStatusOffline {
		return nil, 0, invalid("状态无效")
	}
	if page < 1 || size < 1 {
		return nil, 0, invalid("分页参数无效")
	}
	query := s.db.Table("public_skills s").
		Joins("LEFT JOIN public_skill_drafts d ON s.name=d.name").
		Joins("LEFT JOIN public_skill_versions v ON v.id=s.current_id AND v.name=s.name")
	if status != "" {
		query = query.Where("s.status = ?", status)
	}
	if category != "" {
		query = query.Where("coalesce(d.category_id,v.category_id)=?", category)
	}
	if q = strings.TrimSpace(q); q != "" {
		query = query.Where("instr(lower(s.name || ' ' || coalesce(d.summary,v.summary)),lower(?)) > 0", q)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	items := []PublicRow{}
	err := query.Select(`s.*, d.name IS NOT NULL AS dirty,
    coalesce(d.summary,v.summary) AS summary,
    coalesce(d.category_id,v.category_id) AS category_id,
    coalesce(d.version,v.version) AS version,
    coalesce(d.file_count,v.file_count) AS file_count,
    coalesce(d.size_bytes,v.size_bytes) AS size_bytes,
    coalesce(d.digest,v.digest) AS digest`).
		Order("s.updated_at DESC,s.name").
		Offset((page - 1) * size).Limit(size).Scan(&items).Error
	return items, total, err
}

type PublicDetail struct {
	PublicRow
	Files   []skillfs.ManifestFile    `json:"files"`
	Current *model.PublicSkillVersion `json:"current,omitempty"`
	Changes []SkillChange             `json:"changes"`
}

type PublicEdit struct {
	Summary    string `json:"summary"`
	CategoryID string `json:"categoryId"`
}

func loadPublic(db *gorm.DB, name string) (PublicDetail, error) {
	var d PublicDetail
	result := db.Where("name = ?", name).Limit(1).Find(&d.PublicSkill)
	if result.Error != nil {
		return d, result.Error
	}
	if result.RowsAffected == 0 {
		return d, ErrNotFound
	}
	if d.Status != model.PublicStatusDraft && d.Status != model.PublicStatusPublished && d.Status != model.PublicStatusOffline {
		return d, invalid("公共技能状态无效")
	}
	if d.CurrentID != 0 {
		d.Current = &model.PublicSkillVersion{}
		if err := db.Take(d.Current, "id=? AND name=?", d.CurrentID, name).Error; err != nil {
			return d, invalid("当前公共技能版本不存在")
		}
		d.PublicSnapshot = d.Current.PublicSnapshot
	}
	var draft model.PublicSkillDraft
	r := db.Where("name=?", name).Limit(1).Find(&draft)
	if r.Error != nil {
		return d, r.Error
	}
	if r.RowsAffected > 0 {
		d.Dirty = true
		d.PublicSnapshot = draft.PublicSnapshot
	}
	if d.Status == model.PublicStatusDraft && (d.Current != nil || !d.Dirty) {
		return d, invalid("草稿状态不完整")
	}
	if d.Status != model.PublicStatusDraft && d.Current == nil {
		return d, invalid("已发布公共技能缺少当前版本")
	}
	return d, nil
}

func (s *PublicStore) manifest(name, hash string) ([]skillfs.ManifestFile, error) {
	data, err := s.read(name, hash, "manifest.json")
	if err != nil {
		return nil, err
	}
	var m skillfs.Manifest
	err = json.Unmarshal(data, &m)
	return m.Files, err
}

func (s *PublicStore) Detail(name string) (PublicDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := loadPublic(s.db, name)
	if err != nil {
		return d, err
	}
	d.Files, err = s.manifest(name, d.Hash)
	if err != nil || !d.Dirty || (d.Current != nil && d.Current.Hash == d.Hash) {
		return d, err
	}
	var prev []skillfs.ManifestFile
	if d.Current != nil {
		prev, err = s.manifest(name, d.Current.Hash)
		if err != nil {
			return d, err
		}
	}
	d.Changes = changes(prev, d.Files)
	labels := map[string]string{"added": "新增", "modified": "修改", "removed": "移除"}
	for i, change := range d.Changes {
		d.Changes[i].Status = labels[change.Status]
	}
	return d, nil
}

func (s *PublicStore) Versions(name string) ([]model.PublicSkillVersion, error) {
	rows := []model.PublicSkillVersion{}
	err := s.db.Where("name=?", name).Order("id DESC").Find(&rows).Error
	return rows, err
}

// PublishedAsset never resolves a draft or an arbitrary historical version.
func (s *PublicStore) PublishedAsset(name, asset string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var hash string
	if err := s.published().Where("s.name=?", name).Select("v.hash").Scan(&hash).Error; err != nil {
		return nil, err
	}
	return s.read(name, hash, asset)
}

func (s *PublicStore) AdminAsset(name, asset string, id uint) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id != 0 {
		var v model.PublicSkillVersion
		if err := s.db.Take(&v, "id=? AND name=?", id, name).Error; err != nil {
			return nil, ErrNotFound
		}
		return s.read(name, v.Hash, asset)
	}
	d, err := loadPublic(s.db, name)
	if err != nil {
		return nil, err
	}
	return s.read(name, d.Hash, asset)
}

func savePublicDraft(db *gorm.DB, d *PublicDetail) error {
	if d.Status == model.PublicStatusOffline {
		return invalid("请先恢复已下架技能")
	}
	if err := db.Save(&model.PublicSkillDraft{Name: d.Name, PublicSnapshot: d.PublicSnapshot}).Error; err != nil {
		return err
	}
	return db.Save(&d.PublicSkill).Error
}

func (s *PublicStore) publish(db *gorm.DB, d *PublicDetail, at time.Time) error {
	if d.Status == model.PublicStatusOffline {
		return invalid("请先恢复已下架技能")
	}
	if d.ObservedAt == nil {
		d.ObservedAt = &at
	}
	if !d.Dirty && d.Status == model.PublicStatusPublished {
		return nil
	}
	if d.Hash == "" {
		return invalid("公共技能草稿为空")
	}
	if err := s.verify(d.Name, d.PublicSnapshot); err != nil {
		return err
	}
	if d.Current == nil || d.Current.PublicSnapshot != d.PublicSnapshot {
		v := model.PublicSkillVersion{Name: d.Name, PublicSnapshot: d.PublicSnapshot, PublishedAt: at}
		if err := db.Create(&v).Error; err != nil {
			return err
		}
		d.CurrentID = v.ID
	}
	if err := db.Delete(&model.PublicSkillDraft{}, "name=?", d.Name).Error; err != nil {
		return err
	}
	d.Status = model.PublicStatusPublished
	if err := db.Session(&gorm.Session{NowFunc: func() time.Time { return at }}).Save(&d.PublicSkill).Error; err != nil {
		return err
	}
	return db.Exec("DELETE FROM public_skill_versions WHERE name=? AND id<>? AND id NOT IN (SELECT id FROM public_skill_versions WHERE name=? ORDER BY id DESC LIMIT 10)", d.Name, d.CurrentID, d.Name).Error
}

// prune removes content objects that are no longer referenced by a draft or release.
func (s *PublicStore) prune(name string) {
	var hashes []string
	if err := s.db.Raw("SELECT hash FROM public_skill_drafts WHERE name=? UNION SELECT hash FROM public_skill_versions WHERE name=?", name, name).Scan(&hashes).Error; err != nil {
		return
	}
	keep := map[string]bool{}
	for _, h := range hashes {
		keep[h] = true
	}
	entries, err := os.ReadDir(s.versionsDir(name))
	if err != nil {
		return
	}
	for _, entry := range entries {
		h := entry.Name()
		if strings.HasPrefix(h, "upload-") {
			_ = os.RemoveAll(filepath.Join(s.versionsDir(name), h))
			continue
		}
		if !skillfs.ContentHashPath(h) || keep[h] {
			continue
		}
		if err := os.RemoveAll(filepath.Join(s.versionsDir(name), h)); err != nil {
			log.Printf("清理公共技能版本失败: %v", err)
		}
	}
}

// Cleanup removes orphaned content left by an interrupted upload or transaction.
func (s *PublicStore) Cleanup() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(s.root)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() && skillfs.ValidPublicName(entry.Name()) {
			s.prune(entry.Name())
		}
	}
	return nil
}

func (s *PublicStore) SaveDraft(p *PublicPackage, replace bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := loadPublic(s.db, p.Name)
	if replace {
		if err != nil {
			return err
		}
	} else if err == nil {
		return ErrConflict
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	if err := s.stage(p); err != nil {
		return err
	}
	err = s.db.Transaction(func(db *gorm.DB) error {
		if replace {
			d, err = loadPublic(db, p.Name)
			if err != nil {
				return err
			}
		} else {
			d = PublicDetail{}
			d.Name = p.Name
			d.Status = model.PublicStatusDraft
		}
		d.PublicSnapshot = p.PublicSnapshot
		return savePublicDraft(db, &d)
	})
	s.prune(p.Name)
	return err
}

// Import publishes a new skill in one logical operation. Repeating an identical
// published import is idempotent, while all other existing names conflict.
func (s *PublicStore) Import(p *PublicPackage, at time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := loadPublic(s.db, p.Name)
	if err == nil {
		if d.Status == model.PublicStatusPublished && !d.Dirty && d.PublicSnapshot == p.PublicSnapshot {
			if err := s.verify(d.Name, d.PublicSnapshot); err != nil {
				return false, err
			}
			return true, nil
		}
		return false, ErrConflict
	}
	if !errors.Is(err, ErrNotFound) {
		return false, err
	}
	if err := s.stage(p); err != nil {
		return false, err
	}
	err = s.db.Transaction(func(db *gorm.DB) error {
		d := PublicDetail{}
		d.Name = p.Name
		d.Status = model.PublicStatusDraft
		d.PublicSnapshot = p.PublicSnapshot
		if err := savePublicDraft(db, &d); err != nil {
			return err
		}
		return s.publish(db, &d, at)
	})
	s.prune(p.Name)
	if err == nil {
		s.index = nil
	}
	return false, err
}

func (s *PublicStore) UpdateDraft(name, summary, category string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !validCategory(category) || strings.TrimSpace(summary) == "" {
		return invalid("请填写简介并选择分类")
	}
	err := s.db.Transaction(func(db *gorm.DB) error {
		d, err := loadPublic(db, name)
		if err != nil {
			return err
		}
		d.Summary = strings.TrimSpace(summary)
		d.CategoryID = category
		return savePublicDraft(db, &d)
	})
	s.prune(name)
	return err
}

func (s *PublicStore) Publish(name string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.db.Transaction(func(db *gorm.DB) error {
		d, err := loadPublic(db, name)
		if err != nil {
			return err
		}
		return s.publish(db, &d, at)
	})
	if err == nil {
		s.index = nil
	}
	s.prune(name)
	return err
}
