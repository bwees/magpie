package repositories

import (
	"magpie/internal/events"
)

// MilestoneTypes are the events that move a title forward in a way a requester cares about. A final
// failure (severity ERROR) is a milestone too. Requesters see only milestones on a timeline.
var MilestoneTypes = []string{
	events.TypeTitleAdded,
	events.TypeRequestCreated, events.TypeRequestApproved, events.TypeRequestDeclined,
	events.TypeRequestAvailable,
	events.TypeReleaseGrabbed,
	events.TypeFileImported, events.TypeItemAvailable, events.TypeFileTranscoded,
	events.TypeCoverageSettled,
}
