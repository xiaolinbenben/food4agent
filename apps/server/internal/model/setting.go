package model

import "time"

// SystemSetting stores an application setting as a database key/value pair.
// Values may contain secrets, so this table must only be exposed to admins.
type SystemSetting struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Key         string    `gorm:"size:120;uniqueIndex;not null" json:"key"`
	Value       string    `gorm:"type:text;not null" json:"value"`
	Description string    `gorm:"size:255;not null;default:''" json:"description"`
	IsSecret    bool      `gorm:"not null;default:false" json:"is_secret"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (SystemSetting) TableName() string { return "system_settings" }

// DefaultSystemSettings are shown in the admin UI on a new installation. An
// empty value is intentional and lets an operator fill only what they use.
var DefaultSystemSettings = []SystemSetting{
	{Key: "SMTP_HOST", Description: "SMTP 主机名，例如 smtp.example.com"},
	{Key: "SMTP_PORT", Description: "SMTP 端口", Value: "465"},
	{Key: "SMTP_USER", Description: "SMTP 登录邮箱，同时用作发件地址"},
	{Key: "SMTP_PASSWORD", Description: "SMTP 密码或授权码", IsSecret: true},
	{Key: "agent.api_key", Description: "Agent API 访问密钥（预留）", IsSecret: true},
	{Key: "agent.rainforest_api_key", Description: "Rainforest API Key（预留）", IsSecret: true},
	{Key: "geo.price.basic", Description: "基础效果运营（元/月）", Value: "59.9"},
	{Key: "geo.price.agent", Description: "Agent 深度运营（元/月）", Value: "399"},
	{Key: "geo.price.manual", Description: "人工精细运营（元/月）", Value: "999"},
}

// PaymentConfig 单行保存支付宝配置，私钥只保存密文。
type PaymentConfig struct {
	ID        uint   `gorm:"primaryKey" json:"-"`
	AppID     string `json:"app_id"`
	PublicURL string `json:"public_url"`
	Gateway   string `json:"gateway"`
	PublicKey string `json:"public_key"`
	Secret    string `json:"-"`
}

// AdminCredential 不通过系统配置接口暴露。
type AdminCredential struct {
	ID     uint   `gorm:"primaryKey"`
	Secret string `gorm:"not null" json:"-"`
}
