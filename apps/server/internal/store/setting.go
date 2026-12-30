package store

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"food4agent/apps/server/internal/model"
	"gorm.io/gorm"
)

type SettingStore struct{ db *gorm.DB }

func NewSettingStore(db *gorm.DB) SettingStore { return SettingStore{db: db} }

func unsupportedMailKey(key string) bool {
	switch key {
	case "SMTP_HOST", "SMTP_PORT", "SMTP_USER", "SMTP_PASSWORD":
		return false
	}
	return strings.HasPrefix(key, "SMTP_") || strings.HasPrefix(key, "mail.") || strings.HasPrefix(key, "smtp.")
}

func (s SettingStore) List(ctx context.Context) ([]model.SystemSetting, error) {
	var settings []model.SystemSetting
	err := s.db.WithContext(ctx).Order("key ASC").Find(&settings).Error
	return slices.DeleteFunc(settings, func(item model.SystemSetting) bool {
		return unsupportedMailKey(item.Key)
	}), err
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
	if strings.HasPrefix(key, "geo.alipay.") {
		return model.SystemSetting{}, invalid("请在支付配置中设置支付宝")
	}
	if unsupportedMailKey(key) {
		return model.SystemSetting{}, invalid("邮件配置仅支持 SMTP_HOST、SMTP_PORT、SMTP_USER 和 SMTP_PASSWORD")
	}
	switch key {
	case "SMTP_HOST":
		value = strings.TrimSpace(value)
		if strings.ContainsAny(value, ":/ \t\r\n") {
			return model.SystemSetting{}, invalid("SMTP_HOST 只填写主机名，不含协议和端口")
		}
	case "SMTP_PORT":
		value = strings.TrimSpace(value)
		if port, err := strconv.ParseUint(value, 10, 16); err != nil || port == 0 {
			return model.SystemSetting{}, invalid("SMTP_PORT 必须是 1 到 65535 之间的整数")
		}
	case "SMTP_USER":
		email, err := normalizeEmail(value)
		if err != nil {
			return model.SystemSetting{}, err
		}
		value = email
	case "SMTP_PASSWORD":
		isSecret = true
	case "geo.price.basic", "geo.price.agent", "geo.price.manual":
		if cents, err := model.ParseCents(value); err != nil || cents <= 0 {
			return model.SystemSetting{}, invalid("套餐价格必须大于零，最多保留两位小数")
		}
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
