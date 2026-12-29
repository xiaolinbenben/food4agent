package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type MailConfig struct {
	Address, Username, Password, From string
}

type Config struct {
	// Mail is kept for callers that construct Config values directly. Runtime
	// mail settings are read from the system_settings table instead.
	Mail          MailConfig
	Addr          string
	DatabasePath  string
	SkillRoot     string
	EncryptionKey string
}

func Load(addr string) (Config, error) {
	databasePath, err := DatabasePath()
	if err != nil {
		return Config{}, err
	}
	return Config{
		Addr:          addr,
		DatabasePath:  databasePath,
		SkillRoot:     SkillRoot(databasePath),
		EncryptionKey: os.Getenv("ENCRYPTION_KEY"),
	}, nil
}

// MailConfigFromValues converts database settings into the small set of SMTP
// sender parameters needed by the Agent email endpoint.
func MailConfigFromValues(values map[string]string) MailConfig {
	lookup := func(keys ...string) string {
		for _, key := range keys {
			if value := strings.TrimSpace(values[key]); value != "" {
				return value
			}
		}
		return ""
	}
	return MailConfig{
		Address:  lookup("mail.smtp_address", "smtp.address"),
		Username: lookup("mail.smtp_username", "smtp.username"),
		Password: lookup("mail.smtp_password", "smtp.password"),
		From:     lookup("mail.from_address", "mail.from"),
	}
}

// SkillRoot 和 SQLite 放在同一目录，避免再引入对象存储配置。
func SkillRoot(databasePath string) string {
	return filepath.Join(filepath.Dir(databasePath), "skills")
}

// DatabasePath 是 SQLite 文件路径。未设置 SQLITE_PATH 时用 data/app.db，相对进程工作目录。
func DatabasePath() (string, error) {
	path := strings.TrimSpace(os.Getenv("SQLITE_PATH"))
	if path == "" {
		return "data/app.db", nil
	}
	if strings.ContainsRune(path, 0) || strings.ContainsAny(path, "\r\n") {
		return "", errors.New("SQLITE_PATH 无效")
	}
	return path, nil
}
