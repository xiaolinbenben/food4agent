package store

import (
	"errors"
	"regexp"
	"strings"
	"time"

	"food4agent/apps/server/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func Observe(db *gorm.DB, now time.Time, reset bool) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var o model.Observation
		if err := tx.Where("id=1").Find(&o).Error; err != nil {
			return err
		}
		if reset || o.ID == 0 || now.Sub(o.Seen) > 10*time.Minute || now.Before(o.Seen) {
			o.Since = now
		}
		o.ID = 1
		o.Seen = now
		return tx.Save(&o).Error
	})
}

func (s *PublicStore) Count(kind, name, source string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if kind == "download" {
			res := tx.Model(&model.PublicSkill{}).Where("name=? AND status='published'", name).UpdateColumns(map[string]any{"downloads": gorm.Expr("downloads+1"), "last_download": now})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return ErrNotFound
			}
		}
		return tx.Clauses(clause.OnConflict{DoUpdates: clause.Assignments(map[string]any{"count": gorm.Expr("count+1")})}).Create(&model.Metric{Kind: kind, Name: name, Source: source, Day: model.Day(now), Count: 1}).Error
	})
	if kind == "download" {
		if err != nil {
			_ = Observe(s.db, now, true)
		} else {
			for i := range s.index {
				if s.index[i].Name == name {
					s.index[i].Downloads++
					break
				}
			}
		}
	}
	return err
}

func event(tx *gorm.DB, name, action, reason string, now time.Time) error {
	return tx.Create(&model.OperationEvent{Name: name, Action: action, Day: model.Day(now), Reason: reason}).Error
}

func (s *PublicStore) Manage(name, action string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.db.Transaction(func(tx *gorm.DB) error {
		d, err := loadPublic(tx, name)
		if err != nil {
			return err
		}
		switch action {
		case "protect", "unprotect":
			d.Protected = action == "protect"
		case "restore":
			if d.Status != model.PublicStatusOffline {
				return ErrConflict
			}
			if err := s.verify(name, d.Current.PublicSnapshot); err != nil {
				return err
			}
			d.Status = model.PublicStatusPublished
			d.OfflineReason = ""
			d.ObservedAt = &now
		case "offline":
			if d.Status != model.PublicStatusPublished || d.Dirty {
				return ErrConflict
			}
			d.Status = model.PublicStatusOffline
			d.OfflineReason = "管理员下架"
		default:
			return invalid("无效操作")
		}
		if err := tx.Save(&d.PublicSkill).Error; err != nil {
			return err
		}
		return event(tx, name, action, d.OfflineReason, now)
	})
	if err == nil {
		s.index = nil
	}
	return err
}

func remaining(tx *gorm.DB, action string, now time.Time, max int) (int, error) {
	var used int64
	err := tx.Model(&model.OperationEvent{}).Where("action=? AND day=?", action, model.Day(now)).Count(&used).Error
	return max - int(used), err
}

func (s *PublicStore) Retire(now time.Time) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := []string{}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var o model.Observation
		if err := tx.Where("id=1").Find(&o).Error; err != nil {
			return err
		}
		day := now.In(model.Beijing)
		cutoff := time.Date(day.Year(), day.Month(), day.Day()-60, 0, 0, 0, 0, model.Beijing).UTC()
		if o.ID == 0 || now.Sub(o.Seen) > 10*time.Minute || o.Seen.After(now) || o.Since.After(cutoff) {
			return nil
		}
		left, err := remaining(tx, "retire", now, 5)
		if err != nil || left <= 0 {
			return err
		}
		err = tx.Model(&model.PublicSkill{}).Where("status='published' AND protected=false AND observed_at<=? AND (last_download IS NULL OR last_download<?) AND name NOT IN (SELECT name FROM public_skill_drafts)", cutoff, cutoff).Order("observed_at,name").Limit(left).Pluck("name", &names).Error
		if err != nil {
			return err
		}
		const reason = "连续 60 个完整统计日零下载"
		for _, name := range names {
			if err := tx.Model(&model.PublicSkill{}).Where("name=?", name).Updates(map[string]any{"status": model.PublicStatusOffline, "offline_reason": reason}).Error; err != nil {
				return err
			}
			if err := event(tx, name, "retire", reason, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil && len(names) > 0 {
		s.index = nil
	}
	return names, err
}

var repoSource = regexp.MustCompile("^https://github[.]com/[a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+(/tree/[a-zA-Z0-9_./-]+)?$")
var revision = regexp.MustCompile("^[a-f0-9]{40}$")

// PublishCollected keeps provenance, the release pointer and the daily quota in one transaction.
func (s *PublicStore) PublishCollected(p *PublicPackage, source, rev, license, summary string, now time.Time) (string, error) {
	if !repoSource.MatchString(source) || strings.Contains(source, "..") || !revision.MatchString(rev) || (license != "MIT" && license != "Apache-2.0" && license != "BSD-3-Clause" && license != "BSD-2-Clause") || strings.TrimSpace(summary) == "" || len(summary) > 2000 {
		return "", invalid("来源、许可或简介无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := loadPublic(s.db, p.Name)
	action := "update"
	if errors.Is(err, ErrNotFound) {
		action = "collect"
		d = PublicDetail{}
		d.Name = p.Name
		d.Status = model.PublicStatusDraft
	} else if err != nil {
		return "", err
	} else if d.Source != source || d.Dirty || d.Status != model.PublicStatusPublished {
		return "", ErrConflict
	} else if d.Revision == rev {
		return "skip", nil
	}
	var duplicate int64
	if err := s.db.Model(&model.PublicSkill{}).Where("source=? AND name<>?", source, p.Name).Count(&duplicate).Error; err != nil {
		return "", err
	}
	if duplicate > 0 {
		return "", ErrConflict
	}
	if d.Hash == p.Hash {
		return "skip", s.db.Model(&model.PublicSkill{}).Where("name=?", p.Name).UpdateColumn("revision", rev).Error
	}
	if err := s.stage(p); err != nil {
		return "", err
	}
	defer s.prune(p.Name)
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if action == "collect" {
			left, err := remaining(tx, action, now, 20)
			if err != nil {
				return err
			}
			if left <= 0 {
				return invalid("今日收录已达上限")
			}
		}
		d.Source = source
		d.Revision = rev
		d.License = license
		d.PublicSnapshot = p.PublicSnapshot
		d.Summary = summary
		d.Dirty = true
		if err := savePublicDraft(tx, &d); err != nil {
			return err
		}
		if err := s.publish(tx, &d, now); err != nil {
			return err
		}
		return event(tx, d.Name, action, source+"@"+rev, now)
	})
	if err == nil {
		s.index = nil
	}
	return action, err
}
