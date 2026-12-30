package model

import "time"

const (
	PublicStatusOffline   = "offline"
	PublicStatusDraft     = "draft"
	PublicStatusPublished = "published"
)

// PublicSkill stores the workflow state and pointer to the current release.
// A published skill may still have a pending draft in public_skill_drafts.
type PublicSkill struct {
	Source        string     `json:"source"`
	Revision      string     `json:"revision"`
	License       string     `json:"license"`
	Protected     bool       `json:"protected" gorm:"not null;default:false"`
	Downloads     int64      `json:"downloads" gorm:"not null;default:0"`
	LastDownload  *time.Time `json:"last_download"`
	ObservedAt    *time.Time `json:"observed_at"`
	OfflineReason string     `json:"offline_reason"`
	Name          string     `gorm:"primaryKey" json:"name"`
	CurrentID     uint       `json:"current_id"`
	Status        string     `gorm:"size:16;not null;default:'draft'" json:"status"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type PublicSnapshot struct {
	Summary    string `gorm:"type:text" json:"summary"`
	CategoryID string `json:"categoryId"`
	Hash       string `json:"-"`
	Version    string `json:"version"`
	Digest     string `json:"digest"`
	FileCount  int    `json:"file_count"`
	SizeBytes  int    `json:"size_bytes"`
}

type PublicSkillDraft struct {
	Name           string `gorm:"primaryKey" json:"name"`
	PublicSnapshot `gorm:"embedded"`
}

type PublicSkillVersion struct {
	ID             uint   `gorm:"primaryKey" json:"id"`
	Name           string `gorm:"index" json:"name"`
	PublicSnapshot `gorm:"embedded"`
	PublishedAt    time.Time `json:"published_at"`
}
