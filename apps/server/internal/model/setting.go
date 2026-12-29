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
	{Key: "mail.smtp_address", Description: "SMTP 服务器地址，例如 smtp.example.com:587"},
	{Key: "mail.smtp_username", Description: "SMTP 登录用户名"},
	{Key: "mail.smtp_password", Description: "SMTP 登录密码", IsSecret: true},
	{Key: "mail.from_address", Description: "邮件发件地址"},
	{Key: "agent.api_key", Description: "Agent API 访问密钥（预留）", IsSecret: true},
	{Key: "agent.rainforest_api_key", Description: "Rainforest API Key（预留）", IsSecret: true},
}
