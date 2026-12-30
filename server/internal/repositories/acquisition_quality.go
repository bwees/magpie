package repositories

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"sync"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/settings"
	"magpie/internal/utils/decision"
	"magpie/internal/utils/parse"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

// QualityRepository stores qualities, profiles, custom formats and the TRaSH guide profiles.
type QualityRepository struct {
	db    *database.DB
	store *settings.Store

	mu       sync.Mutex
	compiled []decision.CompiledFormat
}

func NewQualityRepository(d *database.DB, store *settings.Store) *QualityRepository {
	return &QualityRepository{db: d, store: store}
}

func (r *QualityRepository) Profile(ctx context.Context, id domain.ProfileID) (domain.Profile, error) {
	tables := database.Tables(ctx, r.db)
	row, err := one(tables.Profiles.Find(ctx, id))
	if errors.Is(err, apperr.ErrNotFound) {
		return domain.Profile{}, domain.ErrProfileNotFound
	}
	if err != nil {
		return domain.Profile{}, err
	}
	items, err := tables.ProfileItems.Where(ant.Eq(&models.ProfileItems.ProfileID, id)).OrderBy(&models.ProfileItems.Position).All(ctx)
	if err != nil {
		return domain.Profile{}, err
	}
	groups, err := tables.QualityGroups.Where(ant.Eq(&models.QualityGroups.ProfileID, id)).All(ctx)
	if err != nil {
		return domain.Profile{}, err
	}
	scores, err := tables.FormatScores.JoinOn[models.CustomFormatRow](ant.EqCol(&models.CustomFormats.ID, &models.FormatScores.FormatID)).
		Where(ant.Eq(&models.FormatScores.ProfileID, id)).
		Order(ant.Col(&models.CustomFormats.Name).Asc(), ant.Col(&models.CustomFormats.ID).Asc()).
		Select(func(s *models.FormatScoreRow, f *models.CustomFormatRow) domain.FormatScore {
			return domain.FormatScore{Format: s.FormatID, Name: f.Name, Score: s.Score, UserOverride: s.UserOverride}
		}).All(ctx)
	if err != nil {
		return domain.Profile{}, err
	}
	return profileFromRows(row, items, groups, scores)
}

func (r *QualityRepository) Profiles(ctx context.Context) ([]domain.ProfileSummary, error) {
	rows, err := database.Tables(ctx, r.db).Profiles.OrderBy(&models.Profiles.Name).ThenBy(&models.Profiles.ID).All(ctx)
	if err != nil {
		return nil, err
	}
	summaries := make([]domain.ProfileSummary, 0, len(rows))
	for _, row := range rows {
		summaries = append(summaries, domain.ProfileSummary{
			ID:             row.ID,
			Name:           row.Name,
			UpgradeAllowed: row.UpgradeAllowed,
			Preset:         deref(row.Preset),
			TrashProfileID: deref(row.TrashProfileID),
		})
	}
	return summaries, nil
}

func (r *QualityRepository) DefaultProfile(ctx context.Context) (domain.ProfileID, error) {
	return DefaultProfileKey.Get(ctx, r.store)
}

// ScoringProfile loads a profile with every custom format compiled, ready for Evaluate.
func (r *QualityRepository) ScoringProfile(ctx context.Context, id domain.ProfileID) (decision.ScoringProfile, error) {
	p, err := r.Profile(ctx, id)
	if err != nil {
		return decision.ScoringProfile{}, err
	}
	compiled, err := r.compiledFormats(ctx)
	if err != nil {
		return decision.ScoringProfile{}, err
	}
	return decision.NewScoringProfile(p, compiled), nil
}

// compiledFormats compiles the formats only after a change. The TRaSH formats take 7 MB compiled, and each
// search keeps its profile until it expires, so the profiles must share them.
func (r *QualityRepository) compiledFormats(ctx context.Context) ([]decision.CompiledFormat, error) {
	formats, err := r.Formats(ctx)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	unchanged := func(c decision.CompiledFormat, f decision.CustomFormat) bool { return reflect.DeepEqual(c.Format, f) }
	if slices.EqualFunc(r.compiled, formats, unchanged) {
		return r.compiled, nil
	}
	compiled := make([]decision.CompiledFormat, 0, len(formats))
	for _, f := range formats {
		c, err := decision.CompileFormat(f)
		if err != nil {
			return nil, err
		}
		compiled = append(compiled, c)
	}
	r.compiled = compiled
	return compiled, nil
}

// TitleProfile is the profile a title is searched and scored under: the default profile for a title without
// one, or whose profile is gone.
func (r *QualityRepository) TitleProfile(ctx context.Context, title domain.Title) (decision.ScoringProfile, error) {
	if title.Profile != "" {
		profile, err := r.ScoringProfile(ctx, title.Profile)
		if !errors.Is(err, apperr.ErrNotFound) {
			return profile, err
		}
		slog.WarnContext(ctx, "the title's quality profile is gone; using the default profile", "title", title.ID, "profile", title.Profile)
	}
	fallback, err := DefaultProfileKey.Get(ctx, r.store)
	if err != nil {
		return decision.ScoringProfile{}, err
	}
	profile, err := r.ScoringProfile(ctx, fallback)
	if errors.Is(err, apperr.ErrNotFound) {
		return decision.ScoringProfile{}, domain.ErrProfileNotFound.With("The title's quality profile is gone and so is the default profile; pick a default profile in Settings → Quality")
	}
	return profile, err
}

// Formats lists every custom format ordered by name.
func (r *QualityRepository) Formats(ctx context.Context) ([]decision.CustomFormat, error) {
	rows, err := database.Tables(ctx, r.db).CustomFormats.OrderBy(&models.CustomFormats.Name).ThenBy(&models.CustomFormats.ID).All(ctx)
	if err != nil {
		return nil, err
	}
	formats := make([]decision.CustomFormat, 0, len(rows))
	for _, row := range rows {
		formats = append(formats, formatFromRow(*row))
	}
	return formats, nil
}

func (r *QualityRepository) Format(ctx context.Context, id domain.CustomFormatID) (decision.CustomFormat, error) {
	row, err := one(database.Tables(ctx, r.db).CustomFormats.Find(ctx, id))
	if errors.Is(err, apperr.ErrNotFound) {
		return decision.CustomFormat{}, decision.ErrFormatNotFound
	}
	return formatFromRow(row), err
}

func (r *QualityRepository) ProfileIDs(ctx context.Context) ([]domain.ProfileID, error) {
	return ant.Pluck(ctx, database.Tables(ctx, r.db).Profiles.OrderBy(&models.Profiles.ID), &models.Profiles.ID)
}

func (r *QualityRepository) ProfileExists(ctx context.Context, id domain.ProfileID) (bool, error) {
	return database.Tables(ctx, r.db).Profiles.Where(ant.Eq(&models.Profiles.ID, id)).Exists(ctx)
}

// ProfileNamed returns the profile with the name, or "" when there is none. It ignores case, as the name column does.
func (r *QualityRepository) ProfileNamed(ctx context.Context, name string) (domain.ProfileID, error) {
	row, err := one(database.Tables(ctx, r.db).Profiles.Where(ant.Eq(&models.Profiles.Name, name)).First(ctx))
	if errors.Is(err, apperr.ErrNotFound) {
		return "", nil
	}
	return row.ID, err
}

func (r *QualityRepository) FormatNameTaken(ctx context.Context, name string, except domain.CustomFormatID) (bool, error) {
	return database.Tables(ctx, r.db).CustomFormats.Where(ant.Eq(&models.CustomFormats.Name, name), ant.Ne(&models.CustomFormats.ID, except)).Exists(ctx)
}

func profileFromRows(row models.ProfileRow, items []*models.ProfileItemRow, groups []*models.QualityGroupRow, scores []domain.FormatScore) (domain.Profile, error) {
	groupsByID := make(map[int]*models.QualityGroupRow, len(groups))
	for _, g := range groups {
		groupsByID[g.ID] = g
	}

	p := domain.Profile{
		ID:                    row.ID,
		Name:                  row.Name,
		UpgradeAllowed:        row.UpgradeAllowed,
		Preset:                deref(row.Preset),
		Items:                 make([]domain.ProfileItem, 0, len(items)),
		MinFormatScore:        row.MinFormatScore,
		CutoffFormatScore:     row.CutoffFormatScore,
		MinUpgradeFormatScore: row.MinUpgradeFormatScore,
		PropersMode:           row.PropersMode,
		FormatScores:          scores,
		TrashProfileID:        deref(row.TrashProfileID),
		TrashScoreSet:         deref(row.TrashScoreSet),
	}
	for index, item := range items {
		profileItem := domain.ProfileItem{
			Allowed: item.Allowed,
			Sizes:   domain.SizeLimits{MinMBPerMin: item.MinMBPerMin, PreferredMBPerMin: item.PreferredMBPerMin, MaxMBPerMin: item.MaxMBPerMin},
		}
		var ids []int
		if item.GroupID != nil {
			g, ok := groupsByID[*item.GroupID]
			if !ok {
				return domain.Profile{}, fmt.Errorf("profile %s: item %d names missing group %d", row.ID, item.Position, *item.GroupID)
			}
			profileItem.Group = &domain.QualityGroup{ID: g.ID, Name: g.Name}
			ids = g.QualityIDs.V
			if g.ID == row.CutoffItemID {
				p.Cutoff = index
			}
		} else if item.QualityID != nil {
			ids = []int{*item.QualityID}
			if *item.QualityID == row.CutoffItemID {
				p.Cutoff = index
			}
		}
		for _, id := range ids {
			q, err := catalogueQuality(id)
			if err != nil {
				return domain.Profile{}, err
			}
			profileItem.Qualities = append(profileItem.Qualities, q)
		}
		p.Items = append(p.Items, profileItem)
	}
	return p, nil
}

func catalogueQuality(id int) (domain.Quality, error) {
	d, ok := parse.QualityByID(parse.QualityID(id))
	if !ok {
		return domain.Quality{}, fmt.Errorf("unknown quality %d", id)
	}
	return d.Quality(0), nil
}

// SaveProfile inserts or replaces a profile with its items, groups and format scores.
// Group IDs are numbered from 1000 in item order.
func (r *QualityRepository) SaveProfile(ctx context.Context, p domain.Profile, now time.Time) error {
	tables := database.Tables(ctx, r.db)
	createdAt := now
	replaced, err := tables.Profiles.Where(ant.Eq(&models.Profiles.ID, p.ID)).DeleteReturning(ctx)
	if err != nil {
		return err
	}
	if len(replaced) > 0 {
		createdAt = replaced[0].CreatedAt
	}
	row := models.ProfileRow{
		ID:                    p.ID,
		Name:                  p.Name,
		UpgradeAllowed:        p.UpgradeAllowed,
		MinFormatScore:        p.MinFormatScore,
		CutoffFormatScore:     p.CutoffFormatScore,
		MinUpgradeFormatScore: p.MinUpgradeFormatScore,
		PropersMode:           p.PropersMode,
		Preset:                nonZero(p.Preset),
		TrashProfileID:        nonZero(p.TrashProfileID),
		TrashScoreSet:         nonZero(p.TrashScoreSet),
		CreatedAt:             createdAt,
		UpdatedAt:             now,
	}

	var groups []*models.QualityGroupRow
	items := make([]*models.ProfileItemRow, 0, len(p.Items))
	nextGroupID := domain.FirstGroupID
	for position, item := range p.Items {
		itemRow := &models.ProfileItemRow{
			ProfileID:         p.ID,
			Position:          position,
			Allowed:           item.Allowed,
			MinMBPerMin:       item.Sizes.MinMBPerMin,
			PreferredMBPerMin: item.Sizes.PreferredMBPerMin,
			MaxMBPerMin:       item.Sizes.MaxMBPerMin,
		}
		itemID := 0
		if item.Group != nil {
			ids := make([]int, 0, len(item.Qualities))
			for _, q := range item.Qualities {
				ids = append(ids, q.ID)
			}
			groupID := nextGroupID
			nextGroupID++
			groups = append(groups, &models.QualityGroupRow{ProfileID: p.ID, ID: groupID, Name: item.Group.Name, QualityIDs: ant.JSON[[]int]{V: ids}})
			itemRow.GroupID = &groupID
			itemID = groupID
		} else {
			qualityID := item.Qualities[0].ID
			itemRow.QualityID = &qualityID
			itemID = qualityID
		}
		if position == p.Cutoff {
			row.CutoffItemID = itemID
		}
		items = append(items, itemRow)
	}

	if err := tables.Profiles.Insert(ctx, &row); err != nil {
		return err
	}
	if _, err := tables.QualityGroups.InsertMany(ctx, groups); err != nil {
		return err
	}
	if _, err := tables.ProfileItems.InsertMany(ctx, items); err != nil {
		return err
	}
	scores := make([]*models.FormatScoreRow, 0, len(p.FormatScores))
	for _, s := range p.FormatScores {
		scores = append(scores, &models.FormatScoreRow{ProfileID: p.ID, FormatID: s.Format, Score: s.Score, UserOverride: s.UserOverride})
	}
	return only(tables.FormatScores.InsertMany(ctx, scores))
}

func (r *QualityRepository) DeleteProfile(ctx context.Context, id domain.ProfileID) error {
	deleted, err := database.Tables(ctx, r.db).Profiles.Where(ant.Eq(&models.Profiles.ID, id)).Delete(ctx)
	if err == nil && deleted == 0 {
		return domain.ErrProfileNotFound
	}
	return err
}

// ScoreInEveryProfile gives a format that no profile scores yet the same score in every profile.
func (r *QualityRepository) ScoreInEveryProfile(ctx context.Context, format domain.CustomFormatID, score int) error {
	profiles, err := r.ProfileIDs(ctx)
	if err != nil {
		return err
	}
	scores := make([]*models.FormatScoreRow, 0, len(profiles))
	for _, id := range profiles {
		scores = append(scores, &models.FormatScoreRow{ProfileID: id, FormatID: format, Score: score})
	}
	return only(database.Tables(ctx, r.db).FormatScores.InsertMany(ctx, scores))
}

func formatFromRow(row models.CustomFormatRow) decision.CustomFormat {
	return decision.CustomFormat{
		ID:                  row.ID,
		Name:                row.Name,
		TrashID:             deref(row.TrashID),
		TrashScores:         row.TrashScores.V,
		IncludeWhenRenaming: row.IncludeWhenRenaming,
		Specs:               row.Specs.V,
	}
}

// SaveFormat inserts or updates a format, keeping its creation time.
func (r *QualityRepository) SaveFormat(ctx context.Context, f decision.CustomFormat, now time.Time) error {
	trashScores := f.TrashScores
	if trashScores == nil {
		trashScores = map[string]int{}
	}
	specs := f.Specs
	if specs == nil {
		specs = []domain.FormatSpec{}
	}
	row := models.CustomFormatRow{
		ID:                  f.ID,
		Name:                f.Name,
		TrashID:             nonZero(f.TrashID),
		TrashScores:         ant.JSON[map[string]int]{V: trashScores},
		IncludeWhenRenaming: f.IncludeWhenRenaming,
		Specs:               ant.JSON[[]domain.FormatSpec]{V: specs},
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	return only(database.Tables(ctx, r.db).CustomFormats.Upsert(ctx, &row, ant.OnConflict(&models.CustomFormats.ID).DoUpdate(
		ant.F(&models.CustomFormats.Name), ant.F(&models.CustomFormats.TrashID), ant.F(&models.CustomFormats.TrashScores),
		ant.F(&models.CustomFormats.IncludeWhenRenaming), ant.F(&models.CustomFormats.Specs), ant.F(&models.CustomFormats.UpdatedAt),
	)))
}

func (r *QualityRepository) DeleteFormat(ctx context.Context, id domain.CustomFormatID) error {
	deleted, err := database.Tables(ctx, r.db).CustomFormats.Where(ant.Eq(&models.CustomFormats.ID, id)).Delete(ctx)
	if err == nil && deleted == 0 {
		return decision.ErrFormatNotFound
	}
	return err
}

// TrashGuideProfile is a TRaSH guide profile as of the last sync.
type TrashGuideProfile struct {
	App      domain.TrashApp
	Profile  domain.TrashQualityProfile
	SyncedAt time.Time
}

// TrashProfiles lists the guide profiles of the last TRaSH sync, by app then name.
func (r *QualityRepository) TrashProfiles(ctx context.Context) ([]TrashGuideProfile, error) {
	rows, err := database.Tables(ctx, r.db).TrashProfiles.Order(ant.Col(&models.TrashProfiles.App).Asc(), ant.Collate(&models.TrashProfiles.Name, ignoreCase).Asc()).All(ctx)
	if err != nil {
		return nil, err
	}
	profiles := make([]TrashGuideProfile, 0, len(rows))
	for _, row := range rows {
		profiles = append(profiles, TrashGuideProfile{App: row.App, Profile: row.Profile.V, SyncedAt: row.SyncedAt})
	}
	return profiles, nil
}

func (r *QualityRepository) ReplaceTrashProfiles(ctx context.Context, profiles []TrashGuideProfile) error {
	table := &database.Tables(ctx, r.db).TrashProfiles
	if _, err := table.AllRows().Delete(ctx); err != nil {
		return err
	}
	rows := make([]*models.TrashProfileRow, 0, len(profiles))
	seen := map[string]bool{}
	for _, p := range profiles {
		if seen[p.Profile.TrashID] {
			continue
		}
		seen[p.Profile.TrashID] = true
		rows = append(rows, &models.TrashProfileRow{TrashID: p.Profile.TrashID, App: p.App, Name: p.Profile.Name, Profile: ant.JSON[domain.TrashQualityProfile]{V: p.Profile}, SyncedAt: p.SyncedAt})
	}
	return only(table.InsertMany(ctx, rows))
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func nonZero[T comparable](v T) *T {
	var zero T
	if v == zero {
		return nil
	}
	return &v
}
