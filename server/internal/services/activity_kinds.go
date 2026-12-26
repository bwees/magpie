package services

import (
	"slices"

	"magpie/internal/domain"
	"magpie/internal/events"
)

// KindSpec describes one notification kind. Opt-in kinds go only to URLs that subscribe to them, never in-app.
type KindSpec struct {
	Kind  string
	Label string
	Scope domain.KindScope
	OptIn bool
}

var KindSpecs = []KindSpec{
	{Kind: events.KindRequestApproved, Label: "Request approved", Scope: domain.ScopeRequester},
	{Kind: events.KindRequestDeclined, Label: "Request declined", Scope: domain.ScopeRequester},
	{Kind: events.KindRequestAvailable, Label: "Request available", Scope: domain.ScopeRequester},
	{Kind: events.KindIssueReply, Label: "Issue reply", Scope: domain.ScopeRequester},
	{Kind: events.KindIssueResolved, Label: "Issue resolved", Scope: domain.ScopeRequester},
	{Kind: events.KindRequestPending, Label: "Request waiting for approval", Scope: domain.ScopeAdmin},
	{Kind: events.KindIssueReported, Label: "Issue reported", Scope: domain.ScopeAdmin},
	{Kind: events.KindImportFailed, Label: "Import failed", Scope: domain.ScopeAdmin},
	{Kind: events.KindDownloadFailed, Label: "Download failed", Scope: domain.ScopeAdmin},
	{Kind: events.KindTranscodeFailed, Label: "Transcode failed", Scope: domain.ScopeAdmin},
	{Kind: events.KindServiceUnreachable, Label: "Service unreachable", Scope: domain.ScopeAdmin},
	{Kind: events.KindAgentOffline, Label: "Agent offline", Scope: domain.ScopeAdmin},
	{Kind: events.KindGrabbed, Label: "Release grabbed", Scope: domain.ScopeAdmin, OptIn: true},
	{Kind: events.KindImported, Label: "File imported", Scope: domain.ScopeAdmin, OptIn: true},
	{Kind: events.KindTranscoded, Label: "File transcoded", Scope: domain.ScopeAdmin, OptIn: true},
	{Kind: events.KindBlockedFileRejected, Label: "Release rejected for a blocked file", Scope: domain.ScopeAdmin, OptIn: true},
}

// KindsFor lists the kinds a role may subscribe its URLs to.
func KindsFor(admin bool) []KindSpec {
	if admin {
		return slices.Clone(KindSpecs)
	}
	return slices.DeleteFunc(slices.Clone(KindSpecs), func(k KindSpec) bool { return k.Scope != domain.ScopeRequester })
}

// Default reports whether a new URL of this role subscribes to the kind when its request names no kinds.
// An admin gets the kinds that need attention. A requester gets all of their own request kinds.
func (k KindSpec) Default(admin bool) bool {
	if admin {
		return k.Scope == domain.ScopeAdmin && !k.OptIn
	}
	return k.Scope == domain.ScopeRequester
}

// defaultKinds lists the kinds a new URL of this role starts with.
func defaultKinds(admin bool) []string {
	var kinds []string
	for _, spec := range KindsFor(admin) {
		if spec.Default(admin) {
			kinds = append(kinds, spec.Kind)
		}
	}
	return kinds
}

func kindSpecOf(kind string) (KindSpec, bool) {
	i := slices.IndexFunc(KindSpecs, func(k KindSpec) bool { return k.Kind == kind })
	if i < 0 {
		return KindSpec{}, false
	}
	return KindSpecs[i], true
}

// mayHold reports whether a user of this role may subscribe to kind.
func mayHold(admin bool, kind string) bool {
	spec, ok := kindSpecOf(kind)
	return ok && (admin || spec.Scope == domain.ScopeRequester)
}
