package activity

import (
	"slices"

	acquisitionapi "magpie/internal/acquisition/api"
	"magpie/internal/activity/api"
	catalogapi "magpie/internal/catalog/api"
	libraryapi "magpie/internal/library/api"
	requestsapi "magpie/internal/requests/api"
	subtitlesapi "magpie/internal/subtitles/api"
)

// milestoneTypes are the events that move a title forward in a way a requester cares about. A final
// failure (severity ERROR) is a milestone too. Requesters see only milestones on a timeline.
var milestoneTypes = []string{
	catalogapi.TypeTitleAdded,
	requestsapi.TypeRequestCreated, requestsapi.TypeRequestApproved, requestsapi.TypeRequestDeclined,
	requestsapi.TypeRequestAvailable,
	acquisitionapi.TypeReleaseGrabbed,
	libraryapi.TypeFileImported, libraryapi.TypeItemAvailable, libraryapi.TypeFileTranscoded,
	subtitlesapi.TypeCoverageSettled,
}

func isMilestone(e api.TimelineEntry) bool {
	return e.Severity == api.SeverityError || slices.Contains(milestoneTypes, e.Type)
}
