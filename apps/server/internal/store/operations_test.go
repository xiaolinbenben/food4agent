package store

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"food4agent/apps/server/internal/model"
)

func TestRetirementWindowAndQuota(t *testing.T) {
	s, close := newPublicStoreTest(t)
	defer close()
	now := time.Date(2026, 12, 12, 6, 0, 0, 0, model.Beijing)
	cutoff := time.Date(2026, 12, 12-60, 0, 0, 0, 0, model.Beijing)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"hot", "fresh", "safe", "pending", "old1", "old2", "old3", "old4", "old5", "old6"} {
		at := cutoff.UTC()
		if name == "fresh" {
			at = at.Add(time.Second)
		}
		_, err := s.Import(publicPackageForTest(t, name, "data", "test"), at)
		check(err)
	}
	check(s.Count("download", "hot", "", cutoff.UTC()))
	check(s.Manage("safe", "protect", now))
	check(s.UpdateDraft("pending", "人工草稿", "office"))
	assertRetired := func(at time.Time, want string) {
		t.Helper()
		names, err := s.Retire(at.UTC())
		check(err)
		if got := strings.Join(names, ","); got != want {
			t.Fatalf("retired %q want %q", got, want)
		}
	}
	assertRetired(now, "")
	check(Observe(s.db, cutoff.UTC(), false))
	assertRetired(now, "")
	check(s.db.Model(&model.Observation{}).Where("id=1").Update("seen", now.UTC()).Error)
	assertRetired(now, "old1,old2,old3,old4,old5")
	assertRetired(now, "")
	if _, err := s.PublishedAsset("old1", "archive.zip"); err == nil {
		t.Fatal("offline package still accessible")
	}
	check(s.Manage("old1", "restore", now.UTC()))
	_, err := s.PublishedAsset("old1", "archive.zip")
	check(err)
	d, err := s.Detail("old1")
	check(err)
	if !d.ObservedAt.Equal(now) || d.Status != "published" {
		t.Fatal(d)
	}
	next := now.AddDate(0, 0, 1)
	check(Observe(s.db, next.UTC(), false))
	assertRetired(next, "")
}

func TestCollectionQuotaAndDraft(t *testing.T) {
	s, close := newPublicStoreTest(t)
	defer close()
	now := time.Now().UTC()
	publish := func(name, source, body string) (string, error) {
		pkg := publicPackageForTest(t, name, body, "test")
		return s.PublishCollected(pkg, "https://github.com/test/"+source, strings.Repeat(body, 40), "MIT", "中文简介", now)
	}
	for i := range 21 {
		n := fmt.Sprintf("demo-%d", i)
		action, err := publish(n, n, "a")
		if i < 20 && (action != "collect" || err != nil) || i == 20 && err == nil {
			t.Fatalf("%d %s %v", i, action, err)
		}
	}
	if _, err := publish("demo-1", "unknown", "b"); !errors.Is(err, ErrConflict) {
		t.Fatal("source mismatch")
	}
	if action, err := publish("demo-1", "demo-1", "b"); err != nil || action != "update" {
		t.Fatal(action, err)
	}
	if action, err := publish("demo-1", "demo-1", "b"); err != nil || action != "skip" {
		t.Fatal(action, err)
	}
	if err := s.UpdateDraft("demo-1", "人工修改", "office"); err != nil {
		t.Fatal(err)
	}
	if _, err := publish("demo-1", "demo-1", "c"); !errors.Is(err, ErrConflict) {
		t.Fatal("draft overwritten")
	}
	if err := s.Manage("demo-2", "offline", now); err != nil {
		t.Fatal(err)
	}
	if _, err := publish("demo-2", "demo-2", "c"); !errors.Is(err, ErrConflict) {
		t.Fatal("offline republished")
	}
}
