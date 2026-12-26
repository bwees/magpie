package events

import (
	"maps"
	"slices"

	"magpie/internal/domain"
)

// HistoryCategory is what a user can filter the history by.
type HistoryCategory string

const (
	CategoryNeedsYou       HistoryCategory = "NEEDS_YOU"
	CategoryGrabsImports   HistoryCategory = "GRABS_IMPORTS"
	CategorySubtitles      HistoryCategory = "SUBTITLES"
	CategoryTranscodes     HistoryCategory = "TRANSCODES"
	CategoryRequestsIssues HistoryCategory = "REQUESTS_ISSUES"
	CategorySystem         HistoryCategory = "SYSTEM"
)

// CategoryTypes are the event types of each category. NEEDS_YOU selects by severity instead.
var CategoryTypes = map[HistoryCategory][]string{
	CategoryGrabsImports: {
		TypeSearchStarted, TypeSearchResultsReceived, TypeSearchCompleted,
		TypeReleaseGrabbed, TypeReleaseRejected, TypeDownloadProgressed,
		TypeDownloadCompleted, TypeDownloadFailed, TypeCutoffMet,
		TypeFileImported, TypeImportFailed, TypeImportRemoved, TypeItemAvailable,
		TypeFolderFound, TypeFileRenamed, TypeFileDeleted,
	},
	CategorySubtitles: {
		TypeSubtitleAdded, TypeSubtitleMissing, TypeCoverageSettled,
		TypeWhisperCompleted,
	},
	CategoryTranscodes: {
		TypeJobQueued, TypeJobStarted, TypeJobProgressed,
		TypeTranscodeVerified, TypeTranscodeSkipped, TypeJobFailed,
		TypeJobCancelled, TypeFileTranscoded, TypeTranscodeSwapRejected,
	},
	CategoryRequestsIssues: {
		TypeRequestCreated, TypeRequestApproved, TypeRequestDeclined,
		TypeRequestCancelled, TypeRequestAvailable, TypeLastOwnerRemoved, TypeIssueReported,
		TypeIssueCommented, TypeIssueActionRequested, TypeIssueResolved,
	},
	CategorySystem: {
		TypeServiceHealthChanged, TypeMigrationProgressed, TypeAgentOnline,
		TypeAgentOffline, TypeUserCreated, TypeTitleAdded, TypeTitleAddFailed,
		TypeMonitoringChanged, TypeProfileChanged, TypeScanFolderMatched,
		TypeLanguagesChanged, TypeEpisodesAnnounced, TypeWantedReleased,
		TypeEpisodesUnreleased, TypeEpisodeGroupChanged, TypeTitleRemoved,
		TypeProfileDeleted,
	},
}

// Values lists every category, NEEDS_YOU first.
func (HistoryCategory) Values() []HistoryCategory {
	return append([]HistoryCategory{CategoryNeedsYou}, slices.Sorted(maps.Keys(CategoryTypes))...)
}

// HistoryFilter narrows the history. Empty fields select everything.
type HistoryFilter struct {
	MinSeverity domain.Severity
	Category    HistoryCategory
	// Search matches part of a title's, agent's or service's name, ignoring case.
	Search string
}
