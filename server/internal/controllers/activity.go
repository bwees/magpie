package controllers

import (
	"context"
	"fmt"
	"strings"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/services"

	"github.com/bwees/gusset/web"
)

const (
	// maxStageTitles bounds one library-grid stage lookup.
	maxStageTitles = 500
	// recentTitles fills Home's "Recently active" grid.
	recentTitles = 24
)

type ActivityController struct {
	service *services.ActivityService
}

func NewActivityController(s *services.ActivityService) *ActivityController {
	return &ActivityController{service: s}
}

func (c *ActivityController) RegisterRoutes(r *web.Router) {
	admin, signedIn := web.Needs(domain.PermissionAdmin), web.SignedIn()
	r.Get("/activity/timeline", c.timeline, web.Route{Access: signedIn, ID: "getTimeline", Summary: "A title's timeline, newest first"})
	r.Get("/activity/pipeline", c.pipeline, web.Route{Access: signedIn, ID: "getPipeline", Summary: "Pipeline rows: one title's rows, each listed title's or request's summary row, the active rows, or the recently active titles' summary rows"})
	r.Get("/activity/history", c.history, web.Route{Access: admin, ID: "getHistory", Summary: "The global history, newest first (admin)"})

	r.Get("/activity/attention", c.attention, web.Route{Access: admin, ID: "getAttention", Summary: "Open attention items, oldest first, without snoozed items or muted titles (admin)"})
	r.Get("/activity/attention/resolved", c.resolvedAttention, web.Route{Access: admin, ID: "getResolvedAttention", Summary: "Attention items that cleared on their own since a time, newest first (admin)"})
	r.Post("/activity/attention/{id}/snooze", c.snoozeAttention, web.Route{Access: admin, ID: "snoozeAttention", Summary: "Hide an attention item for a day or a week (admin)"})
	r.Post("/activity/attention/{id}/mute", c.muteAttention, web.Route{Access: admin, ID: "muteAttention", Summary: "Hide the problems of the item's title until restored; not for requests and issues (admin)"})
	r.Post("/activity/attention/{id}/dismiss", c.dismissAttention, web.Route{Access: admin, ID: "dismissAttention", Summary: "Dismiss one problem; requests and issues cannot be dismissed (admin)"})
	r.Post("/activity/attention/{id}/restore", c.restoreAttention, web.Route{Access: admin, ID: "restoreAttention", Summary: "Undo a snooze, a dismissal or a mute (admin)"})

	r.Get("/activity/notifications", c.notifications, web.Route{Access: signedIn, ID: "listNotifications", Summary: "Your in-app notifications, newest first, and how many are unread"})
	r.Post("/activity/notifications/{id}/read", c.markRead, web.Route{Access: signedIn, ID: "markNotificationRead", Summary: "Mark one of your notifications read"})
	r.Post("/activity/notifications/read-all", c.markAllRead, web.Route{Access: signedIn, ID: "markAllNotificationsRead", Summary: "Mark all your notifications read"})
	r.Get("/activity/notification-kinds", c.notificationKinds, web.Route{Access: signedIn, ID: "listNotificationKinds", Summary: "The notification kinds your role may subscribe a URL to"})
	r.Get("/activity/notification-urls", c.notificationURLs, web.Route{Access: signedIn, ID: "listNotificationUrls", Summary: "Your notification URLs, masked"})
	r.Post("/activity/notification-urls", c.addNotificationURL, web.Route{Access: signedIn, ID: "addNotificationUrl", Summary: fmt.Sprintf("Add a shoutrrr URL (at most %d per user)", domain.MaxNotificationURLs)})
	r.Patch("/activity/notification-urls/{id}", c.updateNotificationURL, web.Route{Access: signedIn, ID: "updateNotificationUrl", Summary: "Change a URL's label or event kinds"})
	r.Delete("/activity/notification-urls/{id}", c.deleteNotificationURL, web.Route{Access: signedIn, ID: "deleteNotificationUrl", Summary: "Delete a notification URL"})
	r.Post("/activity/notification-urls/{id}/test", c.testNotificationURL, web.Route{Access: signedIn, ID: "testNotificationUrl", Summary: "Send a test message to a URL now"})
}

func (c *ActivityController) timeline(ctx context.Context, in dtos.TimelineRequest) ([]dtos.TimelineEntryResponse, error) {
	entries, err := c.service.Timeline(ctx, in.User, in.Title, domain.Page(in.PageQuery))
	return mapAll(entries, timelineEntryResponse), err
}

func (c *ActivityController) pipeline(ctx context.Context, in dtos.PipelineRequest) ([]dtos.PipelineRowResponse, error) {
	var rows []domain.PipelineRow
	var err error
	switch {
	case len(in.Requests) > 0:
		return c.requestStages(ctx, in)
	case in.Title != "":
		rows, err = c.service.Pipeline(ctx, in.User, in.Title)
	case in.Active:
		rows, err = c.service.ActivePipeline(ctx, in.User)
	case in.Recent:
		rows, err = c.service.RecentStages(ctx, in.User, recentTitles, maxStageTitles)
	default:
		rows, err = c.titleStages(ctx, in)
	}
	return mapAll(rows, pipelineRowResponse), err
}

func (c *ActivityController) titleStages(ctx context.Context, in dtos.PipelineRequest) ([]domain.PipelineRow, error) {
	stages, err := c.service.TitleStages(ctx, in.User, in.Titles)
	rows := make([]domain.PipelineRow, 0, len(stages))
	for _, title := range in.Titles {
		if row, ok := stages[title]; ok {
			rows = append(rows, row)
		}
	}
	return rows, err
}

func (c *ActivityController) requestStages(ctx context.Context, in dtos.PipelineRequest) ([]dtos.PipelineRowResponse, error) {
	stages, err := c.service.RequestStages(ctx, in.User, in.Requests)
	rows := make([]dtos.PipelineRowResponse, 0, len(stages))
	for _, id := range in.Requests {
		if row, ok := stages[id]; ok {
			response := pipelineRowResponse(row)
			response.RequestID = &id
			rows = append(rows, response)
		}
	}
	return rows, err
}

func (c *ActivityController) history(ctx context.Context, in dtos.HistoryRequest) ([]dtos.HistoryEntryResponse, error) {
	filter := events.HistoryFilter{MinSeverity: in.Severity, Category: in.Category, Search: strings.TrimSpace(in.Search)}
	entries, err := c.service.History(ctx, filter, domain.Page(in.PageQuery))
	return mapAll(entries, historyEntryResponse), err
}

func mapAll[T, R any](items []T, fn func(T) R) []R {
	out := make([]R, 0, len(items))
	for _, item := range items {
		out = append(out, fn(item))
	}
	return out
}

func timelineEntryResponse(e domain.TimelineEntry) dtos.TimelineEntryResponse {
	return dtos.TimelineEntryResponse{
		EventID: e.EventID, Type: e.Type, Severity: e.Severity, Episodes: e.Episodes,
		Text: e.Text, Detail: e.Detail, At: e.At, Milestone: services.IsMilestone(e),
	}
}

func historyEntryResponse(e domain.TimelineEntry) dtos.HistoryEntryResponse {
	return dtos.HistoryEntryResponse{
		TimelineEntryResponse: timelineEntryResponse(e), TitleID: e.Title, TitleName: e.TitleName,
		Topic: e.Topic, TopicName: e.TopicName,
	}
}

func pipelineRowResponse(r domain.PipelineRow) dtos.PipelineRowResponse {
	response := dtos.PipelineRowResponse{
		TitleID: r.Title, EpisodeID: r.Episode, Season: r.Season, Number: r.Number, Wanted: r.Wanted,
		Stage: r.Stage, Failed: r.Failed, Detail: r.Detail, DownloadID: r.Download,
		UpdatedAt: r.Updated,
		Steps: dtos.PipelineStepsResponse{
			Download:  pipelineStepResponse(r.Steps.Download),
			Import:    pipelineStepResponse(r.Steps.Import),
			Subtitles: pipelineStepResponse(r.Steps.Subtitles),
			Transcode: pipelineStepResponse(r.Steps.Transcode),
		},
	}
	if r.Subs != nil {
		response.Subs = &dtos.SubsChipResponse{State: r.Subs.State, Satisfied: r.Subs.Satisfied, Missing: r.Subs.Missing}
	}
	return response
}

func pipelineStepResponse(s domain.PipelineStep) dtos.PipelineStepResponse {
	response := dtos.PipelineStepResponse{
		State: s.State, At: s.At, Reason: s.Reason, Release: s.Release, AgentID: s.Agent,
		JobID: s.Job, Phase: s.Phase, Percent: s.Percent, SpeedBps: s.SpeedBps,
	}
	if s.Remaining != nil {
		seconds := int(s.Remaining.Seconds())
		response.SecondsLeft = &seconds
	}
	return response
}
