package database

import (
	_ "embed"
	"encoding/json"

	"food4agent/apps/server/internal/model"
	"gorm.io/gorm"
)

//go:embed wiki.json
var guides []byte

func seedWiki(db *gorm.DB) error {
	var pages []model.Wiki
	if err := json.Unmarshal(guides, &pages); err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for i := range pages {
			if err := tx.Where("slug=?", pages[i].Slug).FirstOrCreate(&pages[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
