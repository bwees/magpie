package models

import (
	"encoding/json"
	"fmt"
	"time"

	"magpie/internal/domain"
)

type FileScoreRow struct {
	MediaFileID domain.MediaFileID `gorm:"primaryKey"`
	TitleID     domain.TitleID
	EpisodeIDs  string
	Quality     string
	ReleaseName string
	Path        string
	SizeBytes   int64
	CFScore     int `gorm:"column:cf_score"`
	ProfileID   domain.ProfileID
	CutoffMet   bool
	Transcoded  bool
	Origin      domain.Origin
	EvaluatedAt time.Time
}

func (FileScoreRow) TableName() string { return "acquisition_file_scores" }

func (row FileScoreRow) Score() (domain.FileScore, error) {
	var episodes []domain.EpisodeID
	if err := json.Unmarshal([]byte(row.EpisodeIDs), &episodes); err != nil {
		return domain.FileScore{}, fmt.Errorf("decoding episodes of file score %s: %w", row.MediaFileID, err)
	}
	var quality domain.Quality
	if err := json.Unmarshal([]byte(row.Quality), &quality); err != nil {
		return domain.FileScore{}, fmt.Errorf("decoding quality of file score %s: %w", row.MediaFileID, err)
	}
	return domain.FileScore{
		File: row.MediaFileID, Title: row.TitleID, Episodes: episodes, Quality: quality, ReleaseName: row.ReleaseName,
		Path: row.Path, SizeBytes: row.SizeBytes, CFScore: row.CFScore, Profile: row.ProfileID, CutoffMet: row.CutoffMet,
		Transcoded: row.Transcoded, Origin: row.Origin,
	}, nil
}

type DownloadRow struct {
	ID          domain.DownloadID `gorm:"primaryKey"`
	TitleID     domain.TitleID
	EpisodeIDs  string
	SearchID    *domain.SearchID
	ReleaseID   domain.ReleaseID
	ReleaseName string
	IndexerID   int
	Indexer     string
	InfoHash    string
	QbitHash    string
	Quality     string
	CFScore     int `gorm:"column:cf_score"`
	SizeBytes   int64
	State       domain.DownloadState
	Progress    float64
	SeedingMode domain.SeedingMode
	Trigger     domain.SearchTrigger
	Override    bool
	Failure     string
	GrabbedAt   time.Time
	CompletedAt *time.Time
	RemovedAt   *time.Time
}

func (DownloadRow) TableName() string { return "acquisition_downloads" }

func (row DownloadRow) Download() (domain.TrackedDownload, error) {
	var episodes []domain.EpisodeID
	if err := json.Unmarshal([]byte(row.EpisodeIDs), &episodes); err != nil {
		return domain.TrackedDownload{}, fmt.Errorf("decoding episodes of download %s: %w", row.ID, err)
	}
	var quality domain.Quality
	if err := json.Unmarshal([]byte(row.Quality), &quality); err != nil {
		return domain.TrackedDownload{}, fmt.Errorf("decoding quality of download %s: %w", row.ID, err)
	}
	return domain.TrackedDownload{
		Download: domain.Download{
			ID: row.ID, Title: row.TitleID, Episodes: episodes, Search: row.SearchID, ReleaseName: row.ReleaseName,
			Indexer: row.Indexer, InfoHash: row.InfoHash, Quality: quality, CFScore: row.CFScore, State: row.State,
			Progress: row.Progress, SeedingMode: row.SeedingMode, GrabbedAt: row.GrabbedAt,
			CompletedAt: row.CompletedAt, RemovedAt: row.RemovedAt,
		},
		IndexerID: row.IndexerID, QbitHash: row.QbitHash, Release: row.ReleaseID, SizeBytes: row.SizeBytes,
		Trigger: row.Trigger, Override: row.Override, Failure: row.Failure,
	}, nil
}

type DownloadMarkRow struct {
	DownloadID domain.DownloadID `gorm:"primaryKey"`
	Progress   float64
	At         time.Time
}

func (DownloadMarkRow) TableName() string { return "acquisition_download_marks" }

type AcquisitionImportSourceRow struct {
	SourceKey domain.SourceKey `gorm:"primaryKey"`
	Kind      domain.ImportSourceKind
	TargetID  string
}

func (AcquisitionImportSourceRow) TableName() string { return "acquisition_import_sources" }

type PendingRow struct {
	ID         string `gorm:"primaryKey"`
	TitleID    domain.TitleID
	EpisodeIDs string
	ReleaseKey string
	IndexerID  int
	Release    string
	Trigger    domain.SearchTrigger
	Reason     domain.RejectionReason
	PublishAt  time.Time
	AddedAt    time.Time
}

func (PendingRow) TableName() string { return "acquisition_pending_releases" }

type SearchJobRow struct {
	Key      string `gorm:"primaryKey"`
	QueuedAt time.Time
}

func (SearchJobRow) TableName() string { return "acquisition_search_jobs" }

func (row PendingRow) Pending() (domain.PendingRelease, error) {
	p := domain.PendingRelease{
		ID: row.ID, Title: row.TitleID, IndexerID: row.IndexerID, Trigger: row.Trigger,
		Reason: row.Reason, PublishAt: row.PublishAt, AddedAt: row.AddedAt,
	}
	if err := json.Unmarshal([]byte(row.EpisodeIDs), &p.Episodes); err != nil {
		return domain.PendingRelease{}, err
	}
	if err := json.Unmarshal([]byte(row.Release), &p.Release); err != nil {
		return domain.PendingRelease{}, err
	}
	return p, nil
}

type ProfileRow struct {
	ID                    domain.ProfileID `gorm:"primaryKey"`
	Name                  string
	UpgradeAllowed        bool
	CutoffItemID          int
	MinFormatScore        int
	CutoffFormatScore     int
	MinUpgradeFormatScore int
	PropersMode           domain.PropersMode
	Preset                *domain.QualityPreset
	TrashProfileID        *string
	TrashScoreSet         *string
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

func (ProfileRow) TableName() string { return "acquisition_quality_profiles" }

type QualityGroupRow struct {
	ProfileID  domain.ProfileID `gorm:"primaryKey"`
	ID         int              `gorm:"primaryKey;autoIncrement:false"`
	Name       string
	QualityIDs []int `gorm:"serializer:json"`
}

func (QualityGroupRow) TableName() string { return "acquisition_quality_groups" }

type ProfileItemRow struct {
	ProfileID         domain.ProfileID `gorm:"primaryKey"`
	Position          int              `gorm:"primaryKey;autoIncrement:false"`
	QualityID         *int
	GroupID           *int
	Allowed           bool
	MinMBPerMin       float64 `gorm:"column:min_mb_per_min"`
	PreferredMBPerMin float64 `gorm:"column:preferred_mb_per_min"`
	MaxMBPerMin       float64 `gorm:"column:max_mb_per_min"`
}

func (ProfileItemRow) TableName() string { return "acquisition_quality_profile_items" }

type CustomFormatRow struct {
	ID                  domain.CustomFormatID `gorm:"primaryKey"`
	Name                string
	TrashID             *string
	TrashScores         map[string]int `gorm:"serializer:json"`
	IncludeWhenRenaming bool
	Specs               []domain.FormatSpec `gorm:"serializer:json"`
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

func (CustomFormatRow) TableName() string { return "acquisition_custom_formats" }

type FormatScoreRow struct {
	ProfileID    domain.ProfileID      `gorm:"primaryKey"`
	FormatID     domain.CustomFormatID `gorm:"primaryKey"`
	Score        int
	UserOverride bool
}

func (FormatScoreRow) TableName() string { return "acquisition_profile_format_scores" }

type TrashProfileRow struct {
	TrashID  string `gorm:"primaryKey"`
	App      domain.TrashApp
	Name     string
	Profile  domain.TrashQualityProfile `gorm:"serializer:json"`
	SyncedAt time.Time
}

func (TrashProfileRow) TableName() string { return "acquisition_trash_profiles" }

type IssueRegrabRow struct {
	IssueID   domain.IssueID `gorm:"primaryKey"`
	HandledAt time.Time
}

func (IssueRegrabRow) TableName() string { return "acquisition_issue_regrabs" }

type IndexerRow struct {
	ProwlarrID          int `gorm:"primaryKey;autoIncrement:false"`
	Name                string
	Privacy             domain.IndexerPrivacy
	Caps                string
	Status              domain.IndexerStatus
	LastError           string
	FailingSince        *time.Time
	AverageResponseMs   int64
	LastOKAt            *time.Time `gorm:"column:last_ok_at"`
	SyncedAt            time.Time
	Priority            int
	MinSeeders          int
	SeedingModeOverride domain.SeedingOverride
	SeedRatio           *float64
	SeedDays            *int
}

func (IndexerRow) TableName() string { return "acquisition_indexers" }

func (row IndexerRow) Indexer() (domain.Indexer, error) {
	var caps domain.TorznabCaps
	if err := json.Unmarshal([]byte(row.Caps), &caps); err != nil {
		return domain.Indexer{}, fmt.Errorf("decoding caps of indexer %d: %w", row.ProwlarrID, err)
	}
	return domain.Indexer{
		ProwlarrID:      row.ProwlarrID,
		Name:            row.Name,
		Privacy:         row.Privacy,
		Caps:            caps,
		Status:          row.Status,
		LastError:       row.LastError,
		FailingSince:    row.FailingSince,
		AverageResponse: time.Duration(row.AverageResponseMs) * time.Millisecond,
		LastOKAt:        row.LastOKAt,
		SyncedAt:        row.SyncedAt,
		Settings: domain.IndexerSettings{
			Priority:        row.Priority,
			MinSeeders:      row.MinSeeders,
			SeedingOverride: row.SeedingModeOverride,
			SeedRatio:       row.SeedRatio,
			SeedDays:        row.SeedDays,
		},
	}, nil
}

type SearchRow struct {
	ID          domain.SearchID `gorm:"primaryKey"`
	TitleID     domain.TitleID
	EpisodeIDs  string
	Trigger     domain.SearchTrigger
	StartedAt   time.Time
	CompletedAt *time.Time
	Accepted    int
	Total       int
}

func (SearchRow) TableName() string { return "acquisition_searches" }

type BlocklistRow struct {
	ID          string `gorm:"primaryKey"`
	TitleID     domain.TitleID
	InfoHash    string
	ReleaseName string
	Indexer     string
	Reason      domain.BlocklistReason
	At          time.Time
	ExpiresAt   *time.Time
}

func (BlocklistRow) TableName() string { return "acquisition_blocklist" }

func (row BlocklistRow) Entry() domain.BlocklistEntry {
	return domain.BlocklistEntry{
		ID: row.ID, Title: row.TitleID, InfoHash: row.InfoHash, ReleaseName: row.ReleaseName,
		Indexer: row.Indexer, Reason: row.Reason, At: row.At, ExpiresAt: row.ExpiresAt,
	}
}
