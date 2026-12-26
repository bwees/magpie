package controllers

import (
	"context"
	"maps"
	"net/http"
	"slices"

	"magpie/internal/config"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/repositories"
	"magpie/internal/services"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

type TranscodeController struct {
	service *services.AgentService
	jobs    *services.TranscodeService
	secret  gusset.Secret
}

func NewTranscodeController(service *services.AgentService, jobs *services.TranscodeService, c config.Config) *TranscodeController {
	return &TranscodeController{service: service, jobs: jobs, secret: c.AgentSecret}
}

func (c *TranscodeController) RegisterRoutes(r *web.Router) {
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

func (c *TranscodeController) listAgents(ctx context.Context, _ gusset.None) ([]dtos.AgentResponse, error) {
	agents, err := c.service.Agents(ctx)
	if err != nil {
		return nil, err
	}
	return c.agentResponses(ctx, agents...)
}

func (c *TranscodeController) updateAgent(ctx context.Context, in dtos.UpdateAgentRequest) (dtos.AgentResponse, error) {
	agent, err := c.service.Update(ctx, in.ID, domain.AgentOverrides{SlotsOverride: in.SlotsOverride, Mode: in.Mode, Draining: in.Draining})
	if err != nil {
		return dtos.AgentResponse{}, err
	}
	responses, err := c.agentResponses(ctx, agent)
	if err != nil {
		return dtos.AgentResponse{}, err
	}
	return responses[0], nil
}

func (c *TranscodeController) agentResponses(ctx context.Context, agents ...domain.Agent) ([]dtos.AgentResponse, error) {
	defaultSlots, err := c.service.DefaultSlots(ctx)
	if err != nil {
		return nil, err
	}
	saved, err := c.jobs.SavedBytes(ctx)
	if err != nil {
		return nil, err
	}
	responses := make([]dtos.AgentResponse, 0, len(agents))
	for _, agent := range agents {
		r := agentResponse(agent, defaultSlots)
		r.LifetimeSavedBytes = saved[agent.ID]
		responses = append(responses, r)
	}
	return responses, nil
}

func (c *TranscodeController) retestAgent(ctx context.Context, in dtos.AgentByID) (dtos.RetestResponse, error) {
	return dtos.RetestResponse{Agent: string(in.ID)}, c.service.Retest(ctx, in.ID)
}

func (c *TranscodeController) getSecret(context.Context, gusset.None) (dtos.AgentSecretResponse, error) {
	return dtos.AgentSecretResponse{Configured: c.secret != "", Masked: services.Masked(c.secret), Secret: c.secret.Reveal()}, nil
}

func (c *TranscodeController) getSettings(ctx context.Context, _ gusset.None) (dtos.TranscodeSettingsResponse, error) {
	agents, err := c.service.Settings(ctx)
	if err != nil {
		return dtos.TranscodeSettingsResponse{}, err
	}
	policy, err := c.jobs.Policy(ctx)
	if err != nil {
		return dtos.TranscodeSettingsResponse{}, err
	}
	overrides := policy.EncoderOverrides
	if overrides == nil {
		overrides = map[string]int{}
	}
	return dtos.TranscodeSettingsResponse{
		Enabled: policy.Enabled, TargetCodec: policy.TargetCodec, Preset: policy.Preset, BitrateCapsMbps: policy.CapsMbps,
		SkipAlreadyTarget: policy.SkipAlreadyTarget, SkipLowBitrate: policy.SkipLowBitrate, LowBitratePct: policy.LowBitratePct,
		MinSavingPct: policy.MinSavingPct, EncoderOverrides: overrides,
		TransferCap: agents.TransferCap, DefaultSlotsPerGPU: agents.DefaultSlotsPerGPU,
		Encoders: encoderCalibrations(),
	}, nil
}

func encoderCalibrations() []dtos.EncoderCalibrationResponse {
	all := services.Calibrations()
	response := make([]dtos.EncoderCalibrationResponse, 0, len(all))
	for _, encoder := range slices.Sorted(maps.Keys(all)) {
		cal := all[encoder]
		response = append(response, dtos.EncoderCalibrationResponse{
			Encoder: encoder, QualityArg: cal.Quality.Arg, Min: cal.Quality.Min, Max: cal.Quality.Max, Presets: cal.Presets,
		})
	}
	return response
}

// updateSettings stores the policy first, because only the policy can still be wrong here.
func (c *TranscodeController) updateSettings(ctx context.Context, in dtos.UpdateTranscodeSettingsRequest) (dtos.TranscodeSettingsResponse, error) {
	err := c.jobs.UpdatePolicy(ctx, domain.TranscodePolicy{
		Enabled: in.Enabled, TargetCodec: in.TargetCodec, Preset: in.Preset, CapsMbps: in.BitrateCapsMbps,
		SkipAlreadyTarget: in.SkipAlreadyTarget, SkipLowBitrate: in.SkipLowBitrate, LowBitratePct: in.LowBitratePct,
		MinSavingPct: in.MinSavingPct, EncoderOverrides: in.EncoderOverrides,
	})
	if err != nil {
		return dtos.TranscodeSettingsResponse{}, err
	}
	if err := c.service.UpdateSettings(ctx, services.AgentSettings{TransferCap: in.TransferCap, DefaultSlotsPerGPU: in.DefaultSlotsPerGPU}); err != nil {
		return dtos.TranscodeSettingsResponse{}, err
	}
	return c.getSettings(ctx, gusset.None{})
}

func (c *TranscodeController) listJobs(ctx context.Context, in dtos.ListJobsRequest) (dtos.JobListResponse, error) {
	list, err := c.jobs.Jobs(ctx, repositories.JobFilter(in))
	if err != nil {
		return dtos.JobListResponse{}, err
	}
	backlog, err := c.jobs.Backlog(ctx)
	if err != nil {
		return dtos.JobListResponse{}, err
	}
	response := dtos.JobListResponse{
		Jobs: make([]dtos.JobResponse, 0, len(list.Jobs)), Counts: list.Counts, Total: list.Total, Backlog: backlog.Backlog, Skipped: backlog.Skipped,
	}
	for _, view := range list.Jobs {
		response.Jobs = append(response.Jobs, jobResponse(view))
	}
	return response, nil
}

func (c *TranscodeController) cancelJob(ctx context.Context, in dtos.JobByID) (dtos.JobResponse, error) {
	if err := c.jobs.Cancel(ctx, in.ID, services.ReasonCancelled); err != nil {
		return dtos.JobResponse{}, err
	}
	return c.job(ctx, in.ID)
}

func (c *TranscodeController) retryJob(ctx context.Context, in dtos.JobByID) (dtos.JobResponse, error) {
	if err := c.jobs.Retry(ctx, in.ID); err != nil {
		return dtos.JobResponse{}, err
	}
	return c.job(ctx, in.ID)
}

func (c *TranscodeController) job(ctx context.Context, id domain.JobID) (dtos.JobResponse, error) {
	view, err := c.jobs.Job(ctx, id)
	return jobResponse(view), err
}

func (c *TranscodeController) dismissJob(ctx context.Context, in dtos.JobByID) (gusset.None, error) {
	return gusset.None{}, c.jobs.Dismiss(ctx, in.ID)
}

func jobResponse(v services.JobView) dtos.JobResponse {
	var agent *string
	if v.Agent != nil {
		id := string(*v.Agent)
		agent = &id
	}
	return dtos.JobResponse{
		ID: string(v.ID), Kind: v.Kind, State: v.State, MediaFile: string(v.MediaFile), Title: string(v.Title),
		TitleName: v.TitleName, Episodes: v.Episodes, FileName: v.FileName, Origin: v.Origin, TargetCodec: v.TargetCodec,
		Language: v.Language, Agent: agent, AgentName: v.AgentName, Attempt: v.Attempt, MaxAttempts: services.MaxAttempts, Progress: v.Progress,
		Prefetched: v.Prefetched, Error: v.Error, QueuedAt: v.QueuedAt, NotBefore: v.NotBefore, FinishedAt: v.FinishedAt,
	}
}

func agentResponse(agent domain.Agent, defaultSlots int) dtos.AgentResponse {
	devices := make([]dtos.AgentDeviceResponse, 0, len(agent.Devices))
	for _, d := range agent.Devices {
		capabilities := make([]dtos.AgentCapabilityResponse, 0, len(d.Capabilities))
		for _, c := range d.Capabilities {
			capabilities = append(capabilities, dtos.AgentCapabilityResponse{Capability: c.Name, OK: c.OK, Error: c.Error, TestedAt: c.TestedAt})
		}
		devices = append(devices, dtos.AgentDeviceResponse{
			ID:           d.ID,
			Vendor:       d.Vendor,
			Name:         d.Name,
			Driver:       d.Driver,
			MaxSessions:  d.MaxSessions,
			Healthy:      d.Healthy,
			Slots:        services.SlotLimit(agent, d, defaultSlots),
			Capabilities: capabilities,
		})
	}
	return dtos.AgentResponse{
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
		UsableSlots:      services.UsableSlots(agent, defaultSlots),
		Devices:          devices,
	}
}
