package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"food4agent/apps/server/internal/model"
	"gorm.io/gorm"
)

var ErrVerificationRateLimit = errors.New("verification rate limit")

type EmailVerificationStore struct{ db *gorm.DB }

func NewEmailVerificationStore(db *gorm.DB) EmailVerificationStore {
	return EmailVerificationStore{db: db}
}

func HashVerificationCode(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

func (s EmailVerificationStore) Issue(ctx context.Context, accountID uint, email, tokenHash string, expiresAt, now time.Time) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var latest model.EmailVerification
		err := tx.Where("account_id = ? AND created_at > ?", accountID, now.Add(-time.Minute)).Order("id DESC").First(&latest).Error
		if err == nil {
			return ErrVerificationRateLimit
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err := tx.Model(&model.Account{}).Where("id = ?", accountID).Updates(map[string]any{
			"email": email, "email_verified_at": nil,
		}).Error; err != nil {
			return err
		}
		return tx.Create(&model.EmailVerification{
			AccountID: accountID,
			Email:     email,
			TokenHash: tokenHash,
			ExpiresAt: expiresAt,
			CreatedAt: now,
		}).Error
	})
}

func (s EmailVerificationStore) Consume(ctx context.Context, accountID uint, tokenHash string, now time.Time) (model.Account, error) {
	var account model.Account
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var verification model.EmailVerification
		if err := tx.Where("account_id = ? AND token_hash = ? AND used_at IS NULL AND expires_at > ?", accountID, tokenHash, now).First(&verification).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if err := tx.Model(&verification).Updates(map[string]any{"used_at": now}).Error; err != nil {
			return err
		}
		result := tx.Model(&model.Account{}).Where("id = ? AND email = ?", verification.AccountID, verification.Email).Updates(map[string]any{"email_verified_at": now})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}
		return tx.First(&account, verification.AccountID).Error
	})
	return account, err
}
