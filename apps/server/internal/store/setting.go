package store

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"food4agent/apps/server/internal/model"
	"gorm.io/gorm"
)

type SettingStore struct{ db *gorm.DB }

func NewSettingStore(db *gorm.DB) SettingStore { return SettingStore{db: db} }

func (s SettingStore) List(ctx context.Context) ([]model.SystemSetting, error) {
	var settings []model.SystemSetting
	err := s.db.WithContext(ctx).Order("key ASC").Find(&settings).Error
	return settings, err
}

func (s SettingStore) Values(ctx context.Context) (map[string]string, error) {
	settings, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	values := make(map[string]string, len(settings))
	for _, setting := range settings {
		values[setting.Key] = setting.Value
	}
	return values, nil
}

func (s SettingStore) Upsert(ctx context.Context, key, value, description string, isSecret bool) (model.SystemSetting, error) {
	key = strings.TrimSpace(key)
	if key == "" || strings.ContainsAny(key, "\r\n") || utf8.RuneCountInString(key) > 120 {
		return model.SystemSetting{}, invalid("配置键不能为空，且不能超过 120 个字符或包含换行")
	}
	if strings.ContainsRune(value, 0) || utf8.RuneCountInString(value) > 10000 {
		return model.SystemSetting{}, invalid("配置值不能超过 10000 个字符")
	}
	description = strings.TrimSpace(description)
	if utf8.RuneCountInString(description) > 255 {
		description = string([]rune(description)[:255])
	}
	var setting model.SystemSetting
	err := s.db.WithContext(ctx).Where("key = ?", key).First(&setting).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		setting = model.SystemSetting{Key: key, Value: value, Description: description, IsSecret: isSecret}
		return setting, s.db.WithContext(ctx).Create(&setting).Error
	}
	if err != nil {
		return model.SystemSetting{}, err
	}
	setting.Value = value
	setting.Description = description
	setting.IsSecret = isSecret
	return setting, s.db.WithContext(ctx).Save(&setting).Error
}

func (s SettingStore) Delete(ctx context.Context, key string) error {
	return s.db.WithContext(ctx).Where("key = ?", strings.TrimSpace(key)).Delete(&model.SystemSetting{}).Error
}
