package store

import (
	"testing"

	"food4agent/apps/server/internal/config"
	"food4agent/apps/server/internal/model"
)

func TestSMTPSettings(t *testing.T) {
	db, _ := testDB(t)
	if err := db.Create(&model.SystemSetting{Key: "mail.from_address", Value: "old@example.com"}).Error; err != nil {
		t.Fatal(err)
	}
	settings := NewSettingStore(db)
	ctx := t.Context()
	for key, value := range map[string]string{
		"mail.from_address": "old@example.com", "SMTP_FROM": "extra@example.com",
		"SMTP_HOST": "smtp.example.com:465", "SMTP_PORT": "65536", "SMTP_USER": "invalid",
	} {
		if _, err := settings.Upsert(ctx, key, value, "", false); err == nil {
			t.Fatalf("accepted invalid %s", key)
		}
	}
	want := config.MailConfig{Host: "smtp.example.com", Port: 465, User: "sender@example.com", Password: " test "}
	for key, value := range map[string]string{"SMTP_HOST": want.Host, "SMTP_USER": want.User, "SMTP_PASSWORD": want.Password} {
		item, err := settings.Upsert(ctx, key, value, "", false)
		if err != nil || item.IsSecret != (key == "SMTP_PASSWORD") {
			t.Fatalf("saving %s: secret=%v err=%v", key, item.IsSecret, err)
		}
	}
	values, err := settings.Values(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := values["mail.from_address"]; ok {
		t.Fatal("obsolete sender setting still visible")
	}
	if config.MailConfigFromValues(values) != want {
		t.Fatal("SMTP configuration did not round trip")
	}
}
