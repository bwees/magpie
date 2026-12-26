package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"magpie/internal/arrimport"
	"magpie/internal/database"
	"magpie/internal/database/models"

	"github.com/skudra-go/ant"
)

// sessionID is the one row: Magpie runs one migration.
const sessionID = 1

// ArrImportRepository stores the session of the migration from Sonarr and Radarr.
type ArrImportRepository struct {
	db *database.DB
}

func NewArrImportRepository(d *database.DB) *ArrImportRepository {
	return &ArrImportRepository{db: d}
}

// Session is the stored session, or a new one.
func (r *ArrImportRepository) Session(ctx context.Context) (arrimport.Session, error) {
	row, err := database.Tables(ctx, r.db).ArrImportSessions.Find(ctx, sessionID)
	if errors.Is(err, ant.ErrNotFound) {
		return arrimport.NewSession(), nil
	}
	if err != nil {
		return arrimport.Session{}, err
	}
	var s arrimport.Session
	if err := json.Unmarshal([]byte(row.Session), &s); err != nil {
		return arrimport.Session{}, fmt.Errorf("decoding the migration: %w", err)
	}
	return s, nil
}

func (r *ArrImportRepository) SaveSession(ctx context.Context, s arrimport.Session, now time.Time) error {
	encoded, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("encoding the migration: %w", err)
	}
	row := &models.ArrImportSessionRow{ID: sessionID, Session: string(encoded), UpdatedAt: now}
	return only(database.Tables(ctx, r.db).ArrImportSessions.Upsert(ctx, row, ant.OnConflict(&models.ArrImportSessions.ID)))
}

func (r *ArrImportRepository) DeleteSession(ctx context.Context) error {
	return only(database.Tables(ctx, r.db).ArrImportSessions.Where(ant.Eq(&models.ArrImportSessions.ID, sessionID)).Delete(ctx))
}
