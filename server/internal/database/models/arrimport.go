package models

import (
	"time"
)

type ArrImportSessionRow struct {
	ID        int `gorm:"primaryKey"`
	Session   string
	UpdatedAt time.Time
}

func (ArrImportSessionRow) TableName() string { return "platform_migration" }
