package models

import (
	"encoding/json"
	"fmt"
	"time"

	"magpie/internal/domain"

	"github.com/skudra-go/ant"
)

type FileScoreRow struct {
	MediaFileID domain.MediaFileID
	TitleID     domain.TitleID
	EpisodeIDs  string
	Quality     string
	ReleaseName string
	Path        string
	SizeBytes   int64
	CFScore     int
	ProfileID   domain.ProfileID
	CutoffMet   bool
	Transcoded  bool
	Origin      domain.Origin
	EvaluatedAt time.Time
}

func (FileScoreRow) Configure(b *ant.ModelBuilder[FileScoreRow]) {
	b.Table("acquisition_file_scores")
	b.Key(&FileScores.MediaFileID)
	b.Index(&FileScores.ProfileID).Name("acquisition_file_scores_profile")
	b.Index(&FileScores.TitleID).Name("acquisition_file_scores_title")
}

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
	ID          domain.DownloadID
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
	CFScore     int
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

func (DownloadRow) Configure(b *ant.ModelBuilder[DownloadRow]) {
	b.Table("acquisition_downloads")
	b.Index(&Downloads.RemovedAt).And(&Downloads.GrabbedAt).Name("acquisition_downloads_active")
	b.Index(&Downloads.TitleID).And(&Downloads.GrabbedAt).Name("acquisition_downloads_title")
}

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
	DownloadID domain.DownloadID
	Progress   float64
	At         time.Time
}

func (DownloadMarkRow) Configure(b *ant.ModelBuilder[DownloadMarkRow]) {
	b.Table("acquisition_download_marks")
	b.Key(&DownloadMarks.DownloadID)
}

type AcquisitionImportSourceRow struct {
	SourceKey domain.SourceKey
	Kind      domain.ImportSourceKind
	TargetID  string
}

func (AcquisitionImportSourceRow) Configure(b *ant.ModelBuilder[AcquisitionImportSourceRow]) {
	b.Table("acquisition_import_sources")
	b.Key(&AcquisitionImportSources.SourceKey)
	b.Check("acquisition_import_sources_kind_check", "kind IN ('CUSTOM_FORMAT', 'QUALITY_PROFILE', 'BLOCKLIST')")
}

type PendingRow struct {
	ID         string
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

func (PendingRow) Configure(b *ant.ModelBuilder[PendingRow]) {
	b.Table("acquisition_pending_releases")
	b.Index(&PendingReleases.TitleID).And(&PendingReleases.ReleaseKey).Unique().Name("acquisition_pending_releases_key")
}

type SearchJobRow struct {
	Key      string
	QueuedAt time.Time
}

func (SearchJobRow) Configure(b *ant.ModelBuilder[SearchJobRow]) {
	b.Table("acquisition_search_jobs")
	b.Key(&SearchJobs.Key)
}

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
	ID                    domain.ProfileID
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

func (ProfileRow) Configure(b *ant.ModelBuilder[ProfileRow]) {
	b.Table("acquisition_quality_profiles")
	b.NoTimestamps()
	b.Column(&Profiles.Name).Collation("NOCASE")
	b.Column(&Profiles.Name).Unique()
}

type QualityGroupRow struct {
	ProfileID  domain.ProfileID
	ID         int
	Name       string
	QualityIDs ant.JSON[[]int]
}

func (QualityGroupRow) Configure(b *ant.ModelBuilder[QualityGroupRow]) {
	b.Table("acquisition_quality_groups")
	b.CompositeKey(ant.F(&QualityGroups.ProfileID), ant.F(&QualityGroups.ID))
	b.ForeignKey(ant.F(&QualityGroups.ProfileID)).References(ant.F(&Profiles.ID)).OnDelete(ant.Cascade).NoIndex()
	b.Check("acquisition_quality_groups_id_check", "id >= 1000")
}

type ProfileItemRow struct {
	ProfileID         domain.ProfileID
	Position          int
	QualityID         *int
	GroupID           *int
	Allowed           bool
	MinMBPerMin       float64
	PreferredMBPerMin float64
	MaxMBPerMin       float64
}

func (ProfileItemRow) Configure(b *ant.ModelBuilder[ProfileItemRow]) {
	b.Table("acquisition_quality_profile_items")
	b.CompositeKey(ant.F(&ProfileItems.ProfileID), ant.F(&ProfileItems.Position))
	b.ForeignKey(ant.F(&ProfileItems.ProfileID), ant.F(&ProfileItems.GroupID)).References(ant.F(&QualityGroups.ProfileID), ant.F(&QualityGroups.ID)).OnDelete(ant.Cascade).NoIndex()
	b.ForeignKey(ant.F(&ProfileItems.QualityID)).References(ant.F(&Qualities.ID)).NoIndex()
	b.ForeignKey(ant.F(&ProfileItems.ProfileID)).References(ant.F(&Profiles.ID)).OnDelete(ant.Cascade).NoIndex()
	b.Check("acquisition_quality_profile_items_values_check", "(quality_id IS NULL) <> (group_id IS NULL)")
	b.Check("acquisition_quality_profile_items_values_check2", "min_mb_per_min >= 0 AND min_mb_per_min <= preferred_mb_per_min AND preferred_mb_per_min <= max_mb_per_min")
}

type CustomFormatRow struct {
	ID                  domain.CustomFormatID
	Name                string
	TrashID             *string
	TrashScores         ant.JSON[map[string]int]
	IncludeWhenRenaming bool
	Specs               ant.JSON[[]domain.FormatSpec]
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

func (CustomFormatRow) Configure(b *ant.ModelBuilder[CustomFormatRow]) {
	b.Table("acquisition_custom_formats")
	b.NoTimestamps()
	b.Column(&CustomFormats.Name).Collation("NOCASE")
	b.Column(&CustomFormats.Name).Unique()
	b.Column(&CustomFormats.TrashID).Unique()
}

type FormatScoreRow struct {
	ProfileID    domain.ProfileID
	FormatID     domain.CustomFormatID
	Score        int
	UserOverride bool
}

func (FormatScoreRow) Configure(b *ant.ModelBuilder[FormatScoreRow]) {
	b.Table("acquisition_profile_format_scores")
	b.CompositeKey(ant.F(&FormatScores.ProfileID), ant.F(&FormatScores.FormatID))
	b.ForeignKey(ant.F(&FormatScores.FormatID)).References(ant.F(&CustomFormats.ID)).OnDelete(ant.Cascade).NoIndex()
	b.ForeignKey(ant.F(&FormatScores.ProfileID)).References(ant.F(&Profiles.ID)).OnDelete(ant.Cascade).NoIndex()
}

type TrashProfileRow struct {
	TrashID  string
	App      domain.TrashApp
	Name     string
	Profile  ant.JSON[domain.TrashQualityProfile]
	SyncedAt time.Time
}

func (TrashProfileRow) Configure(b *ant.ModelBuilder[TrashProfileRow]) {
	b.Table("acquisition_trash_profiles")
	b.Key(&TrashProfiles.TrashID)
}

type IssueRegrabRow struct {
	IssueID   domain.IssueID
	HandledAt time.Time
}

func (IssueRegrabRow) Configure(b *ant.ModelBuilder[IssueRegrabRow]) {
	b.Table("acquisition_issue_regrabs")
	b.Key(&IssueRegrabs.IssueID)
}

type IndexerRow struct {
	ProwlarrID          int
	Name                string
	Privacy             domain.IndexerPrivacy
	Caps                string
	Status              domain.IndexerStatus
	LastError           string
	FailingSince        *time.Time
	AverageResponseMs   int64
	LastOKAt            *time.Time
	SyncedAt            time.Time
	Priority            int
	MinSeeders          int
	SeedingModeOverride domain.SeedingOverride
	SeedRatio           *float64
	SeedDays            *int
}

func (IndexerRow) Configure(b *ant.ModelBuilder[IndexerRow]) {
	b.Table("acquisition_indexers")
	b.Key(&Indexers.ProwlarrID).NotGenerated()
}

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
	ID          domain.SearchID
	TitleID     domain.TitleID
	EpisodeIDs  string
	Trigger     domain.SearchTrigger
	StartedAt   time.Time
	CompletedAt *time.Time
	Accepted    int
	Total       int
}

func (SearchRow) Configure(b *ant.ModelBuilder[SearchRow]) {
	b.Table("acquisition_searches")
	b.Index(&Searches.TitleID).And(&Searches.StartedAt).Name("acquisition_searches_title")
}

type BlocklistRow struct {
	ID          string
	TitleID     domain.TitleID
	InfoHash    string
	ReleaseName string
	Indexer     string
	Reason      domain.BlocklistReason
	At          time.Time
	ExpiresAt   *time.Time
}

func (BlocklistRow) Configure(b *ant.ModelBuilder[BlocklistRow]) {
	b.Table("acquisition_blocklist")
	b.Index(&BlocklistEntries.TitleID).And(&BlocklistEntries.At).Name("acquisition_blocklist_title")
}

func (row BlocklistRow) Entry() domain.BlocklistEntry {
	return domain.BlocklistEntry{
		ID: row.ID, Title: row.TitleID, InfoHash: row.InfoHash, ReleaseName: row.ReleaseName,
		Indexer: row.Indexer, Reason: row.Reason, At: row.At, ExpiresAt: row.ExpiresAt,
	}
}

// QualityRow is one of the qualities that a profile can allow. The first migration stores all of them.
type QualityRow struct {
	ID         int
	Name       string
	Source     string
	Resolution int
	Modifier   string
}

func (QualityRow) Configure(b *ant.ModelBuilder[QualityRow]) {
	b.Table("acquisition_qualities")
	b.Key(&Qualities.ID).NotGenerated()
	b.Column(&Qualities.Name).Unique()
}
