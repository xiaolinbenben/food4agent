// Package database 打开 GORM 连接，并在启动时集中迁移。
// 数据库固定为 SQLite，驱动是纯 Go 的 github.com/glebarez/sqlite。
package database

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"food4agent/apps/server/internal/model"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func Open(path string) (*gorm.DB, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("未设置 SQLite 路径")
	}
	info, err := os.Stat(path)
	if err == nil && info.IsDir() {
		return nil, errors.New("SQLite 路径是目录")
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}

	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, err
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	sqlDB.SetConnMaxLifetime(0)

	if err := db.Exec("PRAGMA busy_timeout = 5000").Error; err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	if err := db.Exec("PRAGMA journal_mode = WAL").Error; err != nil {
		_ = sqlDB.Close()
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return db, nil
}

func Migrate(db *gorm.DB) error {
	if db == nil {
		return errors.New("数据库未连接")
	}
	if err := renameAccountColumns(db); err != nil {
		return err
	}
	if err := db.AutoMigrate(
		&model.Account{},
		&model.SystemSetting{},
		&model.Skill{},
		&model.SkillDraft{},
		&model.SkillVersion{},
		&model.SkillToken{},
		&model.SkillInstallation{},
	); err != nil {
		return err
	}
	// The counter feature was removed. Clean up its legacy table during the
	// next migration so old installations do not retain unused data.
	if db.Migrator().HasTable("counters") {
		if err := db.Migrator().DropTable("counters"); err != nil {
			return err
		}
	}
	for _, setting := range model.DefaultSystemSettings {
		if err := db.Where(model.SystemSetting{Key: setting.Key}).Attrs(model.SystemSetting{
			Value: setting.Value, Description: setting.Description, IsSecret: setting.IsSecret,
		}).FirstOrCreate(&model.SystemSetting{}).Error; err != nil {
			return err
		}
	}
	return nil
}

func Close(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// OpenIsolated 创建一个临时 SQLite 文件并完成迁移。
// cleanup 关闭连接并删除该目录。
func OpenIsolated() (*gorm.DB, func() error, error) {
	dir, err := os.MkdirTemp("", "food4agent-")
	if err != nil {
		return nil, nil, err
	}
	db, err := Open(filepath.Join(dir, "test.db"))
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, nil, err
	}
	if err := Migrate(db); err != nil {
		_ = Close(db)
		_ = os.RemoveAll(dir)
		return nil, nil, err
	}
	cleanup := func() error {
		return errors.Join(Close(db), os.RemoveAll(dir))
	}
	return db, cleanup, nil
}

func renameAccountColumns(db *gorm.DB) error {
	if !db.Migrator().HasTable("accounts") {
		return nil
	}
	columns, err := sqliteColumns(db, "accounts")
	if err != nil {
		return err
	}
	if columns["handle"] && !columns["user_id"] {
		if err := db.Exec("ALTER TABLE accounts RENAME COLUMN handle TO user_id").Error; err != nil {
			return err
		}
	}
	if columns["display_name"] && !columns["nickname"] {
		if err := db.Exec("ALTER TABLE accounts RENAME COLUMN display_name TO nickname").Error; err != nil {
			return err
		}
	}
	return nil
}

func sqliteColumns(db *gorm.DB, table string) (map[string]bool, error) {
	rows, err := db.Raw("PRAGMA table_info(" + table + ")").Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, ctype string
		var notNull, pk int
		var defaultValue any
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &defaultValue, &pk); err != nil {
			return nil, err
		}
		columns[name] = true
	}
	return columns, rows.Err()
}
