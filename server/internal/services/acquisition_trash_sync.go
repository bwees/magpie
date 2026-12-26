package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"magpie/internal/clients"
	"magpie/internal/domain"
	"magpie/internal/repositories"
	"magpie/internal/utils/decision"
)

// trashApps are synced in this order. When both guides have a format of the same name, the first
// app's definition is kept, since movies and TV share one pool of formats.
var trashApps = []domain.TrashApp{domain.TrashRadarr, domain.TrashSonarr}

// Sonarr names its remux qualities "Bluray-1080p Remux"; Radarr and Magpie say "Remux-1080p".
var trashNameAliases = strings.NewReplacer("bluray-1080p remux", "remux-1080p", "bluray-2160p remux", "remux-2160p")

func trashNameKey(name string) string {
	return trashNameAliases.Replace(strings.ToLower(strings.TrimSpace(name)))
}

type TrashSyncService struct {
	*Base
	guides clients.TrashGuides
}

func NewTrashSyncService(base *Base, guides clients.TrashGuides) *TrashSyncService {
	return &TrashSyncService{Base: base, guides: guides}
}

func (s *TrashSyncService) Status(ctx context.Context) (domain.TrashSyncState, error) {
	return repositories.TrashSyncStateKey.Get(ctx, s.settings)
}

// RequestSync starts a sync in the background, because fetching the guides outlasts a request.
func (s *TrashSyncService) RequestSync(ctx context.Context) error {
	return s.jobs.RunSchedule(ctx, trashSync)
}

func (s *TrashSyncService) GuideProfiles(ctx context.Context) ([]repositories.TrashGuideProfile, error) {
	return s.quality.TrashProfiles(ctx)
}

type trashGuide struct {
	app      domain.TrashApp
	formats  []clients.TrashCustomFormat
	profiles []domain.TrashQualityProfile
}

// Sync fetches both guides, then applies them in one transaction, so a failed fetch changes nothing.
func (s *TrashSyncService) Sync(ctx context.Context) error {
	attempt := s.clock.Now()
	guides, err := s.fetch(ctx)
	if err == nil {
		err = s.db.Write(ctx, func(ctx context.Context) error {
			if err := s.applyGuides(ctx, guides, attempt); err != nil {
				return err
			}
			return queueRescore(ctx, s.jobs, rescoreEveryFile)
		})
	}
	return s.record(ctx, attempt, err)
}

func (s *TrashSyncService) fetch(ctx context.Context) ([]trashGuide, error) {
	guides := make([]trashGuide, 0, len(trashApps))
	for _, app := range trashApps {
		formats, err := s.guides.CustomFormats(ctx, app)
		if err != nil {
			return nil, fmt.Errorf("TRaSH %s custom formats: %w", app, err)
		}
		profiles, err := s.guides.QualityProfiles(ctx, app)
		if err != nil {
			return nil, fmt.Errorf("TRaSH %s quality profiles: %w", app, err)
		}
		guides = append(guides, trashGuide{app: app, formats: formats, profiles: profiles})
	}
	return guides, nil
}

func (s *TrashSyncService) record(ctx context.Context, attempt time.Time, syncErr error) error {
	err := s.db.Write(ctx, func(ctx context.Context) error {
		state, err := repositories.TrashSyncStateKey.Get(ctx, s.settings)
		if err != nil {
			return err
		}
		state.LastAttemptAt = &attempt
		state.LastError = ""
		if syncErr != nil {
			state.LastError = syncErr.Error()
		} else {
			state.LastSyncedAt = &attempt
		}
		return repositories.TrashSyncStateKey.Set(ctx, s.settings, state)
	})
	return errors.Join(syncErr, err)
}

// formatPool indexes the stored formats while a sync adds to it.
type formatPool struct {
	byTrashID map[string]decision.CustomFormat
	byName    map[string]decision.CustomFormat
	// resolved maps every guide trash_id to the stored format that stands for it, including a
	// same-named format from the other guide.
	resolved map[string]domain.CustomFormatID
}

func newFormatPool(formats []decision.CustomFormat) *formatPool {
	pool := &formatPool{byTrashID: map[string]decision.CustomFormat{}, byName: map[string]decision.CustomFormat{}, resolved: map[string]domain.CustomFormatID{}}
	for _, f := range formats {
		pool.add(f)
	}
	return pool
}

func (p *formatPool) add(f decision.CustomFormat) {
	p.byName[trashNameKey(f.Name)] = f
	if f.TrashID != "" {
		p.byTrashID[f.TrashID] = f
		p.resolved[f.TrashID] = f.ID
	}
}

func (s *TrashSyncService) applyGuides(ctx context.Context, guides []trashGuide, now time.Time) error {
	formats, err := s.quality.Formats(ctx)
	if err != nil {
		return err
	}
	pool := newFormatPool(formats)
	var guideProfiles []repositories.TrashGuideProfile
	for _, guide := range guides {
		for _, tf := range guide.formats {
			if err := s.syncFormat(ctx, pool, tf, now); err != nil {
				return err
			}
		}
		for _, p := range guide.profiles {
			guideProfiles = append(guideProfiles, repositories.TrashGuideProfile{App: guide.app, Profile: p, SyncedAt: now})
		}
	}
	if err := s.quality.ReplaceTrashProfiles(ctx, guideProfiles); err != nil {
		return err
	}

	ids, err := s.quality.ProfileIDs(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.syncProfileScores(ctx, id, pool, guideProfiles, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *TrashSyncService) syncFormat(ctx context.Context, pool *formatPool, tf clients.TrashCustomFormat, now time.Time) error {
	f, linked := pool.byTrashID[tf.TrashID]
	if !linked {
		named, found := pool.byName[trashNameKey(tf.Name)]
		switch {
		case found && named.TrashID != "":
			pool.resolved[tf.TrashID] = named.ID
			return nil
		case found:
			f = named
		default:
			f = decision.CustomFormat{ID: domain.NewID[domain.CustomFormatID](), Name: tf.Name}
		}
	}
	f.TrashID, f.TrashScores, f.IncludeWhenRenaming, f.Specs = tf.TrashID, tf.Scores, tf.IncludeWhenRenaming, tf.Specs
	if renamed, taken := pool.byName[trashNameKey(tf.Name)]; !taken || renamed.ID == f.ID {
		f.Name = tf.Name
	}
	if _, err := decision.CompileFormat(f); err != nil {
		slog.Warn("skipping TRaSH custom format", "trash_id", tf.TrashID, "name", tf.Name, "error", err)
		return nil
	}
	if err := s.quality.SaveFormat(ctx, f, now); err != nil {
		return err
	}
	pool.add(f)
	return nil
}

// syncProfileScores links a profile to its guide profile (by trash_id, else by name), attaches the
// formats its guide profile or preset names, and refreshes every score the user hasn't changed.
func (s *TrashSyncService) syncProfileScores(ctx context.Context, id domain.ProfileID, pool *formatPool, guideProfiles []repositories.TrashGuideProfile, now time.Time) error {
	p, err := s.quality.Profile(ctx, id)
	if err != nil {
		return err
	}
	var wanted []domain.CustomFormatID
	if guide, ok := matchGuideProfile(p, guideProfiles); ok {
		p.TrashProfileID, p.TrashScoreSet = guide.TrashID, guide.ScoreSet
		for _, trashID := range guide.Formats {
			if formatID, ok := pool.resolved[trashID]; ok {
				wanted = append(wanted, formatID)
			}
		}
	}
	if p.Preset != "" {
		for _, name := range presetFormatNames(p.Preset) {
			if f, ok := pool.byName[trashNameKey(name)]; ok && f.TrashID != "" {
				wanted = append(wanted, f.ID)
			}
		}
	}

	formats := map[domain.CustomFormatID]decision.CustomFormat{}
	for _, f := range pool.byName {
		formats[f.ID] = f
	}
	scored := map[domain.CustomFormatID]bool{}
	for i, score := range p.FormatScores {
		scored[score.Format] = true
		if trash, ok := trashScore(formats[score.Format], p.TrashScoreSet); ok && !score.UserOverride {
			p.FormatScores[i].Score = trash
		}
	}
	for _, formatID := range wanted {
		if scored[formatID] {
			continue
		}
		if trash, ok := trashScore(formats[formatID], p.TrashScoreSet); ok {
			p.FormatScores = append(p.FormatScores, domain.FormatScore{Format: formatID, Score: trash})
			scored[formatID] = true
		}
	}
	return s.quality.SaveProfile(ctx, p, now)
}

func matchGuideProfile(p domain.Profile, guideProfiles []repositories.TrashGuideProfile) (domain.TrashQualityProfile, bool) {
	for _, g := range guideProfiles {
		if p.TrashProfileID != "" && g.Profile.TrashID == p.TrashProfileID {
			return g.Profile, true
		}
	}
	if p.TrashProfileID != "" {
		return domain.TrashQualityProfile{}, false
	}
	for _, g := range guideProfiles {
		if trashNameKey(g.Profile.Name) == trashNameKey(p.Name) {
			return g.Profile, true
		}
	}
	return domain.TrashQualityProfile{}, false
}
