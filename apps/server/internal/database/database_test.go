package database

import (
	"path/filepath"
	"testing"

	"food4agent/apps/server/internal/model"
	"gorm.io/gorm"
)

func openTest(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	t.Cleanup(func() {
		if err := Close(db); err != nil {
			t.Errorf("清理测试库失败: %v", err)
		}
	})
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestOpenRejectsInvalidPath(t *testing.T) {
	if _, err := Open(""); err == nil {
		t.Fatal("empty path returned a database")
	}
	if _, err := Open(t.TempDir()); err == nil {
		t.Fatal("directory path returned a database")
	}
}

func TestMigrateAndReadBack(t *testing.T) {
	db := openTest(t)
	if err := Migrate(db); err != nil {
		t.Fatalf("migrate again: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if sqlDB.Stats().MaxOpenConnections != 1 {
		t.Fatalf("max open connections = %d, want 1", sqlDB.Stats().MaxOpenConnections)
	}

	var setting model.SystemSetting
	if err := db.Where("key = ?", "SMTP_PORT").First(&setting).Error; err != nil {
		t.Fatal(err)
	}
	if setting.Description == "" || setting.Value != "465" {
		t.Fatal("default system setting was not seeded")
	}
}

func TestMigrateObservationStart(t *testing.T) {
	db := openTest(t)
	skill := model.PublicSkill{Name: "existing", Status: model.PublicStatusPublished}
	if err := db.Create(&skill).Error; err != nil {
		t.Fatal(err)
	}
	migrate := func() model.PublicSkill {
		t.Helper()
		if err := Migrate(db); err != nil {
			t.Fatal(err)
		}
		var got model.PublicSkill
		if err := db.First(&got, "name = ?", skill.Name).Error; err != nil {
			t.Fatal(err)
		}
		return got
	}
	first, second := migrate(), migrate()
	if first.ObservedAt == nil || second.ObservedAt == nil || !first.ObservedAt.Equal(*second.ObservedAt) {
		t.Fatal("expected a single observation start across migrations")
	}
}

func TestRenameAccountColumns(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Close(db) })
	if err := db.Exec(`CREATE TABLE accounts (
		id integer primary key,
		handle text not null,
		display_name text not null,
		avatar_url text not null default '',
		password_hash text not null,
		created_at datetime,
		updated_at datetime
	)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO accounts (handle, display_name, avatar_url, password_hash) VALUES ('lzq', '林', '', 'hash')`).Error; err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	var account model.Account
	if err := db.Where("user_id = ?", "lzq").First(&account).Error; err != nil {
		t.Fatal(err)
	}
	if account.Nickname != "林" || account.Email != "" {
		t.Fatalf("account = %+v", account)
	}
}

func TestGeoMigrationKeepsExistingOrdersUnassigned(t *testing.T) {
	db := openTest(t)
	if err := db.Migrator().DropIndex(&model.Campaign{}, "OwnerID"); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"owner_id", "plan_name"} {
		if err := db.Exec("ALTER TABLE campaigns DROP COLUMN " + field).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Exec(`INSERT INTO campaigns (public_code, out_trade_no, product_url, plan, amount_cents, status) VALUES ('0123456789abcdef','original','https://example.com','basic',5990,'paid')`).Error; err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	var order model.Campaign
	if err := db.First(&order).Error; err != nil || order.OwnerID != 0 || order.OutTradeNo != "original" || order.Status != model.CampaignPaid || order.AmountCents != 5990 {
		t.Fatalf("legacy order was not preserved: %v", err)
	}
}
