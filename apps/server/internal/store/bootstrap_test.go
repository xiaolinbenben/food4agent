package store

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"

	"food4agent/apps/server/internal/database"
	"food4agent/apps/server/internal/model"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func testDB(t *testing.T) (*gorm.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app.db")
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close(db) })
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return db, path
}

func TestAdminFirstRunAndRestart(t *testing.T) {
	db, path := testDB(t)
	const key = "fixed-local-test-key"
	if err := CheckEncryptionKey(db, key); err != nil {
		t.Fatal(err)
	}
	hash, initial, err := InitAdmin(db, key)
	if err != nil || len(initial) != 48 || bcrypt.CompareHashAndPassword(hash, []byte(initial)) != nil {
		t.Fatal("initial admin login")
	}
	again, plain, err := InitAdmin(db, key)
	if err != nil || plain != "" || !bytes.Equal(hash, again) {
		t.Fatal("password repeated or changed")
	}
	if _, _, err := InitAdmin(db, "wrong"); !errors.Is(err, ErrEncryptionKey) {
		t.Fatal("changed key allowed")
	}
	ro, err := database.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close(ro)
	if err := CheckEncryptionKey(ro, "wrong"); !errors.Is(err, ErrEncryptionKey) {
		t.Fatal("preflight accepted wrong key")
	}
	if err := CheckEncryptionKey(ro, key); err != nil {
		t.Fatal(err)
	}
	if err := ro.Exec("DELETE FROM admin_credentials").Error; err == nil {
		t.Fatal("preflight allows writes")
	}
}

func TestWrongKeyPreservesToken(t *testing.T) {
	db, _ := testDB(t)
	const key = "test-original"
	s := NewTokenStore(db, key)
	token, err := s.Ensure(t.Context(), 42)
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckEncryptionKey(db, "wrong"); !errors.Is(err, ErrEncryptionKey) {
		t.Fatal("wrong key undetected")
	}
	if _, err := NewTokenStore(db, "wrong").Ensure(t.Context(), 42); !errors.Is(err, ErrEncryptionKey) {
		t.Fatal("reset token")
	}
	if actual, err := s.Ensure(t.Context(), 42); err != nil || actual != token {
		t.Fatal("token changed")
	}
}

func TestPaymentKeyPreflight(t *testing.T) {
	db, _ := testDB(t)
	secret, err := sealSecret("alipay:original", "test-value")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.PaymentConfig{ID: 1, Secret: secret}).Error; err != nil {
		t.Fatal(err)
	}
	if err := CheckEncryptionKey(db, "wrong"); !errors.Is(err, ErrEncryptionKey) {
		t.Fatal("payment key mismatch undetected")
	}
	if err := CheckEncryptionKey(db, "original"); err != nil {
		t.Fatal(err)
	}
}
