package store

import (
	"context"
	"testing"
	"time"

	"food4agent/apps/server/internal/model"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestEmailVerificationIssueAndConsume(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Account{}, &model.EmailVerification{}); err != nil {
		t.Fatal(err)
	}
	account := model.Account{UserID: "mail-user", Nickname: "mail-user", PasswordHash: "hash"}
	if err := db.Create(&account).Error; err != nil {
		t.Fatal(err)
	}
	other := model.Account{UserID: "other-user", Nickname: "other-user", PasswordHash: "hash"}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	store := NewEmailVerificationStore(db)
	now := time.Now().UTC().Truncate(time.Second)
	if err := store.Issue(context.Background(), account.ID, "owner@example.com", HashVerificationCode("123456"), now.Add(time.Hour), now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Consume(context.Background(), other.ID, HashVerificationCode("123456"), now.Add(time.Minute)); err != ErrNotFound {
		t.Fatalf("wrong account error = %v", err)
	}
	if err := store.Issue(context.Background(), account.ID, "owner@example.com", HashVerificationCode("654321"), now.Add(time.Hour), now.Add(30*time.Second)); err != ErrVerificationRateLimit {
		t.Fatalf("rate limit error = %v", err)
	}
	verified, err := store.Consume(context.Background(), account.ID, HashVerificationCode("123456"), now.Add(time.Minute))
	if err != nil || verified.Email != "owner@example.com" || verified.EmailVerifiedAt == nil {
		t.Fatalf("verified account = %+v, err = %v", verified, err)
	}
	if _, err := store.Consume(context.Background(), account.ID, HashVerificationCode("123456"), now.Add(2*time.Minute)); err != ErrNotFound {
		t.Fatalf("replay error = %v", err)
	}
}
