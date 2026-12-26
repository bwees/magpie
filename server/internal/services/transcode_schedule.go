package services

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"

	"magpie/internal/agentproto"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
)

// Schedule is one scheduler pass: expired offers and leases go back to the queue, prefetched jobs whose
// device freed up start, and queued jobs are offered to free slots.
func (s *TranscodeService) Schedule(ctx context.Context) error {
	if err := s.ExpireOffers(ctx); err != nil {
		return fmt.Errorf("expiring offers: %w", err)
	}
	if err := s.expireLeases(ctx); err != nil {
		return fmt.Errorf("expiring leases: %w", err)
	}
	fleet, prefetched, err := s.fleet(ctx)
	if err != nil {
		return err
	}
	s.startPrefetched(ctx, &fleet, prefetched)

	policy, err := repositories.PolicyKey.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	queued, rows, err := s.queued(ctx, policy.Enabled)
	if err != nil {
		return err
	}
	agents := map[domain.AgentID]domain.Agent{}
	for _, agent := range fleet.Agents {
		agents[agent.ID] = agent
	}
	for _, offer := range Plan(queued, fleet) {
		if err := s.offer(ctx, rows[offer.Job], offer, agents[offer.Slot.Agent], policy); err != nil {
			slog.ErrorContext(ctx, "transcode: offering a job", "job", offer.Job, "agent", offer.Slot.Agent, "error", err)
		}
	}
	return nil
}

func (s *TranscodeService) ExpireOffers(ctx context.Context) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		var rows []models.JobRow
		cutoff := s.now().Add(-s.timings.OfferTimeout)
		if err := s.db.Conn(ctx).Where("state = ? AND offered_at < ?", domain.JobStateOffered, cutoff).Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			if err := s.requeueOffer(ctx, row, nil); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *TranscodeService) expireLeases(ctx context.Context) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		var rows []models.JobRow
		if err := s.db.Conn(ctx).Where("state IN ? AND lease_expires_at < ?", repositories.AgentHeld, s.now()).Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			slog.WarnContext(ctx, "transcode: lease expired", "job", row.ID, "agent", agentOf(row), "state", row.State)
			if err := s.failAttempt(ctx, row, leaseExpired); err != nil {
				return err
			}
		}
		return nil
	})
}

// fleet reads the agents and what their devices run. prefetched are the jobs agents hold for later.
func (s *TranscodeService) fleet(ctx context.Context) (Fleet, []models.JobRow, error) {
	agents, err := s.transcodes.Agents(ctx)
	if err != nil {
		return Fleet{}, nil, err
	}
	current, err := agentSettingsKey.Get(ctx, s.settings)
	if err != nil {
		return Fleet{}, nil, err
	}
	var held []models.JobRow
	if err := s.db.Conn(ctx).Where("state IN ? AND agent_id IS NOT NULL", repositories.SlotStates).Find(&held).Error; err != nil {
		return Fleet{}, nil, err
	}
	fleet := Fleet{
		Agents: agents, Running: map[domain.SlotKey]int{}, Prefetching: map[domain.AgentID]bool{}, Busy: s.hub.Busy(),
		DefaultSlots: current.DefaultSlotsPerGPU,
	}
	var prefetched []models.JobRow
	for _, row := range held {
		if row.Prefetch {
			fleet.Prefetching[*row.AgentID] = true
			prefetched = append(prefetched, row)
			continue
		}
		fleet.Running[slotOf(row)]++
	}
	return fleet, prefetched, nil
}

func slotOf(row models.JobRow) domain.SlotKey {
	key := domain.SlotKey{Agent: *row.AgentID}
	if row.DeviceID != nil {
		key.Device = *row.DeviceID
	}
	return key
}

// startPrefetched tells an agent to encode the job it prefetched once that job's device has a free slot.
func (s *TranscodeService) startPrefetched(ctx context.Context, fleet *Fleet, prefetched []models.JobRow) {
	for _, row := range prefetched {
		if !slices.Contains(repositories.AgentHeld, row.State) {
			continue
		}
		key := slotOf(row)
		if fleet.freeSlots()[key] == 0 {
			continue
		}
		err := s.hub.Send(ctx, key.Agent, agentproto.TypeStart, agentproto.Start{Job: row.ID})
		if err != nil {
			slog.WarnContext(ctx, "transcode: starting a prefetched job", "job", row.ID, "agent", key.Agent, "error", err)
			continue
		}
		err = s.db.Write(ctx, func(ctx context.Context) error {
			_, err := repositories.MoveJob(s.db.Conn(ctx), row.ID, repositories.AgentHeld, map[string]any{"prefetch": false, "updated_at": s.now()})
			return err
		})
		if err != nil {
			slog.ErrorContext(ctx, "transcode: recording a started prefetch", "job", row.ID, "error", err)
			continue
		}
		fleet.Running[key]++
		delete(fleet.Prefetching, key.Agent)
		s.gate.ReleaseJob(row.ID)
	}
}

// queued lists the jobs that may be offered now, in offer order. Transcodes wait while transcoding is
// turned off.
func (s *TranscodeService) queued(ctx context.Context, transcoding bool) ([]QueuedJob, map[domain.JobID]models.JobRow, error) {
	now := s.now()
	var rows []models.JobRow
	q := s.db.Conn(ctx).Where("state = ? AND (not_before IS NULL OR not_before <= ?)", domain.JobStateQueued, now)
	if !transcoding {
		q = q.Where("kind <> ?", domain.JobKindTranscode)
	}
	err := q.Order(models.OfferOrder).Find(&rows).Error
	if err != nil {
		return nil, nil, err
	}
	resumable := s.hub.Resumable()
	queued := make([]QueuedJob, 0, len(rows))
	byID := make(map[domain.JobID]models.JobRow, len(rows))
	for _, row := range rows {
		excluded, err := row.Excluded()
		if err != nil {
			return nil, nil, err
		}
		job := QueuedJob{
			ID:             row.ID,
			Needs:          row.Needs(),
			ExcludedAgents: excluded,
			SourceSize:     row.SourceSize,
			LastAgent:      row.LastAgentID,
			Backlog:        row.Backlog(),
		}
		if row.AvoidAgentID != nil && row.AvoidUntil != nil && row.AvoidUntil.After(now) {
			job.Avoid = row.AvoidAgentID
		}
		if held, ok := resumable[row.ID]; ok && held.ETag == row.TransferETag {
			job.ResumableOn = &held.Agent
		}
		queued = append(queued, job)
		byID[row.ID] = row
	}
	return queued, byID, nil
}

// offer builds the job's spec for the chosen device, records the offer and sends it.
func (s *TranscodeService) offer(ctx context.Context, row models.JobRow, offer Offer, agent domain.Agent, policy domain.TranscodePolicy) error {
	source, err := s.library.SourceForProcessing(ctx, row.MediaFileID)
	if errors.Is(err, apperr.ErrNotFound) {
		return s.failQueued(ctx, row, final(ReasonSourceGone))
	}
	if err != nil {
		return err
	}
	info, err := s.files.Stat(source.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return s.failQueued(ctx, row, final(ReasonSourceMissing))
	}
	if err != nil {
		return err
	}
	device, ok := deviceOf(agent, offer.Slot.Device)
	if !ok {
		return errUnknownDevice
	}
	spec := agentproto.JobSpec{
		Job:      row.ID,
		DeviceID: device.ID,
		Source: agentproto.SourceRef{
			URL:       agentproto.SourcePath(row.ID),
			Size:      info.Size,
			ETag:      info.ETag(),
			Container: source.MediaInfo.Container,
		},
		OutputURL:  agentproto.OutputPath(row.ID),
		OutputName: stagedName(row.ID, row.Kind),
	}
	if row.Kind == domain.JobKindWhisper {
		params, ok := whisperParams(row, source.MediaInfo)
		if !ok {
			return s.failQueued(ctx, row, final(ReasonNoAudio))
		}
		spec.Kind, spec.Whisper = agentproto.KindWhisper, &params
	} else {
		keep, err := languagesToKeep(ctx, s.catalog, row.TitleID)
		if err != nil {
			return err
		}
		params, err := transcodeParams(policy, row.Plan(), agentproto.Vendor(device.Vendor), source.MediaInfo, keep)
		if err != nil {
			return err
		}
		spec.Kind, spec.Transcode = agentproto.KindTranscode, &params
	}
	encoded, err := repositories.EncodeJSON(spec)
	if err != nil {
		return err
	}
	now := s.now()
	lease := now.Add(s.timings.LeaseTTL)
	var offered bool
	err = s.db.Write(ctx, func(ctx context.Context) error {
		offered, err = repositories.MoveJob(s.db.Conn(ctx), row.ID, []domain.JobState{domain.JobStateQueued}, map[string]any{
			"state": domain.JobStateOffered, "agent_id": offer.Slot.Agent, "device_id": device.ID, "offered_at": now,
			"lease_expires_at": lease, "prefetch": offer.Prefetch, "spec": encoded, "source_etag": source.ETag,
			"transfer_etag": spec.Source.ETag, "source_size": info.Size, "staging_path": StagedPath(source.StagingDir, row.ID, row.Kind),
			"updated_at": now,
		})
		return err
	})
	if err != nil || !offered {
		return err
	}
	jobOffer := agentproto.JobOffer{Spec: spec, LeaseExpires: lease, Prefetch: offer.Prefetch}
	if err := s.hub.Send(ctx, offer.Slot.Agent, agentproto.TypeJobOffer, jobOffer); err != nil {
		return errors.Join(err, s.db.Write(ctx, func(ctx context.Context) error {
			row.State = domain.JobStateOffered
			return s.requeueOffer(ctx, row, nil)
		}))
	}
	return nil
}

// failQueued ends a queued job that can't run, such as one whose file is gone.
func (s *TranscodeService) failQueued(ctx context.Context, row models.JobRow, f failure) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		row.AgentID = nil
		return s.failAttempt(ctx, row, f)
	})
}

func deviceOf(agent domain.Agent, id string) (domain.AgentDevice, bool) {
	i := slices.IndexFunc(agent.Devices, func(d domain.AgentDevice) bool { return d.ID == id })
	if i < 0 {
		return domain.AgentDevice{}, false
	}
	return agent.Devices[i], true
}
