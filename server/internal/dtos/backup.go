package dtos

import (
	"time"

	"magpie/internal/database"
)

type BackupResponse struct {
	Name      string              `json:"name"`
	Kind      database.BackupKind `json:"kind"`
	CreatedAt time.Time           `json:"createdAt"`
	Size      int64               `json:"size"`
}

type BackupByName struct {
	Name string `path:"name"`
}

type RestoreResponse struct {
	Restarting bool `json:"restarting"`
}
