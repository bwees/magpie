package services

import (
	"context"
	"errors"
	"slices"
	"strings"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"
	"magpie/internal/settings"
	"magpie/internal/utils/decision"
	"magpie/internal/utils/parse"

	"github.com/dlclark/regexp2/v2"
)

// BlockTermScore is TRaSH's "never grab" score, which the block-term action gives its format.
const BlockTermScore = -10000

const (
	blockTermNamePrefix  = "Block: "
	TrashDefaultScoreSet = "default"
)

type QualityService struct{ *Base }

func NewQualityService(base *Base) *QualityService { return &QualityService{Base: base} }

// rescoreEveryFile follows a custom format change, which can change scores under every profile.
var rescoreEveryFile = RescoreFiles{}

// Qualities is Radarr's quality catalogue, which Magpie uses for movies and TV.
func (s *QualityService) Qualities() []domain.Quality {
	catalogue := parse.Qualities()
	qualities := make([]domain.Quality, 0, len(catalogue))
	for _, q := range catalogue {
		qualities = append(qualities, q.Quality(0))
	}
	return qualities
}

func (s *QualityService) Profiles(ctx context.Context) ([]domain.ProfileSummary, error) {
	return s.quality.Profiles(ctx)
}

func (s *QualityService) Profile(ctx context.Context, id domain.ProfileID) (domain.Profile, error) {
	return s.quality.Profile(ctx, id)
}

// ScoringProfile loads a profile with every custom format compiled, ready for Evaluate.
func (s *QualityService) ScoringProfile(ctx context.Context, id domain.ProfileID) (decision.ScoringProfile, error) {
	return s.quality.ScoringProfile(ctx, id)
}

func (s *QualityService) CreateProfile(ctx context.Context, p domain.Profile) (domain.Profile, error) {
	p.ID = domain.NewID[domain.ProfileID]()
	return s.writeProfile(ctx, p)
}

// UpdateProfile replaces a profile; its preset and TRaSH link stay as stored. A format score that
// differs from the format's TRaSH score is a user override, which TRaSH sync leaves alone; setting
// it back to TRaSH's value clears that.
func (s *QualityService) UpdateProfile(ctx context.Context, p domain.Profile) (domain.Profile, error) {
	err := s.db.Write(ctx, func(ctx context.Context) error {
		stored, err := repositories.LoadProfile(s.db.Conn(ctx), p.ID)
		if err != nil {
			return err
		}
		p.Preset, p.TrashProfileID, p.TrashScoreSet = stored.Preset, stored.TrashProfileID, stored.TrashScoreSet
		if err := s.saveValidProfile(ctx, &p); err != nil {
			return err
		}
		return queueRescore(ctx, s.jobs, RescoreFiles{Profile: p.ID})
	})
	if err != nil {
		return domain.Profile{}, err
	}
	return s.quality.Profile(ctx, p.ID)
}

func (s *QualityService) writeProfile(ctx context.Context, p domain.Profile) (domain.Profile, error) {
	if err := s.db.Write(ctx, func(ctx context.Context) error { return s.saveValidProfile(ctx, &p) }); err != nil {
		return domain.Profile{}, err
	}
	return s.quality.Profile(ctx, p.ID)
}

func (s *QualityService) saveValidProfile(ctx context.Context, p *domain.Profile) error {
	p.Name = strings.TrimSpace(p.Name)
	if err := validateProfile(*p); err != nil {
		return err
	}
	taken, err := repositories.ProfileNameTaken(s.db.Conn(ctx), p.Name, p.ID)
	if err != nil {
		return err
	}
	if taken {
		return domain.ErrNameTaken.With("a profile has the name %q already", p.Name)
	}
	formats, err := repositories.LoadFormats(s.db.Conn(ctx))
	if err != nil {
		return err
	}
	if err := applyOverrides(p, formatsByID(formats)); err != nil {
		return err
	}
	return repositories.SaveProfile(s.db.Conn(ctx), *p, s.clock.Now())
}

func validateProfile(p domain.Profile) error {
	invalid := domain.ErrInvalidProfile.With
	if p.Name == "" {
		return invalid("name is empty")
	}
	if len(p.Items) == 0 {
		return invalid("no qualities")
	}
	if !slices.Contains(p.PropersMode.Values(), p.PropersMode) {
		return invalid("unknown propers mode %q", p.PropersMode)
	}
	seen := map[int]bool{}
	for i, item := range p.Items {
		if item.Group == nil && len(item.Qualities) != 1 {
			return invalid("item %d: a single quality item holds exactly one quality", i)
		}
		if item.Group != nil && (strings.TrimSpace(item.Group.Name) == "" || len(item.Qualities) == 0) {
			return invalid("item %d: a group needs a name and at least one quality", i)
		}
		for _, q := range item.Qualities {
			if _, ok := parse.QualityByID(parse.QualityID(q.ID)); !ok {
				return invalid("item %d: unknown quality %d", i, q.ID)
			}
			if seen[q.ID] {
				return invalid("quality %d is listed twice", q.ID)
			}
			seen[q.ID] = true
		}
		sizes := item.Sizes
		if sizes.MinMBPerMin < 0 || sizes.MinMBPerMin > sizes.PreferredMBPerMin || sizes.PreferredMBPerMin > sizes.MaxMBPerMin {
			return invalid("item %d: sizes must be 0 ≤ min ≤ preferred ≤ max", i)
		}
	}
	if p.Cutoff < 0 || p.Cutoff >= len(p.Items) || !p.Items[p.Cutoff].Allowed {
		return invalid("the cutoff must be an allowed item")
	}
	return nil
}

func formatsByID(formats []decision.CustomFormat) map[domain.CustomFormatID]decision.CustomFormat {
	byID := make(map[domain.CustomFormatID]decision.CustomFormat, len(formats))
	for _, f := range formats {
		byID[f.ID] = f
	}
	return byID
}

// applyOverrides checks the scored formats exist and marks the scores that differ from TRaSH's.
func applyOverrides(p *domain.Profile, formats map[domain.CustomFormatID]decision.CustomFormat) error {
	seen := map[domain.CustomFormatID]bool{}
	for i, score := range p.FormatScores {
		f, ok := formats[score.Format]
		if !ok {
			return domain.ErrInvalidProfile.With("unknown custom format %q", score.Format)
		}
		if seen[score.Format] {
			return domain.ErrInvalidProfile.With("format %q is scored twice", f.Name)
		}
		seen[score.Format] = true
		trash, linked := trashScore(f, p.TrashScoreSet)
		p.FormatScores[i].Name = f.Name
		p.FormatScores[i].UserOverride = linked && score.Score != trash
	}
	return nil
}

// trashScore is a format's TRaSH score in a score set, falling back to TRaSH's default set.
func trashScore(f decision.CustomFormat, scoreSet string) (int, bool) {
	if score, ok := f.TrashScores[scoreSet]; ok && scoreSet != "" {
		return score, true
	}
	score, ok := f.TrashScores[TrashDefaultScoreSet]
	return score, ok
}

// DeleteProfile publishes ProfileDeleted, so Catalog moves the profile's titles to the default profile.
func (s *QualityService) DeleteProfile(ctx context.Context, id domain.ProfileID) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		defaultProfile, err := repositories.DefaultProfileKey.Get(ctx, s.settings)
		if err != nil {
			return err
		}
		if id == defaultProfile {
			return domain.ErrDefaultProfile
		}
		if err := repositories.DeleteProfile(s.db.Conn(ctx), id); err != nil {
			return err
		}
		if err := queueRescore(ctx, s.jobs, RescoreFiles{Profile: id}); err != nil {
			return err
		}
		return s.events.Publish(ctx, events.ProfileDeleted{Profile: id, ReplacedBy: defaultProfile})
	})
}

// CreateFromPreset builds a resolution preset and attaches the TRaSH scores of its formats that
// have been synced so far. TRaSH sync attaches the rest later.
func (s *QualityService) CreateFromPreset(ctx context.Context, preset domain.QualityPreset) (domain.Profile, error) {
	var id domain.ProfileID
	err := s.db.Write(ctx, func(ctx context.Context) error {
		p, err := s.createPreset(ctx, preset)
		id = p.ID
		return err
	})
	if err != nil {
		return domain.Profile{}, err
	}
	return s.quality.Profile(ctx, id)
}

func (s *QualityService) createPreset(ctx context.Context, preset domain.QualityPreset) (domain.Profile, error) {
	if !knownPreset(preset) {
		return domain.Profile{}, domain.ErrInvalidProfile.With("unknown preset %q", preset)
	}
	p := PresetProfile(preset)
	p.ID = domain.NewID[domain.ProfileID]()
	formats, err := repositories.LoadFormats(s.db.Conn(ctx))
	if err != nil {
		return domain.Profile{}, err
	}
	p.FormatScores = presetScores(preset, formats, p.TrashScoreSet)
	return p, s.saveValidProfile(ctx, &p)
}

// presetScores scores every synced format the preset names, at TRaSH's score.
func presetScores(preset domain.QualityPreset, formats []decision.CustomFormat, scoreSet string) []domain.FormatScore {
	wanted := map[string]bool{}
	for _, name := range presetFormatNames(preset) {
		wanted[trashNameKey(name)] = true
	}
	scores := []domain.FormatScore{}
	for _, f := range formats {
		if f.TrashID == "" || !wanted[trashNameKey(f.Name)] {
			continue
		}
		if score, ok := trashScore(f, scoreSet); ok {
			scores = append(scores, domain.FormatScore{Format: f.ID, Score: score})
		}
	}
	return scores
}

// OnStart creates the resolution presets on the first start and makes 1080p the default.
// Later starts do nothing, so presets the user deleted stay deleted.
func (s *QualityService) OnStart(ctx context.Context) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		seeded, err := repositories.PresetsSeededKey.Get(ctx, s.settings)
		if err != nil || seeded {
			return err
		}
		for _, preset := range FirstRunPresets {
			p, err := s.createPreset(ctx, preset)
			if errors.Is(err, domain.ErrNameTaken) {
				continue
			}
			if err != nil {
				return err
			}
			if preset == DefaultPreset {
				if err := repositories.DefaultProfileKey.Set(ctx, s.settings, p.ID); err != nil {
					return err
				}
			}
		}
		return repositories.PresetsSeededKey.Set(ctx, s.settings, true)
	})
}

func (s *QualityService) Formats(ctx context.Context) ([]decision.CustomFormat, error) {
	return s.quality.Formats(ctx)
}

func (s *QualityService) CreateFormat(ctx context.Context, f decision.CustomFormat) (decision.CustomFormat, error) {
	f.ID = domain.NewID[domain.CustomFormatID]()
	return s.writeFormat(ctx, f, false)
}

// UpdateFormat replaces a format's name and specs. Its TRaSH link and scores stay as stored.
func (s *QualityService) UpdateFormat(ctx context.Context, f decision.CustomFormat) (decision.CustomFormat, error) {
	stored, err := s.quality.Format(ctx, f.ID)
	if err != nil {
		return decision.CustomFormat{}, err
	}
	f.TrashID, f.TrashScores = stored.TrashID, stored.TrashScores
	return s.writeFormat(ctx, f, true)
}

// writeFormat saves a valid format, and queues a rescore of every file in the same transaction when a profile
// can already score the format.
func (s *QualityService) writeFormat(ctx context.Context, f decision.CustomFormat, rescore bool) (decision.CustomFormat, error) {
	f.Name = strings.TrimSpace(f.Name)
	if f.Name == "" {
		return decision.CustomFormat{}, decision.ErrInvalidFormat.With("name is empty")
	}
	if _, err := decision.CompileFormat(f); err != nil {
		return decision.CustomFormat{}, err
	}
	err := s.db.Write(ctx, func(ctx context.Context) error {
		taken, err := repositories.FormatNameTaken(s.db.Conn(ctx), f.Name, f.ID)
		if err != nil {
			return err
		}
		if taken {
			return domain.ErrNameTaken.With("a custom format has the name %q already", f.Name)
		}
		if err := repositories.SaveFormat(s.db.Conn(ctx), f, s.clock.Now()); err != nil || !rescore {
			return err
		}
		return queueRescore(ctx, s.jobs, rescoreEveryFile)
	})
	if err != nil {
		return decision.CustomFormat{}, err
	}
	return s.quality.Format(ctx, f.ID)
}

func (s *QualityService) DeleteFormat(ctx context.Context, id domain.CustomFormatID) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		if err := repositories.DeleteFormat(s.db.Conn(ctx), id); err != nil {
			return err
		}
		return queueRescore(ctx, s.jobs, rescoreEveryFile)
	})
}

// BlockTerm creates a format matching release names that contain term, literally and ignoring case,
// and scores it BlockTermScore in every profile.
func (s *QualityService) BlockTerm(ctx context.Context, term string) (decision.CustomFormat, error) {
	term = strings.TrimSpace(term)
	if term == "" {
		return decision.CustomFormat{}, decision.ErrInvalidFormat.With("the term is empty")
	}
	f := decision.CustomFormat{
		ID:    domain.NewID[domain.CustomFormatID](),
		Name:  blockTermNamePrefix + term,
		Specs: []domain.FormatSpec{{Kind: domain.SpecReleaseTitle, Name: term, Value: regexp2.Escape(term)}},
	}
	err := s.db.Write(ctx, func(ctx context.Context) error {
		taken, err := repositories.FormatNameTaken(s.db.Conn(ctx), f.Name, f.ID)
		if err != nil {
			return err
		}
		if taken {
			return domain.ErrNameTaken.With("%q is already blocked", term)
		}
		if err := repositories.SaveFormat(s.db.Conn(ctx), f, s.clock.Now()); err != nil {
			return err
		}
		ids, err := repositories.ProfileIDs(s.db.Conn(ctx))
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := repositories.UpsertFormatScore(s.db.Conn(ctx), models.FormatScoreRow{ProfileID: id, FormatID: f.ID, Score: BlockTermScore}); err != nil {
				return err
			}
		}
		return queueRescore(ctx, s.jobs, rescoreEveryFile)
	})
	if err != nil {
		return decision.CustomFormat{}, err
	}
	return s.quality.Format(ctx, f.ID)
}

func (s *QualityService) Settings(ctx context.Context) (QualitySettings, error) {
	var cfg QualitySettings
	var err error
	var delay, settle settings.Duration
	if cfg.DefaultProfile, err = repositories.DefaultProfileKey.Get(ctx, s.settings); err != nil {
		return cfg, err
	}
	if delay, err = repositories.DefaultDelayKey.Get(ctx, s.settings); err != nil {
		return cfg, err
	}
	if settle, err = repositories.SettleWindowKey.Get(ctx, s.settings); err != nil {
		return cfg, err
	}
	if cfg.TrashSyncEnabled, err = repositories.TrashSyncEnabledKey.Get(ctx, s.settings); err != nil {
		return cfg, err
	}
	if cfg.UpgradesEnabled, err = repositories.UpgradesEnabledKey.Get(ctx, s.settings); err != nil {
		return cfg, err
	}
	cfg.DefaultDelay, cfg.SettleWindow = delay.Std(), settle.Std()
	return cfg, nil
}

func (s *QualityService) UpdateSettings(ctx context.Context, cfg QualitySettings) (QualitySettings, error) {
	if cfg.DefaultDelay < domain.MinDefaultDelay || cfg.DefaultDelay > domain.MaxDefaultDelay {
		return QualitySettings{}, domain.ErrInvalidSettings.With("the delay must be 0-%v", domain.MaxDefaultDelay)
	}
	if cfg.SettleWindow < domain.MinSettleWindow || cfg.SettleWindow > domain.MaxSettleWindow {
		return QualitySettings{}, domain.ErrInvalidSettings.With("the settle window must be %v-%v", domain.MinSettleWindow, domain.MaxSettleWindow)
	}
	err := s.db.Write(ctx, func(ctx context.Context) error {
		found, err := repositories.ProfileExists(s.db.Conn(ctx), cfg.DefaultProfile)
		if err != nil {
			return err
		}
		if !found {
			return domain.ErrInvalidSettings.With("default profile %q doesn't exist", cfg.DefaultProfile)
		}
		return errors.Join(
			repositories.DefaultProfileKey.Set(ctx, s.settings, cfg.DefaultProfile),
			repositories.DefaultDelayKey.Set(ctx, s.settings, settings.Duration(cfg.DefaultDelay)),
			repositories.SettleWindowKey.Set(ctx, s.settings, settings.Duration(cfg.SettleWindow)),
			repositories.TrashSyncEnabledKey.Set(ctx, s.settings, cfg.TrashSyncEnabled),
			repositories.UpgradesEnabledKey.Set(ctx, s.settings, cfg.UpgradesEnabled),
		)
	})
	if err != nil {
		return QualitySettings{}, err
	}
	return s.Settings(ctx)
}
