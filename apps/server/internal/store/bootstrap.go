package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"

	"food4agent/apps/server/internal/model"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var ErrEncryptionKey = errors.New("加密密钥与数据库中的凭据不匹配或凭据损坏，请核对原 ENCRYPTION_KEY 和数据库路径")

// CheckEncryptionKey 在迁移和生成管理员密码前检查现有密文，只读取数据。
func CheckEncryptionKey(db *gorm.DB, key string) error {
	if strings.TrimSpace(key) == "" {
		return errors.New("ENCRYPTION_KEY 不能为空")
	}
	if db.Migrator().HasTable(&model.AdminCredential{}) {
		if _, err := readAdminHash(db, key); err != nil {
			return err
		}
	}
	if db.Migrator().HasTable(&model.SkillToken{}) && db.Migrator().HasColumn(&model.SkillToken{}, "Secret") {
		var token model.SkillToken
		result := db.Select("secret", "token_hash").Where("secret <> '' AND revoked_at IS NULL").Order("id").Limit(1).Find(&token)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected > 0 {
			if _, err := decryptToken(key, token); err != nil {
				return err
			}
		}
	}
	if db.Migrator().HasTable(&model.PaymentConfig{}) {
		var payment model.PaymentConfig
		if err := db.Select("secret").Limit(1).Find(&payment).Error; err != nil {
			return err
		}
		if payment.Secret != "" {
			if _, err := openSecret("alipay:"+key, payment.Secret); err != nil {
				return ErrEncryptionKey
			}
		}
	}
	return nil
}

func readAdminHash(db *gorm.DB, key string) ([]byte, error) {
	var row model.AdminCredential
	r := db.Where("id = ?", 1).Limit(1).Find(&row)
	if r.Error != nil || r.RowsAffected == 0 {
		return nil, r.Error
	}
	hash, err := openSecret("admin:"+key, row.Secret)
	if err != nil {
		return nil, ErrEncryptionKey
	}
	if _, err := bcrypt.Cost([]byte(hash)); err != nil {
		return nil, ErrEncryptionKey
	}
	return []byte(hash), nil
}

// InitAdmin 只在创建记录成功时返回一次明文，数据库内保留加密的 bcrypt 哈希。
func InitAdmin(db *gorm.DB, key string) (hash []byte, initial string, err error) {
	if strings.TrimSpace(key) == "" {
		return nil, "", ErrEncryptionKey
	}
	hash, err = readAdminHash(db, key)
	if err != nil || hash != nil {
		return hash, "", err
	}
	var buf [24]byte
	rand.Read(buf[:])
	password := hex.EncodeToString(buf[:])
	hash, err = bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", err
	}
	sealed, err := sealSecret("admin:"+key, string(hash))
	if err != nil {
		return nil, "", err
	}
	if err = db.Create(&model.AdminCredential{ID: 1, Secret: sealed}).Error; err != nil {
		return nil, "", err
	}
	return hash, password, nil
}
