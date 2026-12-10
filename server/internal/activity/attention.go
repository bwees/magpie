package activity

import (
	"magpie/internal/activity/api"
	"magpie/internal/domain"
	libraryapi "magpie/internal/library/api"
	platformapi "magpie/internal/platform/api"
	"magpie/internal/platform/bus"
	requestsapi "magpie/internal/requests/api"
	transcodeapi "magpie/internal/transcode/api"
)

// attentionChange opens or clears the item of (Kind, Ref). File and Download find the title of an item
// keyed by a file or a download. Episodes set the item's scope when Scope is empty.
type attentionChange struct {
	Kind     string
	Ref      string
	Open     bool
	Title    *domain.TitleID
	File     domain.MediaFileID
	Download domain.DownloadID
	Episodes []domain.EpisodeID
	Agent    domain.AgentID
	Job      *domain.JobID
	Cause    string
	Scope    string
	Subject  string
	Text     string
	Action   string
}

var attentionChanges = map[string]func(bus.Event) ([]attentionChange, error){}

// onAttention registers which attention items events of one payload type open or clear.
func onAttention[T domain.Message](fn func(T) []attentionChange) {
	var zero T
	attentionChanges[zero.Type()] = func(ev bus.Event) ([]attentionChange, error) {
		payload, err := bus.Decode[T](ev)
		if err != nil {
			return nil, err
		}
		return fn(payload), nil
	}
}

func clearItem(kind, ref string) []attentionChange {
	return []attentionChange{{Kind: kind, Ref: ref}}
}

// issueCauses maps an issue's kind to its cause. An unknown kind is ISSUE_OTHER.
var issueCauses = map[string]string{
	requestsapi.IssueKindVideo:    api.CauseIssueVideo,
	requestsapi.IssueKindAudio:    api.CauseIssueAudio,
	requestsapi.IssueKindSubtitle: api.CauseIssueSubtitle,
	requestsapi.IssueKindOther:    api.CauseIssueOther,
}

// causeActions is the one action that fixes each cause.
var causeActions = map[string]string{
	api.CauseRequest:          api.ActionApprove,
	api.CauseIssueVideo:       api.ActionRegrab,
	api.CauseIssueAudio:       api.ActionRegrab,
	api.CauseIssueSubtitle:    api.ActionRerunSubtitles,
	api.CauseIssueOther:       api.ActionOpenIssue,
	api.CauseNoRelease:        api.ActionSearchAgain,
	api.CausePipelineFailed:   api.ActionOpenTitle,
	api.CauseImportFailed:     api.ActionRetryImport,
	api.CauseImportNeedsFiles: api.ActionMapFiles,
	api.CauseTranscodeFailed:  api.ActionRetry,
	api.CauseGPUJobFailed:     api.ActionRetry,
	api.CauseAgentOffline:     api.ActionViewAgent,
	api.CauseServiceDown:      api.ActionOpenSettings,
}

func issueCause(kind string) string {
	if cause, ok := issueCauses[kind]; ok {
		return cause
	}
	return api.CauseIssueOther
}

func init() {
	onAttention(func(e requestsapi.RequestCreated) []attentionChange {
		return []attentionChange{{
			Kind: api.AttentionRequestPending, Ref: string(e.Request), Open: true, Cause: api.CauseRequest,
			Text: capitalize(humanize(e.Kind)) + " request waiting for approval",
		}}
	})
	onAttention(func(e requestsapi.RequestApproved) []attentionChange {
		return clearItem(api.AttentionRequestPending, string(e.Request))
	})
	onAttention(func(e requestsapi.RequestDeclined) []attentionChange {
		return clearItem(api.AttentionRequestPending, string(e.Request))
	})
	onAttention(func(e requestsapi.RequestCancelled) []attentionChange {
		return clearItem(api.AttentionRequestPending, string(e.Request))
	})
	onAttention(func(e requestsapi.IssueReported) []attentionChange {
		change := attentionChange{
			Kind: api.AttentionIssueOpen, Ref: string(e.Issue), Open: true, Title: &e.Title, Cause: issueCause(e.Kind),
			Text: capitalize(humanize(e.Kind) + " issue reported"),
		}
		if e.Episode != nil {
			change.Episodes = []domain.EpisodeID{*e.Episode}
		}
		return []attentionChange{change}
	})
	onAttention(func(e requestsapi.IssueResolved) []attentionChange {
		return clearItem(api.AttentionIssueOpen, string(e.Issue))
	})

	onAttention(func(e libraryapi.ImportFailed) []attentionChange {
		change := attentionChange{
			Kind: api.AttentionImportStopped, Ref: string(e.Download), Open: true, Download: e.Download,
			Cause: api.CauseImportFailed, Text: "Import failed: " + e.Reason,
		}
		if e.Manual {
			change.Cause, change.Text = api.CauseImportNeedsFiles, "Import stopped: "+e.Reason
		}
		return []attentionChange{change}
	})
	onAttention(func(e libraryapi.ImportRemoved) []attentionChange {
		return clearItem(api.AttentionImportStopped, string(e.Download))
	})
	onAttention(func(e libraryapi.FileImported) []attentionChange {
		if e.Download == nil {
			return nil
		}
		return clearItem(api.AttentionImportStopped, string(*e.Download))
	})

	onAttention(func(e transcodeapi.JobFailed) []attentionChange {
		if !e.Final {
			return nil
		}
		job := e.Job
		if e.Kind == transcodeapi.JobKindTranscode {
			return []attentionChange{{
				Kind: api.AttentionTranscodeFailed, Ref: string(e.MediaFile), Open: true, File: e.MediaFile, Job: &job,
				Cause: api.CauseTranscodeFailed, Text: "Transcode failed: " + e.Reason,
			}}
		}
		return []attentionChange{{
			Kind: api.AttentionGPUJobFailed, Ref: string(e.MediaFile), Open: true, File: e.MediaFile, Job: &job,
			Cause: api.CauseGPUJobFailed, Text: jobKindText[e.Kind] + " failed: " + e.Reason,
		}}
	})
	onAttention(func(e transcodeapi.JobQueued) []attentionChange {
		if e.Kind == transcodeapi.JobKindTranscode {
			return clearItem(api.AttentionTranscodeFailed, string(e.MediaFile))
		}
		return clearItem(api.AttentionGPUJobFailed, string(e.MediaFile))
	})
	onAttention(func(e libraryapi.FileTranscoded) []attentionChange {
		return clearItem(api.AttentionTranscodeFailed, string(e.MediaFile))
	})
	onAttention(func(e transcodeapi.AgentOffline) []attentionChange {
		return []attentionChange{{
			Kind: api.AttentionAgentOffline, Ref: string(e.Agent), Open: true, Agent: e.Agent, Cause: api.CauseAgentOffline,
			Text: "Offline. Its jobs wait for another agent.",
		}}
	})
	onAttention(func(e transcodeapi.AgentOnline) []attentionChange {
		return clearItem(api.AttentionAgentOffline, string(e.Agent))
	})

	onAttention(func(e platformapi.ServiceHealthChanged) []attentionChange {
		if e.Healthy {
			return clearItem(api.AttentionServiceDown, string(e.Service))
		}
		return []attentionChange{{
			Kind: api.AttentionServiceDown, Ref: string(e.Service), Open: true, Cause: api.CauseServiceDown,
			Subject: serviceName(e.Service), Text: serviceName(e.Service) + " unreachable",
		}}
	})
}

// pipelineAttention is the PIPELINE_FAILED change for a title, given its failed rows in season/number order.
// The item names the first failure and counts the failed episodes.
func pipelineAttention(title domain.TitleID, failed []pipelineRow) attentionChange {
	change := attentionChange{Kind: api.AttentionPipelineFailed, Ref: string(title), Title: &title}
	if len(failed) == 0 {
		return change
	}
	change.Open, change.Text, change.Cause = true, failed[0].Detail, api.CausePipelineFailed
	if failed[0].Stage == api.StageSearching {
		change.Cause = api.CauseNoRelease
	}
	for _, row := range failed {
		if row.EpisodeID != movieEpisode {
			change.Episodes = append(change.Episodes, domain.EpisodeID(row.EpisodeID))
		}
	}
	return change
}
