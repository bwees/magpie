package repositories

import (
	"context"
	"errors"
	"slices"
	"time"

	"magpie/internal/agentproto"
	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

var (
	ErrAgentNotFound  = apperr.New(apperr.KindNotFound, "agent_not_found", "no such agent")
	ErrDeviceNotFound = errors.New("transcode: device not found")
)

// AgentRepository stores agents, their devices and tested capabilities. Writes take the caller's
// transaction from db.Write so events publish with them.
type AgentRepository struct {
	db *database.DB
}

func NewAgentRepository(d *database.DB) *AgentRepository {
	return &AgentRepository{db: d}
}

// Register creates or refreshes the agent from its Hello and replaces its devices. It reports whether
// the agent was already online.
func (r *AgentRepository) Register(ctx context.Context, hello agentproto.Hello, now time.Time, retestDelay time.Duration) (wasOnline bool, err error) {
	existing, err := r.Row(ctx, hello.AgentID)
	switch {
	case errors.Is(err, ErrAgentNotFound):
		existing = models.AgentRow{ID: string(hello.AgentID), CreatedAt: now}
	case err != nil:
		return false, err
	default:
		wasOnline = existing.Online
	}

	existing.Hostname = hello.Hostname
	existing.Version = hello.Version
	existing.FFmpegVersion = hello.FFmpegVersion
	existing.ReportedMode = string(hello.Mode)
	existing.ScratchFreeBytes = hello.ScratchFree
	existing.Online = true
	existing.LastSeenAt = now
	tables := database.Tables(ctx, r.db)
	if _, err := tables.Agents.Upsert(ctx, &existing, ant.OnConflict(&models.Agents.ID)); err != nil {
		return false, err
	}

	if _, err := tables.AgentDevices.Where(ant.Eq(&models.AgentDevices.AgentID, existing.ID)).Delete(ctx); err != nil {
		return false, err
	}
	return wasOnline, r.SaveDevices(ctx, hello.AgentID, hello.Devices, now, retestDelay)
}

// SaveDevices upserts each reported device with its capabilities. A device that passed nothing is
// unhealthy and gets a retest after retestDelay.
func (r *AgentRepository) SaveDevices(ctx context.Context, agent domain.AgentID, reports []agentproto.DeviceReport, now time.Time, retestDelay time.Duration) error {
	tables := database.Tables(ctx, r.db)
	for _, report := range reports {
		healthy := slices.ContainsFunc(report.Capabilities, func(c agentproto.CapabilityResult) bool { return c.OK })
		device := models.DeviceRow{
			AgentID:     string(agent),
			DeviceID:    report.DeviceID,
			Vendor:      string(report.Vendor),
			Name:        report.Name,
			Driver:      report.Driver,
			MaxSessions: report.MaxSessions,
			Healthy:     healthy,
			TestedAt:    now,
		}
		if !healthy {
			retestAt := now.Add(retestDelay)
			device.RetestAt = &retestAt
		}
		_, err := tables.AgentDevices.Upsert(ctx, &device, ant.OnConflict(&models.AgentDevices.AgentID).And(ant.F(&models.AgentDevices.DeviceID)))
		if err != nil {
			return err
		}
		_, err = tables.DeviceCapabilities.
			Where(ant.Eq(&models.DeviceCapabilities.AgentID, device.AgentID), ant.Eq(&models.DeviceCapabilities.DeviceID, device.DeviceID)).Delete(ctx)
		if err != nil {
			return err
		}
		for _, result := range report.Capabilities {
			row := models.CapabilityRow{
				AgentID:    string(agent),
				DeviceID:   report.DeviceID,
				Capability: string(result.Capability),
				OK:         result.OK,
				Error:      result.Error,
				TestedAt:   now,
			}
			key := ant.OnConflict(&models.DeviceCapabilities.AgentID).
				And(ant.F(&models.DeviceCapabilities.DeviceID)).And(ant.F(&models.DeviceCapabilities.Capability))
			if _, err := tables.DeviceCapabilities.Upsert(ctx, &row, key); err != nil {
				return err
			}
		}
	}
	return nil
}

// RecordPassed remembers each capability the reports passed and returns those no agent had passed before.
func (r *AgentRepository) RecordPassed(ctx context.Context, agent domain.AgentID, reports []agentproto.DeviceReport, now time.Time) ([]domain.Capability, error) {
	var first []domain.Capability
	for _, report := range reports {
		for _, result := range report.Capabilities {
			if !result.OK {
				continue
			}
			row := models.PassedCapabilityRow{Capability: result.Capability, AgentID: agent, PassedAt: now}
			created, err := database.Tables(ctx, r.db).PassedCapabilities.Upsert(ctx, &row, ant.OnConflict(&models.PassedCapabilities.Capability).DoNothing())
			if err != nil {
				return nil, err
			}
			if created {
				first = append(first, result.Capability)
			}
		}
	}
	return first, nil
}

// Seen records a heartbeat and reports whether the agent was already online.
func (r *AgentRepository) Seen(ctx context.Context, id domain.AgentID, scratchFree int64, now time.Time) (wasOnline bool, err error) {
	row, err := r.Row(ctx, id)
	if err != nil {
		return false, err
	}
	return row.Online, only(r.update(ctx, id,
		ant.Set(&models.Agents.Online, true), ant.Set(&models.Agents.LastSeenAt, now), ant.Set(&models.Agents.ScratchFreeBytes, scratchFree)))
}

// MarkUnhealthy takes a device out of scheduling until a retest at retestAt passes.
func (r *AgentRepository) MarkUnhealthy(ctx context.Context, key domain.SlotKey, retestAt time.Time) error {
	updated, err := database.Tables(ctx, r.db).AgentDevices.
		Where(ant.Eq(&models.AgentDevices.AgentID, string(key.Agent)), ant.Eq(&models.AgentDevices.DeviceID, key.Device)).
		Update(ctx, ant.Set(&models.AgentDevices.Healthy, false), ant.Set(&models.AgentDevices.RetestAt, &retestAt))
	if err == nil && updated == 0 {
		return ErrDeviceNotFound
	}
	return err
}

// SilentAgents returns online agents not heard from since cutoff.
func (r *AgentRepository) SilentAgents(ctx context.Context, cutoff time.Time) ([]models.AgentRow, error) {
	return all(database.Tables(ctx, r.db).Agents.Where(ant.Eq(&models.Agents.Online, true), ant.Lt(&models.Agents.LastSeenAt, cutoff)).All(ctx))
}

func (r *AgentRepository) SetOffline(ctx context.Context, id domain.AgentID) error {
	return only(r.update(ctx, id, ant.Set(&models.Agents.Online, false)))
}

func (r *AgentRepository) SetThroughput(ctx context.Context, id domain.AgentID, bps int64) error {
	return only(r.update(ctx, id, ant.Set(&models.Agents.ThroughputBps, bps)))
}

func (r *AgentRepository) update(ctx context.Context, id domain.AgentID, changes ...ant.Assignment) (int64, error) {
	return database.Tables(ctx, r.db).Agents.Where(ant.Eq(&models.Agents.ID, string(id))).Update(ctx, changes...)
}

// DueRetests returns unhealthy devices of online agents whose retest time has come, and moves each
// one's next retest to next so a retest that never answers is asked for again.
func (r *AgentRepository) DueRetests(ctx context.Context, now, next time.Time) ([]domain.SlotKey, error) {
	online := database.Tables(ctx, r.db).Agents.Where(ant.Eq(&models.Agents.Online, true))
	rows, err := database.Tables(ctx, r.db).AgentDevices.Where(
		ant.InSub(&models.AgentDevices.AgentID, ant.SubOf(online, &models.Agents.ID)),
		ant.Eq(&models.AgentDevices.Healthy, false),
		ant.Lte(&models.AgentDevices.RetestAt, &now),
	).UpdateReturning(ctx, ant.Set(&models.AgentDevices.RetestAt, &next))
	if err != nil {
		return nil, err
	}
	keys := make([]domain.SlotKey, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, domain.SlotKey{Agent: domain.AgentID(row.AgentID), Device: row.DeviceID})
	}
	return keys, nil
}

func (r *AgentRepository) UpdateOverrides(ctx context.Context, id domain.AgentID, o domain.AgentOverrides) error {
	mode := string(o.Mode)
	updated, err := r.update(ctx, id,
		ant.Set(&models.Agents.SlotsOverride, o.SlotsOverride), ant.Set(&models.Agents.ModeOverride, &mode), ant.Set(&models.Agents.Draining, o.Draining))
	if err == nil && updated == 0 {
		return ErrAgentNotFound
	}
	return err
}

func (r *AgentRepository) Row(ctx context.Context, id domain.AgentID) (models.AgentRow, error) {
	row, err := one(database.Tables(ctx, r.db).Agents.Find(ctx, string(id)))
	if errors.Is(err, apperr.ErrNotFound) {
		return row, ErrAgentNotFound
	}
	return row, err
}

// Agents returns every agent with devices and capabilities, ordered by hostname.
func (r *AgentRepository) Agents(ctx context.Context) ([]domain.Agent, error) {
	tables := database.Tables(ctx, r.db)
	return loadAgents(ctx, tables.Agents.Query(), tables.AgentDevices.Query(), tables.DeviceCapabilities.Query())
}

// AgentTx reads one agent inside a write transaction.
func (r *AgentRepository) AgentTx(ctx context.Context, id domain.AgentID) (domain.Agent, error) {
	tables := database.Tables(ctx, r.db)
	agents, err := loadAgents(ctx,
		tables.Agents.Where(ant.Eq(&models.Agents.ID, string(id))),
		tables.AgentDevices.Where(ant.Eq(&models.AgentDevices.AgentID, string(id))),
		tables.DeviceCapabilities.Where(ant.Eq(&models.DeviceCapabilities.AgentID, string(id))),
	)
	if err != nil {
		return domain.Agent{}, err
	}
	if len(agents) == 0 {
		return domain.Agent{}, ErrAgentNotFound
	}
	return agents[0], nil
}

func loadAgents(
	ctx context.Context, agentQuery *ant.Query[models.AgentRow], deviceQuery *ant.Query[models.DeviceRow], capabilityQuery *ant.Query[models.CapabilityRow],
) ([]domain.Agent, error) {
	agents, err := agentQuery.OrderBy(&models.Agents.Hostname).ThenBy(&models.Agents.ID).All(ctx)
	if err != nil {
		return nil, err
	}
	devices, err := deviceQuery.OrderBy(&models.AgentDevices.DeviceID).All(ctx)
	if err != nil {
		return nil, err
	}
	capabilities, err := capabilityQuery.OrderBy(&models.DeviceCapabilities.Capability).All(ctx)
	if err != nil {
		return nil, err
	}

	byDevice := map[domain.SlotKey][]domain.CapabilityTest{}
	for _, c := range capabilities {
		key := domain.SlotKey{Agent: domain.AgentID(c.AgentID), Device: c.DeviceID}
		byDevice[key] = append(byDevice[key], domain.CapabilityTest{Name: c.Capability, OK: c.OK, Error: c.Error, TestedAt: c.TestedAt})
	}
	byAgent := map[domain.AgentID][]domain.AgentDevice{}
	for _, d := range devices {
		agent := domain.AgentID(d.AgentID)
		byAgent[agent] = append(byAgent[agent], domain.AgentDevice{
			ID:           d.DeviceID,
			Vendor:       d.Vendor,
			Name:         d.Name,
			Driver:       d.Driver,
			MaxSessions:  d.MaxSessions,
			Healthy:      d.Healthy,
			Capabilities: byDevice[domain.SlotKey{Agent: agent, Device: d.DeviceID}],
		})
	}

	result := make([]domain.Agent, 0, len(agents))
	for _, a := range agents {
		mode := a.ReportedMode
		if a.ModeOverride != nil {
			mode = *a.ModeOverride
		}
		result = append(result, domain.Agent{
			ID:               domain.AgentID(a.ID),
			Hostname:         a.Hostname,
			Version:          a.Version,
			FFmpegVersion:    a.FFmpegVersion,
			Mode:             domain.TransferMode(mode),
			SlotsOverride:    a.SlotsOverride,
			Online:           a.Online,
			Draining:         a.Draining,
			LastSeenAt:       a.LastSeenAt,
			ScratchFreeBytes: a.ScratchFreeBytes,
			ThroughputBps:    a.ThroughputBps,
			Devices:          byAgent[domain.AgentID(a.ID)],
		})
	}
	return result, nil
}
