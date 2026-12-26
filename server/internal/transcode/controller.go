package transcode

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"time"

	"magpie/internal/domain"
	"magpie/internal/platform/config"
	"magpie/internal/transcode/api"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

type AgentCapabilityResponse struct {
	Capability string    `json:"capability"` // ENC_HEVC_10 | ENC_AV1_10 | DEC_HEVC_10 | DEC_H264_8 | PIPELINE_HEVC_10 | WHISPER_VULKAN
	OK         bool      `json:"ok"`
	Error      string    `json:"error"`
	TestedAt   time.Time `json:"testedAt"`
}

type AgentDeviceResponse struct {
	ID           string                    `json:"id"`
	Vendor       string                    `json:"vendor"`
	Name         string                    `json:"name"`
	Driver       string                    `json:"driver"`
	MaxSessions  int                       `json:"maxSessions"` // 0 = unknown
	Healthy      bool                      `json:"healthy"`
	Slots        int                       `json:"slots"` // this GPU's own limit of concurrent jobs
	Capabilities []AgentCapabilityResponse `json:"capabilities"`
}

type AgentResponse struct {
	ID               string           `json:"id"`
	Hostname         string           `json:"hostname"`
	Version          string           `json:"version"`
	FFmpegVersion    string           `json:"ffmpegVersion"`
	Mode             api.TransferMode `json:"mode"`
	SlotsOverride    *int             `json:"slotsOverride"` // null uses the default slots per GPU
	Online           bool             `json:"online"`
	Draining         bool             `json:"draining"`
	LastSeenAt       time.Time        `json:"lastSeenAt"`
	ScratchFreeBytes int64            `json:"scratchFreeBytes"`
	ThroughputBps    int64            `json:"throughputBps"` // 0 until the agent has transferred a job
	// UsableSlots is the jobs the healthy GPUs may run at once, as the scheduler counts them.
	UsableSlots int `json:"usableSlots"`
	// LifetimeSavedBytes is what the agent's swapped transcodes saved.
	LifetimeSavedBytes int64                 `json:"lifetimeSavedBytes"`
	Devices            []AgentDeviceResponse `json:"devices"`
}

type AgentByID struct {
	ID domain.AgentID `path:"id"`
}

type UpdateAgentRequest struct {
	AgentByID
	// SlotsOverride replaces the default slots per GPU. Null uses the default, and 0 drains the agent through its slots.
	SlotsOverride *int             `json:"slotsOverride" minimum:"0" maximum:"8"`
	Mode          api.TransferMode `json:"mode"`
	Draining      bool             `json:"draining"`
}

type RetestResponse struct {
	Agent string `json:"agent"`
}

type AgentSecretResponse struct {
	Configured bool   `json:"configured"`
	Masked     string `json:"masked"`
	Secret     string `json:"secret"` // for the Copy button
}

type TranscodeSettingsResponse struct {
	Enabled           bool                        `json:"enabled"`
	TargetCodec       api.TargetCodec             `json:"targetCodec"` // HEVC_10 | AV1_10
	Preset            api.Preset                  `json:"preset"`      // ARCHIVE | HIGH | BALANCED | SMALL
	BitrateCapsMbps   map[api.ResolutionClass]int `json:"bitrateCapsMbps"`
	SkipAlreadyTarget bool                        `json:"skipAlreadyTarget"`
	SkipLowBitrate    bool                        `json:"skipLowBitrate"`
	LowBitratePct     int                         `json:"lowBitratePct"`
	MinSavingPct      int                         `json:"minSavingPct"`
	// EncoderOverrides replaces the calibrated quality value of an encoder.
	EncoderOverrides   map[string]int `json:"encoderOverrides"`
	TransferCap        int            `json:"transferCap"`
	DefaultSlotsPerGPU int            `json:"defaultSlotsPerGpu"`
	// Encoders is the calibration table, read-only.
	Encoders []EncoderCalibrationResponse `json:"encoders"`
}

type EncoderCalibrationResponse struct {
	Encoder    string             `json:"encoder"`    // hevc_nvenc, av1_qsv, libx265, …
	QualityArg string             `json:"qualityArg"` // cq | global_quality | crf
	Min        int                `json:"min"`
	Max        int                `json:"max"`
	Presets    map[api.Preset]int `json:"presets"`
}

// UpdateTranscodeSettingsRequest replaces every setting; the bounds are in 12-settings. Policy.validate checks the maps.
type UpdateTranscodeSettingsRequest struct {
	Enabled            bool                        `json:"enabled"`
	TargetCodec        api.TargetCodec             `json:"targetCodec"`
	Preset             api.Preset                  `json:"preset"`
	BitrateCapsMbps    map[api.ResolutionClass]int `json:"bitrateCapsMbps"`
	SkipAlreadyTarget  bool                        `json:"skipAlreadyTarget"`
	SkipLowBitrate     bool                        `json:"skipLowBitrate"`
	LowBitratePct      int                         `json:"lowBitratePct" minimum:"10" maximum:"100"`
	MinSavingPct       int                         `json:"minSavingPct" minimum:"0" maximum:"90"`
	EncoderOverrides   map[string]int              `json:"encoderOverrides"`
	TransferCap        int                         `json:"transferCap" minimum:"1" maximum:"16"`
	DefaultSlotsPerGPU int                         `json:"defaultSlotsPerGpu" minimum:"1" maximum:"4"`
}

type JobResponse struct {
	ID          string          `json:"id"`
	Kind        api.JobKind     `json:"kind"`  // TRANSCODE | WHISPER
	State       api.JobState    `json:"state"` // QUEUED … CANCELLED
	MediaFile   string          `json:"mediaFile"`
	Title       string          `json:"title"`
	TitleName   string          `json:"titleName"`
	Episodes    string          `json:"episodes"` // S01E02; empty for a movie
	FileName    string          `json:"fileName"`
	Origin      domain.Origin   `json:"origin"`               // DOWNLOAD | LIBRARY_SCAN | MIGRATION
	TargetCodec api.TargetCodec `json:"targetCodec,omitzero"` // not for Whisper
	Language    domain.Language `json:"language"`             // the subtitle Whisper writes; empty for a transcode
	Agent       *string         `json:"agent"`                // running it, or the last attempt's
	AgentName   string          `json:"agentName"`
	Attempt     int             `json:"attempt"`
	MaxAttempts int             `json:"maxAttempts"`
	Progress    float64         `json:"progress"`   // 0..1 within the current state
	Prefetched  bool            `json:"prefetched"` // fetched ahead; encodes when its slot frees
	Error       string          `json:"error"`
	QueuedAt    time.Time       `json:"queuedAt"`
	NotBefore   *time.Time      `json:"notBefore"` // a retry waits until then
	FinishedAt  *time.Time      `json:"finishedAt"`
}

type JobListResponse struct {
	Jobs []JobResponse `json:"jobs"`
	// Counts holds the jobs per state; states without jobs are absent.
	Counts map[api.JobState]int `json:"counts"`
	// Total is the jobs the state and kind filters match, on every page.
	Total int `json:"total"`
	// Backlog is the queued jobs of files found by a library scan or a migration.
	Backlog int `json:"backlog"`
	// Skipped counts eligible files kept as they are, per reason; reasons without files are absent.
	Skipped map[api.SkipReason]int `json:"skipped"`
}

type ListJobsRequest struct {
	States []api.JobState `query:"state" doc:"Only jobs in these states"`
	Kind   api.JobKind    `query:"kind" doc:"Only TRANSCODE or WHISPER jobs"`
	Limit  int            `query:"limit" default:"200" minimum:"1" doc:"At most this many jobs"`
	Offset int            `query:"offset" minimum:"0" doc:"Skip this many jobs of the order, for the next page"`
}

type JobByID struct {
	ID domain.JobID `path:"id"`
}

type Controller struct {
	service *AgentService
	jobs    *JobService
	secret  gusset.Secret
}

func NewController(service *AgentService, jobs *JobService, c config.Config) *Controller {
	return &Controller{service: service, jobs: jobs, secret: c.AgentSecret}
}

func (c *Controller) RegisterRoutes(r *web.Router) {
	admin := web.Needs(domain.PermissionAdmin)
	r.Get("/transcode/jobs", c.listJobs, web.Route{Access: admin, ID: "listTranscodeJobs", Summary: "Jobs agents hold, then queued jobs in offer order, then finished ones (admin)"})
	r.Post("/transcode/jobs/{id}/cancel", c.cancelJob, web.Route{Access: admin, Status: http.StatusOK, ID: "cancelTranscodeJob", Summary: "Cancel an unfinished job; its agent drops it (admin)"})
	r.Post("/transcode/jobs/{id}/retry", c.retryJob, web.Route{Access: admin, Status: http.StatusOK, ID: "retryTranscodeJob", Summary: "Queue a FAILED or NOT_WORTH_IT job again from its first attempt (admin)"})
	r.Delete("/transcode/jobs/{id}", c.dismissJob, web.Route{Access: admin, ID: "dismissTranscodeJob", Summary: "Delete a FAILED or NOT_WORTH_IT job (admin)"})

	r.Get("/transcode/agents", c.listAgents, web.Route{Access: admin, ID: "listAgents", Summary: "Agents with devices and tested capabilities, by hostname (admin)"})
	r.Patch("/transcode/agents/{id}", c.updateAgent, web.Route{Access: admin, ID: "updateAgent", Summary: "Set an agent's slots override, transfer mode and draining (admin)"})
	r.Post("/transcode/agents/{id}/retest", c.retestAgent, web.Route{Access: admin, Status: http.StatusAccepted, ID: "retestAgent", Summary: "Ask a connected agent to re-run its capability tests (admin)"})
	r.Get("/transcode/secret", c.getSecret, web.Route{Access: admin, ID: "getAgentSecret", Summary: "The agent shared secret from MAGPIE_AGENT_SECRET, masked and for copying (admin)"})
	r.Get("/transcode/settings", c.getSettings, web.Route{Access: admin, ID: "getTranscodeSettings", Summary: "Transcode settings (admin)"})
	r.Put("/transcode/settings", c.updateSettings, web.Route{Access: admin, ID: "updateTranscodeSettings", Summary: "Update transcode settings; a policy change re-evaluates the backlog (admin)"})

	r.Get("/transcode/backlog", c.backlog, web.Route{Access: admin, ID: "getTranscodeBacklog", Summary: "Queued backlog jobs, eligible files and skips per reason (admin)"})
	r.Post("/transcode/backlog/sweep", c.sweep, web.Route{Access: admin, Status: http.StatusAccepted, ID: "sweepTranscodeBacklog", Summary: "Re-evaluate every eligible and skipped file against the current policy, in the background (admin)"})
	r.Get("/transcode/exclusions", c.listExclusions, web.Route{Access: admin, ID: "listTranscodeExclusions", Summary: "Titles and root folders kept out of transcoding (admin)"})
	r.Put("/transcode/exclusions/{scope}/{ref}", c.exclude, web.Route{Access: admin, ID: "excludeFromTranscoding", Summary: "Keep a title or root folder out of transcoding; its queued jobs are cancelled (admin)"})
	r.Delete("/transcode/exclusions/{scope}/{ref}", c.include, web.Route{Access: admin, ID: "includeInTranscoding", Summary: "End an exclusion and evaluate its files again (admin)"})
}

func (c *Controller) listAgents(ctx context.Context, _ gusset.None) ([]AgentResponse, error) {
	agents, err := c.service.Agents(ctx)
	if err != nil {
		return nil, err
	}
	return c.agentResponses(ctx, agents...)
}

func (c *Controller) updateAgent(ctx context.Context, in UpdateAgentRequest) (AgentResponse, error) {
	agent, err := c.service.Update(ctx, in.ID, AgentOverrides{SlotsOverride: in.SlotsOverride, Mode: in.Mode, Draining: in.Draining})
	if err != nil {
		return AgentResponse{}, err
	}
	responses, err := c.agentResponses(ctx, agent)
	if err != nil {
		return AgentResponse{}, err
	}
	return responses[0], nil
}

func (c *Controller) agentResponses(ctx context.Context, agents ...api.Agent) ([]AgentResponse, error) {
	defaultSlots, err := c.service.DefaultSlots(ctx)
	if err != nil {
		return nil, err
	}
	saved, err := c.jobs.SavedBytes(ctx)
	if err != nil {
		return nil, err
	}
	responses := make([]AgentResponse, 0, len(agents))
	for _, agent := range agents {
		r := agentResponse(agent, defaultSlots)
		r.LifetimeSavedBytes = saved[agent.ID]
		responses = append(responses, r)
	}
	return responses, nil
}

func (c *Controller) retestAgent(ctx context.Context, in AgentByID) (RetestResponse, error) {
	return RetestResponse{Agent: string(in.ID)}, c.service.Retest(ctx, in.ID)
}

func (c *Controller) getSecret(context.Context, gusset.None) (AgentSecretResponse, error) {
	return AgentSecretResponse{Configured: c.secret != "", Masked: masked(c.secret), Secret: c.secret.Reveal()}, nil
}

func (c *Controller) getSettings(ctx context.Context, _ gusset.None) (TranscodeSettingsResponse, error) {
	agents, err := c.service.Settings(ctx)
	if err != nil {
		return TranscodeSettingsResponse{}, err
	}
	policy, err := c.jobs.Policy(ctx)
	if err != nil {
		return TranscodeSettingsResponse{}, err
	}
	overrides := policy.EncoderOverrides
	if overrides == nil {
		overrides = map[string]int{}
	}
	return TranscodeSettingsResponse{
		Enabled: policy.Enabled, TargetCodec: policy.TargetCodec, Preset: policy.Preset, BitrateCapsMbps: policy.CapsMbps,
		SkipAlreadyTarget: policy.SkipAlreadyTarget, SkipLowBitrate: policy.SkipLowBitrate, LowBitratePct: policy.LowBitratePct,
		MinSavingPct: policy.MinSavingPct, EncoderOverrides: overrides,
		TransferCap: agents.TransferCap, DefaultSlotsPerGPU: agents.DefaultSlotsPerGPU,
		Encoders: encoderCalibrations(),
	}, nil
}

func encoderCalibrations() []EncoderCalibrationResponse {
	all := Calibrations()
	response := make([]EncoderCalibrationResponse, 0, len(all))
	for _, encoder := range slices.Sorted(maps.Keys(all)) {
		cal := all[encoder]
		response = append(response, EncoderCalibrationResponse{
			Encoder: encoder, QualityArg: cal.Quality.Arg, Min: cal.Quality.Min, Max: cal.Quality.Max, Presets: cal.Presets,
		})
	}
	return response
}

// updateSettings stores the policy first, because only the policy can still be wrong here.
func (c *Controller) updateSettings(ctx context.Context, in UpdateTranscodeSettingsRequest) (TranscodeSettingsResponse, error) {
	err := c.jobs.UpdatePolicy(ctx, Policy{
		Enabled: in.Enabled, TargetCodec: in.TargetCodec, Preset: in.Preset, CapsMbps: in.BitrateCapsMbps,
		SkipAlreadyTarget: in.SkipAlreadyTarget, SkipLowBitrate: in.SkipLowBitrate, LowBitratePct: in.LowBitratePct,
		MinSavingPct: in.MinSavingPct, EncoderOverrides: in.EncoderOverrides,
	})
	if err != nil {
		return TranscodeSettingsResponse{}, err
	}
	if err := c.service.UpdateSettings(ctx, AgentSettings{TransferCap: in.TransferCap, DefaultSlotsPerGPU: in.DefaultSlotsPerGPU}); err != nil {
		return TranscodeSettingsResponse{}, err
	}
	return c.getSettings(ctx, gusset.None{})
}

func (c *Controller) listJobs(ctx context.Context, in ListJobsRequest) (JobListResponse, error) {
	list, err := c.jobs.Jobs(ctx, JobFilter(in))
	if err != nil {
		return JobListResponse{}, err
	}
	backlog, err := c.jobs.Backlog(ctx)
	if err != nil {
		return JobListResponse{}, err
	}
	response := JobListResponse{
		Jobs: make([]JobResponse, 0, len(list.Jobs)), Counts: list.Counts, Total: list.Total, Backlog: backlog.Backlog, Skipped: backlog.Skipped,
	}
	for _, view := range list.Jobs {
		response.Jobs = append(response.Jobs, jobResponse(view))
	}
	return response, nil
}

func (c *Controller) cancelJob(ctx context.Context, in JobByID) (JobResponse, error) {
	if err := c.jobs.Cancel(ctx, in.ID, ReasonCancelled); err != nil {
		return JobResponse{}, err
	}
	return c.job(ctx, in.ID)
}

func (c *Controller) retryJob(ctx context.Context, in JobByID) (JobResponse, error) {
	if err := c.jobs.Retry(ctx, in.ID); err != nil {
		return JobResponse{}, err
	}
	return c.job(ctx, in.ID)
}

func (c *Controller) job(ctx context.Context, id domain.JobID) (JobResponse, error) {
	view, err := c.jobs.Job(ctx, id)
	return jobResponse(view), err
}

func (c *Controller) dismissJob(ctx context.Context, in JobByID) (gusset.None, error) {
	return gusset.None{}, c.jobs.Dismiss(ctx, in.ID)
}

func jobResponse(v JobView) JobResponse {
	var agent *string
	if v.Agent != nil {
		id := string(*v.Agent)
		agent = &id
	}
	return JobResponse{
		ID: string(v.ID), Kind: v.Kind, State: v.State, MediaFile: string(v.MediaFile), Title: string(v.Title),
		TitleName: v.TitleName, Episodes: v.Episodes, FileName: v.FileName, Origin: v.Origin, TargetCodec: v.TargetCodec,
		Language: v.Language, Agent: agent, AgentName: v.AgentName, Attempt: v.Attempt, MaxAttempts: MaxAttempts, Progress: v.Progress,
		Prefetched: v.Prefetched, Error: v.Error, QueuedAt: v.QueuedAt, NotBefore: v.NotBefore, FinishedAt: v.FinishedAt,
	}
}

func agentResponse(agent api.Agent, defaultSlots int) AgentResponse {
	devices := make([]AgentDeviceResponse, 0, len(agent.Devices))
	for _, d := range agent.Devices {
		capabilities := make([]AgentCapabilityResponse, 0, len(d.Capabilities))
		for _, c := range d.Capabilities {
			capabilities = append(capabilities, AgentCapabilityResponse{Capability: c.Name, OK: c.OK, Error: c.Error, TestedAt: c.TestedAt})
		}
		devices = append(devices, AgentDeviceResponse{
			ID:           d.ID,
			Vendor:       d.Vendor,
			Name:         d.Name,
			Driver:       d.Driver,
			MaxSessions:  d.MaxSessions,
			Healthy:      d.Healthy,
			Slots:        SlotLimit(agent, d, defaultSlots),
			Capabilities: capabilities,
		})
	}
	return AgentResponse{
		ID:               string(agent.ID),
		Hostname:         agent.Hostname,
		Version:          agent.Version,
		FFmpegVersion:    agent.FFmpegVersion,
		Mode:             agent.Mode,
		SlotsOverride:    agent.SlotsOverride,
		Online:           agent.Online,
		Draining:         agent.Draining,
		LastSeenAt:       agent.LastSeenAt,
		ScratchFreeBytes: agent.ScratchFreeBytes,
		ThroughputBps:    agent.ThroughputBps,
		UsableSlots:      UsableSlots(agent, defaultSlots),
		Devices:          devices,
	}
}
