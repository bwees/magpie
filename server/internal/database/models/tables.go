// Package models has the tables of the database and the types of their columns.
package models

import "github.com/skudra-go/ant"

// Tables are all the tables of the database.
type Tables struct {
	ant.Context

	APIKeys                  ant.Table[APIKeyRow]
	AcquisitionImportSources ant.Table[AcquisitionImportSourceRow]
	AgentDevices             ant.Table[DeviceRow]
	Agents                   ant.Table[AgentRow]
	ArrImportSessions        ant.Table[ArrImportSessionRow]
	AttentionItems           ant.Table[AttentionRow]
	AttentionMutes           ant.Table[AttentionMuteRow]
	BlocklistEntries         ant.Table[BlocklistRow]
	CustomFormats            ant.Table[CustomFormatRow]
	DeviceCapabilities       ant.Table[CapabilityRow]
	DownloadMarks            ant.Table[DownloadMarkRow]
	Downloads                ant.Table[DownloadRow]
	EligibleFiles            ant.Table[EligibleFileRow]
	Episodes                 ant.Table[EpisodeRow]
	EventRefs                ant.Table[RefRow]
	FileScores               ant.Table[FileScoreRow]
	FormatScores             ant.Table[FormatScoreRow]
	HistoryEntries           ant.Table[HistoryRow]
	Images                   ant.Table[ImageRow]
	ImportSources            ant.Table[ImportSourceRow]
	Imports                  ant.Table[ImportRow]
	Indexers                 ant.Table[IndexerRow]
	IssueComments            ant.Table[CommentRow]
	IssueRegrabs             ant.Table[IssueRegrabRow]
	Issues                   ant.Table[IssueRow]
	JobAttempts              ant.Table[AttemptRow]
	Jobs                     ant.Table[JobRow]
	Languages                ant.Table[LanguageRow]
	LibraryImportSources     ant.Table[LibraryImportSourceRow]
	MediaFileEpisodes        ant.Table[MediaFileEpisodeRow]
	MediaFiles               ant.Table[MediaFileRow]
	NotificationURLs         ant.Table[NotificationURLRow]
	Notifications            ant.Table[NotificationRow]
	PassedCapabilities       ant.Table[PassedCapabilityRow]
	PendingReleases          ant.Table[PendingRow]
	PipelineRows             ant.Table[PipelineRow]
	ProfileItems             ant.Table[ProfileItemRow]
	Profiles                 ant.Table[ProfileRow]
	Qualities                ant.Table[QualityRow]
	QualityGroups            ant.Table[QualityGroupRow]
	RemovedTitles            ant.Table[RemovedTitleRow]
	RequestItems             ant.Table[ItemRow]
	Requests                 ant.Table[RequestRow]
	RootFolders              ant.Table[RootFolderRow]
	ScanFolders              ant.Table[ScanFolderRow]
	ScanReviews              ant.Table[ScanReviewRow]
	SearchJobs               ant.Table[SearchJobRow]
	Searches                 ant.Table[SearchRow]
	Seasons                  ant.Table[SeasonRow]
	Sessions                 ant.Table[Session]
	Settings                 ant.Table[SettingRow]
	StorageKeeps             ant.Table[KeepRow]
	SubtitleBlocks           ant.Table[BlockRow]
	SubtitleFiles            ant.Table[FileRow]
	SubtitleSessions         ant.Table[SubtitleSessionRow]
	Subtitles                ant.Table[SubtitleRow]
	TimelineEntries          ant.Table[TimelineRow]
	TitleOwners              ant.Table[OwnerRow]
	Titles                   ant.Table[TitleRow]
	TranscodeExclusions      ant.Table[ExclusionRow]
	TranscodeSkips           ant.Table[SkipRow]
	TrashProfiles            ant.Table[TrashProfileRow]
	Users                    ant.Table[UserRow]
	WantedTracks             ant.Table[WantedRow]
	WatchHistory             ant.Table[WatchRow]
}

// These name the columns in a query, as in ant.Eq(&models.Titles.ID, id).
var (
	AcquisitionImportSources = ant.Fields[AcquisitionImportSourceRow]()
	AgentDevices             = ant.Fields[DeviceRow]()
	Agents                   = ant.Fields[AgentRow]()
	ArrImportSessions        = ant.Fields[ArrImportSessionRow]()
	AttentionItems           = ant.Fields[AttentionRow]()
	AttentionMutes           = ant.Fields[AttentionMuteRow]()
	BlocklistEntries         = ant.Fields[BlocklistRow]()
	CustomFormats            = ant.Fields[CustomFormatRow]()
	DeviceCapabilities       = ant.Fields[CapabilityRow]()
	DownloadMarks            = ant.Fields[DownloadMarkRow]()
	Downloads                = ant.Fields[DownloadRow]()
	EligibleFiles            = ant.Fields[EligibleFileRow]()
	Episodes                 = ant.Fields[EpisodeRow]()
	EventRefs                = ant.Fields[RefRow]()
	FileScores               = ant.Fields[FileScoreRow]()
	FormatScores             = ant.Fields[FormatScoreRow]()
	HistoryEntries           = ant.Fields[HistoryRow]()
	Images                   = ant.Fields[ImageRow]()
	ImportSources            = ant.Fields[ImportSourceRow]()
	Imports                  = ant.Fields[ImportRow]()
	Indexers                 = ant.Fields[IndexerRow]()
	IssueComments            = ant.Fields[CommentRow]()
	IssueRegrabs             = ant.Fields[IssueRegrabRow]()
	Issues                   = ant.Fields[IssueRow]()
	JobAttempts              = ant.Fields[AttemptRow]()
	Jobs                     = ant.Fields[JobRow]()
	Languages                = ant.Fields[LanguageRow]()
	LibraryImportSources     = ant.Fields[LibraryImportSourceRow]()
	MediaFileEpisodes        = ant.Fields[MediaFileEpisodeRow]()
	MediaFiles               = ant.Fields[MediaFileRow]()
	NotificationURLs         = ant.Fields[NotificationURLRow]()
	Notifications            = ant.Fields[NotificationRow]()
	PassedCapabilities       = ant.Fields[PassedCapabilityRow]()
	PendingReleases          = ant.Fields[PendingRow]()
	PipelineRows             = ant.Fields[PipelineRow]()
	ProfileItems             = ant.Fields[ProfileItemRow]()
	Profiles                 = ant.Fields[ProfileRow]()
	Qualities                = ant.Fields[QualityRow]()
	QualityGroups            = ant.Fields[QualityGroupRow]()
	RemovedTitles            = ant.Fields[RemovedTitleRow]()
	RequestItems             = ant.Fields[ItemRow]()
	Requests                 = ant.Fields[RequestRow]()
	RootFolders              = ant.Fields[RootFolderRow]()
	ScanFolders              = ant.Fields[ScanFolderRow]()
	ScanReviews              = ant.Fields[ScanReviewRow]()
	SearchJobs               = ant.Fields[SearchJobRow]()
	Searches                 = ant.Fields[SearchRow]()
	Seasons                  = ant.Fields[SeasonRow]()
	APIKeys                  = ant.Fields[APIKeyRow]()
	Sessions                 = ant.Fields[Session]()
	Settings                 = ant.Fields[SettingRow]()
	StorageKeeps             = ant.Fields[KeepRow]()
	SubtitleBlocks           = ant.Fields[BlockRow]()
	SubtitleFiles            = ant.Fields[FileRow]()
	SubtitleSessions         = ant.Fields[SubtitleSessionRow]()
	Subtitles                = ant.Fields[SubtitleRow]()
	TimelineEntries          = ant.Fields[TimelineRow]()
	TitleOwners              = ant.Fields[OwnerRow]()
	Titles                   = ant.Fields[TitleRow]()
	TranscodeExclusions      = ant.Fields[ExclusionRow]()
	TranscodeSkips           = ant.Fields[SkipRow]()
	TrashProfiles            = ant.Fields[TrashProfileRow]()
	Users                    = ant.Fields[UserRow]()
	WantedTracks             = ant.Fields[WantedRow]()
	WatchHistory             = ant.Fields[WatchRow]()
)
