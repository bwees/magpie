package activity

import (
	"maps"
	"slices"
	"strings"

	acquisitionapi "magpie/internal/acquisition/api"
	"magpie/internal/activity/api"
	catalogapi "magpie/internal/catalog/api"
	identityapi "magpie/internal/identity/api"
	libraryapi "magpie/internal/library/api"
	platformapi "magpie/internal/platform/api"
	requestsapi "magpie/internal/requests/api"
	subtitlesapi "magpie/internal/subtitles/api"
	transcodeapi "magpie/internal/transcode/api"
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

// categoryTypes are the event types of each category. NEEDS_YOU selects by severity instead.
var categoryTypes = map[HistoryCategory][]string{
	CategoryGrabsImports: {
		acquisitionapi.TypeSearchStarted, acquisitionapi.TypeSearchResultsReceived, acquisitionapi.TypeSearchCompleted,
		acquisitionapi.TypeReleaseGrabbed, acquisitionapi.TypeReleaseRejected, acquisitionapi.TypeDownloadProgressed,
		acquisitionapi.TypeDownloadCompleted, acquisitionapi.TypeDownloadFailed, acquisitionapi.TypeCutoffMet,
		libraryapi.TypeFileImported, libraryapi.TypeImportFailed, libraryapi.TypeImportRemoved, libraryapi.TypeItemAvailable,
		libraryapi.TypeFolderFound, libraryapi.TypeFileRenamed, libraryapi.TypeFileDeleted,
	},
	CategorySubtitles: {
		subtitlesapi.TypeSubtitleAdded, subtitlesapi.TypeSubtitleMissing, subtitlesapi.TypeCoverageSettled,
		transcodeapi.TypeWhisperCompleted,
	},
	CategoryTranscodes: {
		transcodeapi.TypeJobQueued, transcodeapi.TypeJobStarted, transcodeapi.TypeJobProgressed,
		transcodeapi.TypeTranscodeVerified, transcodeapi.TypeTranscodeSkipped, transcodeapi.TypeJobFailed,
		transcodeapi.TypeJobCancelled, libraryapi.TypeFileTranscoded, libraryapi.TypeTranscodeSwapRejected,
	},
	CategoryRequestsIssues: {
		requestsapi.TypeRequestCreated, requestsapi.TypeRequestApproved, requestsapi.TypeRequestDeclined,
		requestsapi.TypeRequestCancelled, requestsapi.TypeRequestAvailable, requestsapi.TypeLastOwnerRemoved, requestsapi.TypeIssueReported,
		requestsapi.TypeIssueCommented, requestsapi.TypeIssueActionRequested, requestsapi.TypeIssueResolved,
	},
	CategorySystem: {
		platformapi.TypeServiceHealthChanged, platformapi.TypeMigrationProgressed, transcodeapi.TypeAgentOnline,
		transcodeapi.TypeAgentOffline, identityapi.TypeUserCreated, catalogapi.TypeTitleAdded, catalogapi.TypeTitleAddFailed,
		catalogapi.TypeMonitoringChanged, catalogapi.TypeProfileChanged, catalogapi.TypeScanFolderMatched,
		catalogapi.TypeLanguagesChanged, catalogapi.TypeEpisodesAnnounced, catalogapi.TypeWantedReleased,
		catalogapi.TypeEpisodesUnreleased, catalogapi.TypeEpisodeGroupChanged, catalogapi.TypeTitleRemoved,
		acquisitionapi.TypeProfileDeleted,
	},
}

// Values lists every category, NEEDS_YOU first.
func (HistoryCategory) Values() []HistoryCategory {
	return append([]HistoryCategory{CategoryNeedsYou}, slices.Sorted(maps.Keys(categoryTypes))...)
}

// hiddenHistoryTypes never show in the history: they repeat what another row already says.
var hiddenHistoryTypes = []string{acquisitionapi.TypeDownloadRemoved}

// HistoryFilter narrows the history. Empty fields select everything.
type HistoryFilter struct {
	MinSeverity api.Severity
	Category    HistoryCategory
	// Search matches part of a title's, agent's or service's name, ignoring case.
	Search string
}

// likePattern matches text anywhere in a column, with LIKE's wildcards escaped.
func likePattern(text string) string {
	escaped := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(strings.ToLower(text))
	return "%" + escaped + "%"
}

// severityAtLeast is the severities from minSeverity up, or nil for every severity.
func severityAtLeast(minSeverity api.Severity) []api.Severity {
	severities := minSeverity.Values()
	if least := slices.Index(severities, minSeverity); least > 0 {
		return severities[least:]
	}
	return nil
}

// needsYouSeverity is the least severity a NEEDS_YOU history row has.
const needsYouSeverity = api.SeverityError
