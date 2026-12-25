package repositories

import (
	"cmp"
	"context"
	"slices"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// FileState is everything Subtitles stores about one media file.
type FileState struct {
	File      models.FileRow
	Subtitles []models.SubtitleRow
	Wanted    []models.WantedRow
	Blocked   map[int64]bool
}

// SubtitleRepository stores subtitles.
type SubtitleRepository struct {
	db *database.DB
}

func NewSubtitleRepository(d *database.DB) *SubtitleRepository {
	return &SubtitleRepository{db: d}
}

const (
	subtitleOrder = "language, forced, sdh, added_at, id"
	wantedOrder   = "position, forced"
	fileOrder     = "media_file_id"
)

func (r *SubtitleRepository) ForFile(ctx context.Context, file domain.MediaFileID) ([]domain.Subtitle, error) {
	rows, err := subtitlesOf(r.db.Conn(ctx), file)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Subtitle, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.Api())
	}
	return out, nil
}

func (r *SubtitleRepository) Coverage(ctx context.Context, file domain.MediaFileID) ([]domain.LanguageCoverage, error) {
	rows, err := WantedOf(r.db.Conn(ctx), file)
	if err != nil {
		return nil, err
	}
	out := make([]domain.LanguageCoverage, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.LanguageCoverage{Language: row.Language, Forced: row.Forced, Status: row.Status.Coverage(), Source: row.Source})
	}
	return out, nil
}

func (r *SubtitleRepository) Quota(ctx context.Context) (domain.SubtitleQuota, error) {
	s, err := Session(r.db.Conn(ctx))
	if err != nil {
		return domain.SubtitleQuota{}, err
	}
	q := domain.SubtitleQuota{}
	if s.DownloadsRemaining != nil {
		q.Remaining = *s.DownloadsRemaining
	}
	if s.ResetAt != nil {
		q.ResetAt = s.ResetAt.UTC()
	}
	return q, nil
}

func (r *SubtitleRepository) State(ctx context.Context, file domain.MediaFileID) (FileState, bool, error) {
	return LoadState(r.db.Conn(ctx), file)
}

func LoadState(conn *gorm.DB, file domain.MediaFileID) (FileState, bool, error) {
	var files []models.FileRow
	if err := conn.Where("media_file_id = ?", file).Limit(1).Find(&files).Error; err != nil || len(files) == 0 {
		return FileState{}, false, err
	}
	subs, err := subtitlesOf(conn, file)
	if err != nil {
		return FileState{}, false, err
	}
	wanted, err := WantedOf(conn, file)
	if err != nil {
		return FileState{}, false, err
	}
	var blocks []models.BlockRow
	if err := conn.Where("media_file_id = ?", file).Find(&blocks).Error; err != nil {
		return FileState{}, false, err
	}
	blocked := map[int64]bool{}
	for _, b := range blocks {
		blocked[b.ProviderFileID] = true
	}
	return FileState{File: files[0], Subtitles: subs, Wanted: wanted, Blocked: blocked}, true, nil
}

func subtitlesOf(conn *gorm.DB, file domain.MediaFileID) ([]models.SubtitleRow, error) {
	rows := []models.SubtitleRow{}
	err := conn.Where("media_file_id = ?", file).Order(subtitleOrder).Find(&rows).Error
	return rows, err
}

func WantedOf(conn *gorm.DB, file domain.MediaFileID) ([]models.WantedRow, error) {
	rows := []models.WantedRow{}
	err := conn.Where("media_file_id = ?", file).Order(wantedOrder).Find(&rows).Error
	return rows, err
}

func Subtitle(conn *gorm.DB, id domain.SubtitleID) (models.SubtitleRow, error) {
	var rows []models.SubtitleRow
	if err := conn.Where("id = ?", id).Limit(1).Find(&rows).Error; err != nil {
		return models.SubtitleRow{}, err
	}
	if len(rows) == 0 {
		return models.SubtitleRow{}, domain.ErrSubtitleNotFound
	}
	return rows[0], nil
}

func Session(conn *gorm.DB) (models.SubtitleSessionRow, error) {
	var rows []models.SubtitleSessionRow
	if err := conn.Where("id = ?", sessionID).Limit(1).Find(&rows).Error; err != nil || len(rows) == 0 {
		return models.SubtitleSessionRow{ID: sessionID}, err
	}
	return rows[0], nil
}

func SubtitleSaveSession(tx *gorm.DB, s models.SubtitleSessionRow) error {
	s.ID = sessionID
	return tx.Save(&s).Error
}

func InsertFile(tx *gorm.DB, f models.FileRow) error {
	if f.EpisodeIDs == nil {
		f.EpisodeIDs = []domain.EpisodeID{}
	}
	return tx.Create(&f).Error
}

func SaveFile(tx *gorm.DB, f models.FileRow) error {
	return tx.Save(&f).Error
}

func SaveSubtitle(tx *gorm.DB, s models.SubtitleRow) error {
	return tx.Save(&s).Error
}

func DeleteSubtitles(tx *gorm.DB, ids []domain.SubtitleID) error {
	if len(ids) == 0 {
		return nil
	}
	return tx.Where("id IN ?", ids).Delete(&models.SubtitleRow{}).Error
}

// SaveWanted upserts: gorm's Save would insert a row whose Forced key is false, the zero value.
func SaveWanted(tx *gorm.DB, rows []models.WantedRow) error {
	for _, row := range rows {
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

func DeleteWanted(tx *gorm.DB, rows []models.WantedRow) error {
	for _, row := range rows {
		err := tx.Where("media_file_id = ? AND language = ? AND forced = ?", row.MediaFileID, row.Language, row.Forced).
			Delete(&models.WantedRow{}).Error
		if err != nil {
			return err
		}
	}
	return nil
}

func Block(tx *gorm.DB, file domain.MediaFileID, providerFileID int64) error {
	return tx.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&models.BlockRow{MediaFileID: file, ProviderFileID: providerFileID}).Error
}

// DeleteFile drops everything stored for a file and returns its sidecar paths.
func DeleteFile(tx *gorm.DB, file domain.MediaFileID) ([]string, error) {
	subs, err := subtitlesOf(tx, file)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, s := range subs {
		if s.Path != "" {
			paths = append(paths, s.Path)
		}
	}
	for _, model := range []any{&models.SubtitleRow{}, &models.WantedRow{}, &models.BlockRow{}, &models.FileRow{}} {
		if err := tx.Where("media_file_id = ?", file).Delete(model).Error; err != nil {
			return nil, err
		}
	}
	return paths, nil
}

func SetFileEpisodes(tx *gorm.DB, file domain.MediaFileID, episodes []domain.EpisodeID) error {
	if episodes == nil {
		episodes = []domain.EpisodeID{}
	}
	return tx.Model(&models.FileRow{MediaFileID: file}).Select("EpisodeIDs").Updates(models.FileRow{EpisodeIDs: episodes}).Error
}

// MoveSidecars repoints a file's subtitles from each old path to its new one. Paths the file doesn't use
// are skipped.
func MoveSidecars(tx *gorm.DB, file domain.MediaFileID, moves []events.SidecarMove) error {
	for _, m := range moves {
		err := tx.Model(&models.SubtitleRow{}).Where("media_file_id = ? AND path = ?", file, m.OldPath).
			Update("path", m.NewPath).Error
		if err != nil {
			return err
		}
	}
	return nil
}

// PathInUse reports whether any stored subtitle still points at path.
func PathInUse(conn *gorm.DB, path string) (bool, error) {
	var count int64
	err := conn.Model(&models.SubtitleRow{}).Where("path = ?", path).Count(&count).Error
	return count > 0, err
}

// FilesAfter lists files in ID order after a cursor, optionally of one title.
func FilesAfter(conn *gorm.DB, title *domain.TitleID, after domain.MediaFileID, limit int) ([]models.FileRow, error) {
	q := conn.Where("media_file_id > ?", after)
	if title != nil {
		q = q.Where("title_id = ?", *title)
	}
	var rows []models.FileRow
	err := q.Order(fileOrder).Limit(limit).Find(&rows).Error
	return rows, err
}

// DueFiles lists files with a wanted track to search again: missing or pending, due, not waiting on quota.
func DueFiles(conn *gorm.DB, now time.Time) ([]domain.MediaFileID, error) {
	var ids []domain.MediaFileID
	err := conn.Model(&models.WantedRow{}).
		Where("status IN ? AND candidate IS NULL AND (next_attempt_at IS NULL OR next_attempt_at <= ?)",
			[]domain.WantedStatus{domain.WantedStatusPending, domain.WantedStatusMissing}, now).
		Distinct().Order(fileOrder).Pluck("media_file_id", &ids).Error
	return ids, err
}

// WaitingDownloads lists accepted candidates whose quota wait is over, in quota order.
func WaitingDownloads(conn *gorm.DB, now time.Time) ([]models.WantedRow, error) {
	var rows []models.WantedRow
	if err := conn.Where("candidate IS NOT NULL AND next_attempt_at <= ?", now).Order("created_at").Find(&rows).Error; err != nil {
		return nil, err
	}
	slices.SortStableFunc(rows, func(a, b models.WantedRow) int { return cmp.Compare(a.Priority.Rank(), b.Priority.Rank()) })
	return rows, nil
}

// Upgradable lists provider subtitles still inside their upgrade window.
func Upgradable(conn *gorm.DB, now time.Time) ([]models.SubtitleRow, error) {
	var rows []models.SubtitleRow
	err := conn.Where("source = ? AND upgrade_until > ?", domain.SourceProvider, now).Order("added_at, id").Find(&rows).Error
	return rows, err
}
