package scheduler

import (
	"testing"
	"time"
)

func TestSlots(t *testing.T) {
	now := time.Date(2026, 12, 28, 9, 29, 0, 0, time.FixedZone("UTC+8", 8*3600))
	if slot("weekly", now) != "" || slot("weekly", now.Add(time.Minute)) != "20261228" || slot("weekly", now.Add(24*time.Hour)) != "" {
		t.Fatal("weekly schedule")
	}
	if slot("daily", now) != "20261228" || slot("skill", now.Add(-8*time.Hour)) != "" || slot("ops", now) != "20261228-0925" {
		t.Fatal("daily schedule")
	}
}
