package dtos

import (
	"time"

	"magpie/internal/domain"
	"magpie/internal/events"

	"github.com/bwees/gusset/apperr"
)

type TimelineEntryResponse struct {
	EventID  string             `json:"eventId"`
	Type     string             `json:"type"`
	Severity domain.Severity    `json:"severity"`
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
	State       domain.PipelineStepState `json:"state"`
	At          *time.Time               `json:"at"`
	Reason      string                   `json:"reason"`
	Release     string                   `json:"release"`
	AgentID     *domain.AgentID          `json:"agentId"`
	JobID       *domain.JobID            `json:"jobId"`
	Phase       string                   `json:"phase"`
	Percent     *int                     `json:"percent"`
	SpeedBps    *int64                   `json:"speedBps"`
	SecondsLeft *int                     `json:"secondsLeft"`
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
	Stage      domain.PipelineStage  `json:"stage"`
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
	Severity domain.Severity        `query:"severity" doc:"Only entries at this severity or above"`
	Category events.HistoryCategory `query:"category" doc:"Only entries of this category"`
	Search   string                 `query:"q" doc:"Only entries whose title, agent or service name contains this text"`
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
