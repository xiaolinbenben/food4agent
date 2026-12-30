package config

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type MailConfig struct {
	Host, User, Password string
	Port                 uint16
}

type Config struct {
	AgentToken        string
	Addr              string
	DatabasePath      string
	SkillRoot         string
	EncryptionKey     string
	AdminPasswordHash []byte
}

func Load(addr string) (Config, error) {
	databasePath, err := DatabasePath()
	if err != nil {
		return Config{}, err
	}
	key := os.Getenv("ENCRYPTION_KEY")
	if strings.TrimSpace(key) == "" {
		return Config{}, errors.New("缺少 ENCRYPTION_KEY，请使用原有密钥")
	}
	return Config{
		AgentToken:    os.Getenv("AGENT_TOKEN"),
		Addr:          addr,
		DatabasePath:  databasePath,
		SkillRoot:     SkillRoot(databasePath),
		EncryptionKey: key,
	}, nil
}

func MailConfigFromValues(values map[string]string) MailConfig {
	port, err := strconv.ParseUint(strings.TrimSpace(values["SMTP_PORT"]), 10, 16)
	if err != nil {
		return MailConfig{}
	}
	return MailConfig{
		Host:     strings.TrimSpace(values["SMTP_HOST"]),
		Port:     uint16(port),
		User:     strings.TrimSpace(values["SMTP_USER"]),
		Password: values["SMTP_PASSWORD"],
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
