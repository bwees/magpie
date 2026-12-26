package domain

import (
	"time"
)

type SearchTrigger string

const (
	TriggerRSS         SearchTrigger = "RSS"
	TriggerAuto        SearchTrigger = "AUTO"
	TriggerUserAuto    SearchTrigger = "USER_AUTO"
	TriggerInteractive SearchTrigger = "INTERACTIVE"
	TriggerRegrab      SearchTrigger = "REGRAB"
)

func (SearchTrigger) Values() []SearchTrigger {
	return []SearchTrigger{TriggerRSS, TriggerAuto, TriggerUserAuto, TriggerInteractive, TriggerRegrab}
}

type DownloadState string

const (
	DownloadStateAwaitingMetadata DownloadState = "AWAITING_METADATA"
	DownloadStateDownloading      DownloadState = "DOWNLOADING"
	DownloadStateStalled          DownloadState = "STALLED"
	DownloadStateCompleted        DownloadState = "COMPLETED"
	DownloadStateSeeding          DownloadState = "SEEDING"
	DownloadStateImported         DownloadState = "IMPORTED"
	// DownloadStateImportPendingUser: Library needs the user to map the files; the torrent keeps its data until then.
	DownloadStateImportPendingUser DownloadState = "IMPORT_PENDING_USER"
	DownloadStateImportFailed      DownloadState = "IMPORT_FAILED"
	DownloadStateFailed            DownloadState = "FAILED"
	DownloadStateRemoved           DownloadState = "REMOVED"
)

func (DownloadState) Values() []DownloadState {
	return []DownloadState{
		DownloadStateAwaitingMetadata, DownloadStateDownloading, DownloadStateStalled, DownloadStateCompleted, DownloadStateSeeding, DownloadStateImported,
		DownloadStateImportPendingUser, DownloadStateImportFailed, DownloadStateFailed, DownloadStateRemoved,
	}
}

type SeedingMode string

const (
	SeedUntilGoals SeedingMode = "SEED_UNTIL_GOALS" // Library hardlinks (copy fallback)
	DontSeed       SeedingMode = "DONT_SEED"        // Library moves
)

func (SeedingMode) Values() []SeedingMode { return []SeedingMode{SeedUntilGoals, DontSeed} }

// ReleaseFeature is a picture or sound feature that a release name tags.
type ReleaseFeature string

const (
	FeatureDolbyVision   ReleaseFeature = "DOLBY_VISION"
	FeatureHDR           ReleaseFeature = "HDR"
	FeatureAtmos         ReleaseFeature = "ATMOS"
	FeatureLosslessAudio ReleaseFeature = "LOSSLESS_AUDIO"
)

func (ReleaseFeature) Values() []ReleaseFeature {
	return []ReleaseFeature{FeatureDolbyVision, FeatureHDR, FeatureAtmos, FeatureLosslessAudio}
}

// RejectionReason names the decision-engine spec that rejected a release, or why a grabbed release was dropped.
type RejectionReason string

const (
	RejectUnknownTitle         RejectionReason = "UNKNOWN_TITLE"
	RejectUnknownEpisode       RejectionReason = "UNKNOWN_EPISODE"
	RejectUnableToParse        RejectionReason = "UNABLE_TO_PARSE"
	RejectQualityNotAllowed    RejectionReason = "QUALITY_NOT_ALLOWED"
	RejectFormatScoreTooLow    RejectionReason = "FORMAT_SCORE_TOO_LOW"
	RejectLanguageNotWanted    RejectionReason = "LANGUAGE_NOT_WANTED"
	RejectUnknownRuntime       RejectionReason = "UNKNOWN_RUNTIME"
	RejectSizeTooSmall         RejectionReason = "SIZE_TOO_SMALL"
	RejectSizeTooLarge         RejectionReason = "SIZE_TOO_LARGE"
	RejectSample               RejectionReason = "SAMPLE"
	RejectRawDisk              RejectionReason = "RAW_DISK"
	RejectSplitEpisode         RejectionReason = "SPLIT_EPISODE"
	RejectBlocklisted          RejectionReason = "BLOCKLISTED"
	RejectAlreadyImported      RejectionReason = "ALREADY_IMPORTED"
	RejectNotEnoughSeeders     RejectionReason = "NOT_ENOUGH_SEEDERS"
	RejectIndexerBackoff       RejectionReason = "INDEXER_BACKOFF"
	RejectUpgradeNotAllowed    RejectionReason = "UPGRADE_NOT_ALLOWED"
	RejectNotAnUpgrade         RejectionReason = "NOT_AN_UPGRADE"
	RejectRepackDifferentGroup RejectionReason = "REPACK_DIFFERENT_GROUP"
	RejectProperNotWanted      RejectionReason = "PROPER_NOT_WANTED"
	RejectSameEpisodesGrabbed  RejectionReason = "SAME_EPISODES_GRABBED"
	RejectAlreadyQueued        RejectionReason = "ALREADY_QUEUED"
	RejectInHistory            RejectionReason = "IN_HISTORY"
	RejectSeasonNotFullyAired  RejectionReason = "SEASON_NOT_FULLY_AIRED"
	RejectSeasonNotWanted      RejectionReason = "SEASON_NOT_WANTED"
	RejectSeasonPackOnly       RejectionReason = "SEASON_PACK_ONLY"
	RejectNotMonitored         RejectionReason = "NOT_MONITORED"
	RejectSearchMismatch       RejectionReason = "SEARCH_MISMATCH"
	RejectNotReleased          RejectionReason = "NOT_RELEASED"
	RejectDelayed              RejectionReason = "DELAYED"
	RejectPending              RejectionReason = "PENDING"
	RejectNotEnoughSpace       RejectionReason = "NOT_ENOUGH_SPACE"
	RejectBlockedFile          RejectionReason = "BLOCKED_FILE"
	RejectMetadataTimeout      RejectionReason = "METADATA_TIMEOUT"
	RejectStalled              RejectionReason = "STALLED"
	RejectImportFailed         RejectionReason = "IMPORT_FAILED"
	RejectDownloadFailed       RejectionReason = "DOWNLOAD_FAILED"
)

func (RejectionReason) Values() []RejectionReason {
	return []RejectionReason{
		RejectUnknownTitle, RejectUnknownEpisode, RejectUnableToParse, RejectQualityNotAllowed,
		RejectFormatScoreTooLow, RejectLanguageNotWanted, RejectUnknownRuntime, RejectSizeTooSmall,
		RejectSizeTooLarge, RejectSample, RejectRawDisk, RejectSplitEpisode, RejectBlocklisted,
		RejectAlreadyImported, RejectNotEnoughSeeders, RejectIndexerBackoff, RejectUpgradeNotAllowed,
		RejectNotAnUpgrade, RejectRepackDifferentGroup, RejectProperNotWanted, RejectSameEpisodesGrabbed,
		RejectAlreadyQueued, RejectInHistory, RejectSeasonNotFullyAired, RejectSeasonNotWanted, RejectSeasonPackOnly,
		RejectNotMonitored, RejectSearchMismatch, RejectNotReleased, RejectDelayed, RejectPending,
		RejectNotEnoughSpace, RejectBlockedFile, RejectMetadataTimeout, RejectStalled, RejectImportFailed,
		RejectDownloadFailed,
	}
}

type ReleaseDecision struct {
	Release     ReleaseID        `json:"release"` // stable per (search, indexer, guid)
	Name        string           `json:"name"`
	Indexer     string           `json:"indexer"`
	InfoHash    string           `json:"infoHash"` // may be empty until grab
	Quality     Quality          `json:"quality"`
	Formats     []string         `json:"formats"` // matched custom format names
	Features    []ReleaseFeature `json:"features"`
	CFScore     int              `json:"cfScore"`
	SizeBytes   int64            `json:"sizeBytes"`
	Seeders     int              `json:"seeders"`
	PublishedAt time.Time        `json:"publishedAt"`
	Freeleech   bool             `json:"freeleech"`
	Rejections  []Rejection      `json:"rejections"` // empty = accepted
	Rank        int              `json:"rank"`       // position among accepted releases at time of emit
}

type Rejection struct {
	Reason    RejectionReason `json:"reason"`
	Message   string          `json:"message"`
	Temporary bool            `json:"temporary"`
}

type CutoffStatus struct {
	File            MediaFileID
	Quality         Quality
	CFScore         int
	CutoffMet       bool // quality ≥ cutoff AND CF score ≥ cutoff_format_score
	UpgradesAllowed bool // false once transcoded, or profile.upgrade_allowed == false
}

type PropersMode string

const (
	PropersPreferAndUpgrade PropersMode = "PREFER_AND_UPGRADE"
	PropersDoNotUpgrade     PropersMode = "DO_NOT_UPGRADE"
	PropersDoNotPrefer      PropersMode = "DO_NOT_PREFER"
)

func (PropersMode) Values() []PropersMode {
	return []PropersMode{PropersPreferAndUpgrade, PropersDoNotUpgrade, PropersDoNotPrefer}
}

// QualityPreset names a first-run resolution preset: one group holding every source at that resolution.
type QualityPreset string

const (
	Preset720p  QualityPreset = "720P"
	Preset1080p QualityPreset = "1080P"
	Preset2160p QualityPreset = "2160P"
)

func (QualityPreset) Values() []QualityPreset {
	return []QualityPreset{Preset720p, Preset1080p, Preset2160p}
}

type Profile struct {
	ID             ProfileID
	Name           string
	UpgradeAllowed bool
	// Preset is set for a profile built from a resolution preset; TRaSH sync keeps its formats attached.
	Preset QualityPreset
	// Items are in preference order, most preferred first. Members of a group rank equally.
	Items []ProfileItem
	// Cutoff is the index into Items of the cutoff quality or group.
	Cutoff                int
	MinFormatScore        int
	CutoffFormatScore     int // "upgrade until"
	MinUpgradeFormatScore int // minimum CF score increment for an upgrade
	PropersMode           PropersMode
	FormatScores          []FormatScore
	TrashProfileID        string // "" when not linked to a TRaSH guide profile
	// TrashScoreSet picks which of a format's TRaSH scores apply; "" means TRaSH's "default" set.
	TrashScoreSet string
}

// ProfileItem is one quality or one group of equally ranked qualities.
type ProfileItem struct {
	Group     *QualityGroup // nil for a single quality
	Qualities []Quality     // one entry for a single quality, the members for a group
	Allowed   bool
	Sizes     SizeLimits
}

type QualityGroup struct {
	ID   int // ≥ 1000, so it never clashes with a quality ID
	Name string
}

// SizeLimits are MB per minute of runtime.
type SizeLimits struct {
	MinMBPerMin, PreferredMBPerMin, MaxMBPerMin float64
}

type FormatScore struct {
	Format       CustomFormatID
	Name         string
	Score        int
	UserOverride bool // TRaSH sync never overwrites it
}

type ProfileSummary struct {
	ID             ProfileID
	Name           string
	UpgradeAllowed bool
	Preset         QualityPreset
	TrashProfileID string
}

type Download struct {
	ID          DownloadID
	Title       TitleID
	Episodes    []EpisodeID
	Search      *SearchID
	ReleaseName string
	Indexer     string
	InfoHash    string
	Quality     Quality
	CFScore     int
	State       DownloadState
	Progress    float64 // 0..1, last polled value
	SeedingMode SeedingMode
	GrabbedAt   time.Time
	CompletedAt *time.Time
	RemovedAt   *time.Time // set once the torrent left qBittorrent
}

type BlocklistReason string

const (
	BlocklistBlockedFile     BlocklistReason = "BLOCKED_FILE"
	BlocklistMetadataTimeout BlocklistReason = "METADATA_TIMEOUT"
	BlocklistStalled         BlocklistReason = "STALLED"
	BlocklistImportFailed    BlocklistReason = "IMPORT_FAILED"
	BlocklistDownloadFailed  BlocklistReason = "DOWNLOAD_FAILED"
	BlocklistUser            BlocklistReason = "USER"
	BlocklistIssue           BlocklistReason = "ISSUE"
	BlocklistMigrated        BlocklistReason = "MIGRATED"
)

func (BlocklistReason) Values() []BlocklistReason {
	return []BlocklistReason{
		BlocklistBlockedFile, BlocklistMetadataTimeout, BlocklistStalled, BlocklistImportFailed,
		BlocklistDownloadFailed, BlocklistUser, BlocklistIssue, BlocklistMigrated,
	}
}

type BlocklistEntry struct {
	ID          string
	Title       TitleID
	InfoHash    string // "" when blocked by release name + indexer
	ReleaseName string
	Indexer     string
	Reason      BlocklistReason
	At          time.Time
	ExpiresAt   *time.Time // nil = permanent
}

type ProwlarrIndexer struct {
	ID       int
	Name     string
	Privacy  IndexerPrivacy
	Priority int // Prowlarr's priority; Acquisition layers its own on top
	// Caps is nil when Prowlarr couldn't answer t=caps for this indexer; Health.Error says why.
	Caps   *TorznabCaps
	Health ProwlarrHealth
}

type IndexerPrivacy string

const (
	PrivacyPublic      IndexerPrivacy = "PUBLIC"
	PrivacySemiPrivate IndexerPrivacy = "SEMI_PRIVATE"
	PrivacyPrivate     IndexerPrivacy = "PRIVATE"
)

func (IndexerPrivacy) Values() []IndexerPrivacy {
	return []IndexerPrivacy{PrivacyPublic, PrivacySemiPrivate, PrivacyPrivate}
}

// ProwlarrHealth is Prowlarr's view of one indexer.
type ProwlarrHealth struct {
	// Error is set while the indexer is failing: Prowlarr backed it off after repeated failures,
	// or its caps call returned an error.
	Error           string
	FailingSince    *time.Time
	AverageResponse time.Duration // 0 until Prowlarr has stats for it
}

// TorznabParam is a search parameter an indexer may support.
type TorznabParam string

const (
	ParamQuery   TorznabParam = "QUERY"
	ParamIMDb    TorznabParam = "IMDB_ID"
	ParamTMDB    TorznabParam = "TMDB_ID"
	ParamTVDB    TorznabParam = "TVDB_ID"
	ParamSeason  TorznabParam = "SEASON"
	ParamEpisode TorznabParam = "EPISODE"
	ParamYear    TorznabParam = "YEAR"
)

func (TorznabParam) Values() []TorznabParam {
	return []TorznabParam{ParamQuery, ParamIMDb, ParamTMDB, ParamTVDB, ParamSeason, ParamEpisode, ParamYear}
}

type TorznabCaps struct {
	MovieSearch bool
	MovieParams []TorznabParam
	TVSearch    bool
	TVParams    []TorznabParam
	Categories  []int
}

type TorznabItem struct {
	GUID                 string
	Title                string
	DownloadURL          string // "" when only a magnet is offered
	MagnetURI            string
	InfoHash             string // "" when the indexer doesn't publish it
	SizeBytes            int64
	Seeders              int
	Peers                int
	PublishedAt          time.Time
	Categories           []int
	DownloadVolumeFactor float64 // 0 = freeleech
	UploadVolumeFactor   float64
}

// TorrentStatus is qBittorrent's torrent state.
type TorrentStatus string

const (
	TorrentError         TorrentStatus = "ERROR"
	TorrentMissingFiles  TorrentStatus = "MISSING_FILES"
	TorrentUploading     TorrentStatus = "UPLOADING"
	TorrentStalledUp     TorrentStatus = "STALLED_UP"
	TorrentStoppedUp     TorrentStatus = "STOPPED_UP"
	TorrentQueuedUp      TorrentStatus = "QUEUED_UP"
	TorrentForcedUp      TorrentStatus = "FORCED_UP"
	TorrentCheckingUp    TorrentStatus = "CHECKING_UP"
	TorrentAllocating    TorrentStatus = "ALLOCATING"
	TorrentDownloading   TorrentStatus = "DOWNLOADING"
	TorrentMetaDL        TorrentStatus = "META_DL"
	TorrentStoppedDL     TorrentStatus = "STOPPED_DL"
	TorrentQueuedDL      TorrentStatus = "QUEUED_DL"
	TorrentStalledDL     TorrentStatus = "STALLED_DL"
	TorrentForcedDL      TorrentStatus = "FORCED_DL"
	TorrentCheckingDL    TorrentStatus = "CHECKING_DL"
	TorrentCheckingData  TorrentStatus = "CHECKING_RESUME_DATA"
	TorrentMoving        TorrentStatus = "MOVING"
	TorrentUnknownStatus TorrentStatus = "UNKNOWN"
)

type TrashApp string

const (
	TrashRadarr TrashApp = "RADARR"
	TrashSonarr TrashApp = "SONARR"
)

func (TrashApp) Values() []TrashApp { return []TrashApp{TrashRadarr, TrashSonarr} }

type TrashProfileItem struct {
	Name      string   // quality or group name
	Qualities []string // group members; empty for a single quality
	Allowed   bool
}

type TrashQualityProfile struct {
	TrashID               string
	Name                  string
	ScoreSet              string // which trash_scores context the format scores come from; "default" when unset
	UpgradeAllowed        bool
	Cutoff                string // item name
	MinFormatScore        int
	CutoffFormatScore     int
	MinUpgradeFormatScore int
	Items                 []TrashProfileItem // most preferred first
	// Formats are the trash_ids of the formats it scores; each score is that format's Scores[ScoreSet].
	Formats []string
}

// Covers reports whether the indexer's caps can search this kind of title.
func (c TorznabCaps) Covers(kind MediaKind) bool {
	if kind == MediaKindSeries {
		return c.TVSearch
	}
	return c.MovieSearch
}

func (c TorznabCaps) Params(kind MediaKind) []TorznabParam {
	if kind == MediaKindSeries {
		return c.TVParams
	}
	return c.MovieParams
}
