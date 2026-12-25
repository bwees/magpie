package activity

import (
	"context"
	"fmt"
	"strings"
	"time"

	"magpie/internal/activity/api"
	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/web"
)

const (
	// maxStageTitles bounds one library-grid stage lookup.
	maxStageTitles = 500
	// recentTitles fills Home's "Recently active" grid.
	recentTitles = 24
)

type TimelineEntryResponse struct {
	EventID  string             `json:"eventId"`
	Type     string             `json:"type"`
	Severity api.Severity       `json:"severity"`
	Episodes []domain.EpisodeID `json:"episodes"`
	Text     string             `json:"text"`
	Detail   string             `json:"detail"`
	At       time.Time          `json:"at"`
	// Milestone marks an entry that moves the title forward, or a final failure. Requesters see only these.
	Milestone bool `json:"milestone"`
}

type HistoryEntryResponse struct {
	TimelineEntryResponse
	TitleID   *domain.TitleID `json:"titleId"`
	TitleName string          `json:"titleName"`
	// Topic groups entries about no title, e.g. one agent or one service; TopicName names it.
	Topic     string `json:"topic"`
	TopicName string `json:"topicName"`
}

type SubsChipResponse struct {
	State     string            `json:"state"`
	Satisfied []domain.Language `json:"satisfied"`
	Missing   []domain.Language `json:"missing"`
}

// PipelineStepResponse is one step of a movie or episode. Phase, Percent, SpeedBps and SecondsLeft are live
// values of a running step.
type PipelineStepResponse struct {
	State       api.StepState   `json:"state"`
	At          *time.Time      `json:"at"`
	Reason      string          `json:"reason"`
	Release     string          `json:"release"`
	AgentID     *domain.AgentID `json:"agentId"`
	JobID       *domain.JobID   `json:"jobId"`
	Phase       string          `json:"phase"`
	Percent     *int            `json:"percent"`
	SpeedBps    *int64          `json:"speedBps"`
	SecondsLeft *int            `json:"secondsLeft"`
}

type PipelineStepsResponse struct {
	Download  PipelineStepResponse `json:"download"`
	Import    PipelineStepResponse `json:"import"`
	Subtitles PipelineStepResponse `json:"subtitles"`
	Transcode PipelineStepResponse `json:"transcode"`
}

type PipelineRowResponse struct {
	TitleID   domain.TitleID    `json:"titleId"`
	EpisodeID *domain.EpisodeID `json:"episodeId"`
	// RequestID is set on the rows of a requests query.
	RequestID  *domain.RequestID     `json:"requestId"`
	Season     int                   `json:"season"`
	Number     int                   `json:"number"`
	Wanted     bool                  `json:"wanted"`
	Stage      api.Stage             `json:"stage"`
	Failed     bool                  `json:"failed"`
	Detail     string                `json:"detail"`
	Steps      PipelineStepsResponse `json:"steps"`
	DownloadID *domain.DownloadID    `json:"downloadId"`
	Subs       *SubsChipResponse     `json:"subs,omitzero"`
	UpdatedAt  time.Time             `json:"updatedAt"`
}

// PageQuery selects a part of a list that is sorted newest first.
type PageQuery struct {
	Before *time.Time `query:"before" doc:"Only entries strictly older than this RFC 3339 time"`
	Limit  int        `query:"limit" doc:"At most this many entries (default 50, max 200)"`
}

type TimelineRequest struct {
	Title domain.TitleID `query:"title" required:"true" minLength:"1" doc:"Title ID"`
	PageQuery
	User domain.Principal
}

type HistoryRequest struct {
	Severity api.Severity    `query:"severity" doc:"Only entries at this severity or above"`
	Category HistoryCategory `query:"category" doc:"Only entries of this category"`
	Search   string          `query:"q" doc:"Only entries whose title, agent or service name contains this text"`
	PageQuery
}

// PipelineRequest asks for one of its queries.
type PipelineRequest struct {
	Title    domain.TitleID     `query:"title" doc:"One title's rows, movies first then episodes in season/number order"`
	Titles   []domain.TitleID   `query:"titles" maxItems:"500" doc:"The least-advanced row of each title, for library grids"`
	Requests []domain.RequestID `query:"requests" maxItems:"500" doc:"The least-advanced row of each request's seasons, in input order; the viewer's own requests, or any for an admin"`
	Active   bool               `query:"active" doc:"Rows searching, downloading, importing or transcoding"`
	Recent   bool               `query:"recent" doc:"The summary row of the 24 most recently changed titles, newest first"`
	User     domain.Principal
}

func (in PipelineRequest) Validate() error {
	chosen := 0
	for _, set := range []bool{in.Title != "", len(in.Titles) > 0, len(in.Requests) > 0, in.Active, in.Recent} {
		if set {
			chosen++
		}
	}
	if chosen != 1 {
		return apperr.Invalid("pass exactly one of title, titles, requests, active=true or recent=true")
	}
	return nil
}

type Controller struct {
	service *Service
}

func NewController(s *Service) *Controller {
	return &Controller{service: s}
}

func (c *Controller) RegisterRoutes(r *web.Router) {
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
	r.Post("/activity/notification-urls", c.addNotificationURL, web.Route{Access: signedIn, ID: "addNotificationUrl", Summary: fmt.Sprintf("Add a shoutrrr URL (at most %d per user)", MaxNotificationURLs)})
	r.Patch("/activity/notification-urls/{id}", c.updateNotificationURL, web.Route{Access: signedIn, ID: "updateNotificationUrl", Summary: "Change a URL's label or event kinds"})
	r.Delete("/activity/notification-urls/{id}", c.deleteNotificationURL, web.Route{Access: signedIn, ID: "deleteNotificationUrl", Summary: "Delete a notification URL"})
	r.Post("/activity/notification-urls/{id}/test", c.testNotificationURL, web.Route{Access: signedIn, ID: "testNotificationUrl", Summary: "Send a test message to a URL now"})
}

func (c *Controller) timeline(ctx context.Context, in TimelineRequest) ([]TimelineEntryResponse, error) {
	entries, err := c.service.Timeline(ctx, in.User, in.Title, api.Page(in.PageQuery))
	return mapAll(entries, timelineEntryResponse), err
}

func (c *Controller) pipeline(ctx context.Context, in PipelineRequest) ([]PipelineRowResponse, error) {
	var rows []api.PipelineRow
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

func (c *Controller) titleStages(ctx context.Context, in PipelineRequest) ([]api.PipelineRow, error) {
	stages, err := c.service.TitleStages(ctx, in.User, in.Titles)
	rows := make([]api.PipelineRow, 0, len(stages))
	for _, title := range in.Titles {
		if row, ok := stages[title]; ok {
			rows = append(rows, row)
		}
	}
	return rows, err
}

func (c *Controller) requestStages(ctx context.Context, in PipelineRequest) ([]PipelineRowResponse, error) {
	stages, err := c.service.RequestStages(ctx, in.User, in.Requests)
	rows := make([]PipelineRowResponse, 0, len(stages))
	for _, id := range in.Requests {
		if row, ok := stages[id]; ok {
			response := pipelineRowResponse(row)
			response.RequestID = &id
			rows = append(rows, response)
		}
	}
	return rows, err
}

func (c *Controller) history(ctx context.Context, in HistoryRequest) ([]HistoryEntryResponse, error) {
	filter := HistoryFilter{MinSeverity: in.Severity, Category: in.Category, Search: strings.TrimSpace(in.Search)}
	entries, err := c.service.History(ctx, filter, api.Page(in.PageQuery))
	return mapAll(entries, historyEntryResponse), err
}

func mapAll[T, R any](items []T, fn func(T) R) []R {
	out := make([]R, 0, len(items))
	for _, item := range items {
		out = append(out, fn(item))
	}
	return out
}

func timelineEntryResponse(e api.TimelineEntry) TimelineEntryResponse {
	return TimelineEntryResponse{
		EventID: e.EventID, Type: e.Type, Severity: e.Severity, Episodes: e.Episodes,
		Text: e.Text, Detail: e.Detail, At: e.At, Milestone: isMilestone(e),
	}
}

func historyEntryResponse(e api.TimelineEntry) HistoryEntryResponse {
	return HistoryEntryResponse{
		TimelineEntryResponse: timelineEntryResponse(e), TitleID: e.Title, TitleName: e.TitleName,
		Topic: e.Topic, TopicName: e.TopicName,
	}
}

func pipelineRowResponse(r api.PipelineRow) PipelineRowResponse {
	response := PipelineRowResponse{
		TitleID: r.Title, EpisodeID: r.Episode, Season: r.Season, Number: r.Number, Wanted: r.Wanted,
		Stage: r.Stage, Failed: r.Failed, Detail: r.Detail, DownloadID: r.Download,
		UpdatedAt: r.Updated,
		Steps: PipelineStepsResponse{
			Download:  pipelineStepResponse(r.Steps.Download),
			Import:    pipelineStepResponse(r.Steps.Import),
			Subtitles: pipelineStepResponse(r.Steps.Subtitles),
			Transcode: pipelineStepResponse(r.Steps.Transcode),
		},
	}
	if r.Subs != nil {
		response.Subs = &SubsChipResponse{State: r.Subs.State, Satisfied: r.Subs.Satisfied, Missing: r.Subs.Missing}
	}
	return response
}

func pipelineStepResponse(s api.Step) PipelineStepResponse {
	response := PipelineStepResponse{
		State: s.State, At: s.At, Reason: s.Reason, Release: s.Release, AgentID: s.Agent,
		JobID: s.Job, Phase: s.Phase, Percent: s.Percent, SpeedBps: s.SpeedBps,
	}
	if s.Remaining != nil {
		seconds := int(s.Remaining.Seconds())
		response.SecondsLeft = &seconds
	}
	return response
}
