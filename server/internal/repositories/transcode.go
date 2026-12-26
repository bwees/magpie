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
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
	var existing models.AgentRow
	err = r.db.Conn(ctx).Where("id = ?", hello.AgentID).Take(&existing).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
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
	if err := r.db.Conn(ctx).Save(&existing).Error; err != nil {
		return false, err
	}

	if err := r.db.Conn(ctx).Where("agent_id = ?", hello.AgentID).Delete(&models.DeviceRow{}).Error; err != nil {
		return false, err
	}
	return wasOnline, r.SaveDevices(ctx, hello.AgentID, hello.Devices, now, retestDelay)
}

// SaveDevices upserts each reported device with its capabilities. A device that passed nothing is
// unhealthy and gets a retest after retestDelay.
func (r *AgentRepository) SaveDevices(ctx context.Context, agent domain.AgentID, reports []agentproto.DeviceReport, now time.Time, retestDelay time.Duration) error {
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
		if err := r.db.Conn(ctx).Save(&device).Error; err != nil {
			return err
		}
		if err := r.db.Conn(ctx).Where("agent_id = ? AND device_id = ?", agent, report.DeviceID).Delete(&models.CapabilityRow{}).Error; err != nil {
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
			if err := r.db.Conn(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error; err != nil {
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
			created := r.db.Conn(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
			if created.Error != nil {
				return nil, created.Error
			}
			if created.RowsAffected > 0 {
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
	return row.Online, r.db.Conn(ctx).Model(&models.AgentRow{}).Where("id = ?", id).
		Updates(map[string]any{"online": true, "last_seen_at": now, "scratch_free_bytes": scratchFree}).Error
}

// MarkUnhealthy takes a device out of scheduling until a retest at retestAt passes.
func (r *AgentRepository) MarkUnhealthy(ctx context.Context, key domain.SlotKey, retestAt time.Time) error {
	result := r.db.Conn(ctx).Model(&models.DeviceRow{}).Where("agent_id = ? AND device_id = ?", key.Agent, key.Device).
		Updates(map[string]any{"healthy": false, "retest_at": retestAt})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrDeviceNotFound
	}
	return nil
}

// SilentAgents returns online agents not heard from since cutoff.
func (r *AgentRepository) SilentAgents(ctx context.Context, cutoff time.Time) ([]models.AgentRow, error) {
	var rows []models.AgentRow
	err := r.db.Conn(ctx).Where("online AND last_seen_at < ?", cutoff).Find(&rows).Error
	return rows, err
}

func (r *AgentRepository) SetOffline(ctx context.Context, id domain.AgentID) error {
	return r.db.Conn(ctx).Model(&models.AgentRow{}).Where("id = ?", id).Update("online", false).Error
}

// DueRetests returns unhealthy devices of online agents whose retest time has come, and moves each
// one's next retest to next so a retest that never answers is asked for again.
func (r *AgentRepository) DueRetests(ctx context.Context, now, next time.Time) ([]domain.SlotKey, error) {
	var rows []models.DeviceRow
	err := r.db.Conn(ctx).Joins("JOIN "+models.AgentsTable+" ON "+models.AgentsTable+".id = "+models.DevicesTable+".agent_id").
		Where(models.AgentsTable+".online AND NOT "+models.DevicesTable+".healthy AND "+models.DevicesTable+".retest_at <= ?", now).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	keys := make([]domain.SlotKey, 0, len(rows))
	for _, row := range rows {
		if err := r.db.Conn(ctx).Model(&row).Update("retest_at", next).Error; err != nil {
			return nil, err
		}
		keys = append(keys, domain.SlotKey{Agent: domain.AgentID(row.AgentID), Device: row.DeviceID})
	}
	return keys, nil
}

func (r *AgentRepository) UpdateOverrides(ctx context.Context, id domain.AgentID, o domain.AgentOverrides) error {
	mode := string(o.Mode)
	result := r.db.Conn(ctx).Model(&models.AgentRow{}).Where("id = ?", id).
		Updates(map[string]any{"slots_override": o.SlotsOverride, "mode_override": &mode, "draining": o.Draining})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrAgentNotFound
	}
	return nil
}

func (r *AgentRepository) Row(ctx context.Context, id domain.AgentID) (models.AgentRow, error) {
	var row models.AgentRow
	err := r.db.Conn(ctx).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, ErrAgentNotFound
	}
	return row, err
}

// Agents returns every agent with devices and capabilities, ordered by hostname.
func (r *AgentRepository) Agents(ctx context.Context) ([]domain.Agent, error) {
	return r.AgentsRow(ctx, nil)
}

// AgentTx reads one agent inside a write transaction.
func (r *AgentRepository) AgentTx(ctx context.Context, id domain.AgentID) (domain.Agent, error) {
	agents, err := r.AgentsRow(ctx, &id)
	if err != nil {
		return domain.Agent{}, err
	}
	if len(agents) == 0 {
		return domain.Agent{}, ErrAgentNotFound
	}
	return agents[0], nil
}

func (r *AgentRepository) AgentsRow(ctx context.Context, only *domain.AgentID) ([]domain.Agent, error) {
	agentQuery, deviceQuery, capabilityQuery := r.db.Conn(ctx), r.db.Conn(ctx), r.db.Conn(ctx)
	if only != nil {
		agentQuery = agentQuery.Where("id = ?", *only)
		deviceQuery = deviceQuery.Where("agent_id = ?", *only)
		capabilityQuery = capabilityQuery.Where("agent_id = ?", *only)
	}

	var agents []models.AgentRow
	if err := agentQuery.Order("hostname, id").Find(&agents).Error; err != nil {
		return nil, err
	}
	var devices []models.DeviceRow
	if err := deviceQuery.Order("device_id").Find(&devices).Error; err != nil {
		return nil, err
	}
	var capabilities []models.CapabilityRow
	if err := capabilityQuery.Order("capability").Find(&capabilities).Error; err != nil {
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
