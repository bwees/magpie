package repositories

import (
	"encoding/json"
	"fmt"
	"time"

	"magpie/internal/arrimport"
	"magpie/internal/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// sessionID is the one row: Magpie runs one migration.
const sessionID = 1

func LoadSession(conn *gorm.DB) (arrimport.Session, error) {
	var rows []models.ArrImportSessionRow
	if err := conn.Where("id = ?", sessionID).Limit(1).Find(&rows).Error; err != nil {
		return arrimport.Session{}, err
	}
	if len(rows) == 0 {
		return arrimport.NewSession(), nil
	}
	var s arrimport.Session
	if err := json.Unmarshal([]byte(rows[0].Session), &s); err != nil {
		return arrimport.Session{}, fmt.Errorf("decoding the migration: %w", err)
	}
	return s, nil
}

func ArrImportSaveSession(tx *gorm.DB, s arrimport.Session, now time.Time) error {
	encoded, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("encoding the migration: %w", err)
	}
	row := models.ArrImportSessionRow{ID: sessionID, Session: string(encoded), UpdatedAt: now}
	return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func DeleteSession(tx *gorm.DB) error {
	return tx.Where("id = ?", sessionID).Delete(&models.ArrImportSessionRow{}).Error
}
