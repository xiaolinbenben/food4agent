package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"food4agent/apps/server/internal/database"
	"food4agent/apps/server/internal/model"
	"food4agent/apps/server/internal/skillfs"
)

func newPublicStoreTest(t *testing.T) (*PublicStore, func()) {
	t.Helper()
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	store := NewPublicStore(db, filepath.Join(dir, "public-skills"))
	return store, func() { _ = database.Close(db) }
}

func publicPackageForTest(t *testing.T, name, body, summary string) *PublicPackage {
	t.Helper()
	pkg, err := PreparePublic([]skillfs.File{{Path: "SKILL.md", Data: []byte("---\nname: " + name + "\ndescription: " + summary + "\n---\n" + body)}}, "office")
	if err != nil {
		t.Fatal(err)
	}
	return pkg
}

func TestPublicStateInvariants(t *testing.T) {
	store, cleanup := newPublicStoreTest(t)
	defer cleanup()
	if err := store.db.Create(&model.PublicSkill{Name: "broken", Status: model.PublicStatusPublished}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := store.Detail("broken"); err == nil || !strings.Contains(err.Error(), "缺少当前版本") {
		t.Fatalf("published invariant error = %v", err)
	}
	if err := store.db.Create(&model.PublicSkill{Name: "empty", Status: model.PublicStatusDraft}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := store.Detail("empty"); err == nil || !strings.Contains(err.Error(), "草稿状态不完整") {
		t.Fatalf("draft invariant error = %v", err)
	}
}

func TestPublishFailureKeepsPreviousRelease(t *testing.T) {
	store, cleanup := newPublicStoreTest(t)
	defer cleanup()
	v1 := publicPackageForTest(t, "sample", "v1", "one")
	if err := store.SaveDraft(v1, false); err != nil {
		t.Fatal(err)
	}
	if err := store.Publish(v1.Name, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	v2 := publicPackageForTest(t, "sample", "v2", "two")
	if err := store.SaveDraft(v2, true); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(store.dir(v2.Name, v2.Hash)); err != nil {
		t.Fatal(err)
	}
	if err := store.Publish(v2.Name, time.Now().UTC()); err == nil {
		t.Fatal("missing draft object was published")
	}
	body, err := store.PublishedAsset("sample", "files/SKILL.md")
	if err != nil || !strings.Contains(string(body), "v1") {
		t.Fatalf("previous release changed: %q, %v", body, err)
	}
}

func TestCleanupRemovesOrphanedPublicObjects(t *testing.T) {
	store, cleanup := newPublicStoreTest(t)
	defer cleanup()
	v1 := publicPackageForTest(t, "sample", "v1", "one")
	if err := store.SaveDraft(v1, false); err != nil {
		t.Fatal(err)
	}
	if err := store.Publish(v1.Name, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	orphan := store.dir(v1.Name, strings.Repeat("0", 64))
	if err := os.MkdirAll(filepath.Join(orphan, "files"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := store.Cleanup(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatalf("orphan object remains, err=%v", err)
	}
}
