package model

import "time"

var Beijing = time.FixedZone("UTC+8", 8*3600)

func Day(t time.Time) string { return t.In(Beijing).Format("2006-01-02") }

type Metric struct {
	Day    string `gorm:"primaryKey"`
	Kind   string `gorm:"primaryKey"`
	Name   string `gorm:"primaryKey"`
	Source string `gorm:"primaryKey"`
	Count  int64
}

// A gap in telemetry starts a new observation window for all skills.
type Observation struct {
	ID    uint `gorm:"primaryKey"`
	Since time.Time
	Seen  time.Time
}

type OperationEvent struct {
	ID     uint
	Name   string
	Action string
	Day    string `gorm:"index"`
	Reason string
}

type AgentJob struct {
	Name      string `gorm:"primaryKey"`
	Paused    bool
	Requested bool
}

type AgentRun struct {
	ID       uint
	Job      string `gorm:"index"`
	Slot     string `gorm:"uniqueIndex"`
	Started  time.Time
	Finished *time.Time
	Status   string
	Result   string
	Rules    string
	Model    string
	Tokens   int
}

// Wiki versions are append-only. The highest ID for a slug is its current edition.
type Wiki struct {
	ID         uint
	Slug       string `gorm:"index"`
	CampaignID uint   `gorm:"index"`
	Title      string
	Summary    string
	Body       string
	Source     string
	Reason     string
	CreatedAt  time.Time
}
