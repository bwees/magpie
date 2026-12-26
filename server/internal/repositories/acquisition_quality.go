package repositories

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/settings"
	"magpie/internal/utils/decision"
	"magpie/internal/utils/parse"

	"github.com/bwees/gusset/apperr"
	"gorm.io/gorm"
)

// scoredFormat is a format score joined with its format's name.
type scoredFormat struct {
	FormatID     domain.CustomFormatID
	Name         string
	Score        int
	UserOverride bool
}

// QualityRepository stores qualities, profiles, custom formats and the TRaSH guide profiles.
type QualityRepository struct {
	db    *database.DB
	store *settings.Store
}

func NewQualityRepository(d *database.DB, store *settings.Store) *QualityRepository {
	return &QualityRepository{db: d, store: store}
}

func (r *QualityRepository) Profile(ctx context.Context, id domain.ProfileID) (domain.Profile, error) {
	return LoadProfile(r.db.Conn(ctx), id)
}

func (r *QualityRepository) Profiles(ctx context.Context) ([]domain.ProfileSummary, error) {
	var rows []models.ProfileRow
	if err := r.db.Conn(ctx).Order("name COLLATE NOCASE, id").Find(&rows).Error; err != nil {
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
	return loadScoringProfile(r.db.Conn(ctx), id)
}

// TitleProfile is the profile a title is searched and scored under: the default profile for a title without
// one, or whose profile is gone.
func (r *QualityRepository) TitleProfile(ctx context.Context, title domain.Title) (decision.ScoringProfile, error) {
	conn := r.db.Conn(ctx)
	if title.Profile != "" {
		profile, err := loadScoringProfile(conn, title.Profile)
		if !errors.Is(err, apperr.ErrNotFound) {
			return profile, err
		}
		slog.WarnContext(ctx, "the title's quality profile is gone; using the default profile", "title", title.ID, "profile", title.Profile)
	}
	fallback, err := DefaultProfileKey.Get(ctx, r.store)
	if err != nil {
		return decision.ScoringProfile{}, err
	}
	profile, err := loadScoringProfile(conn, fallback)
	if errors.Is(err, apperr.ErrNotFound) {
		return decision.ScoringProfile{}, domain.ErrProfileNotFound.With("The title's quality profile is gone and so is the default profile; pick a default profile in Settings → Quality")
	}
	return profile, err
}

func loadScoringProfile(conn *gorm.DB, id domain.ProfileID) (decision.ScoringProfile, error) {
	p, err := LoadProfile(conn, id)
	if err != nil {
		return decision.ScoringProfile{}, err
	}
	formats, err := LoadFormats(conn)
	if err != nil {
		return decision.ScoringProfile{}, err
	}
	compiled := make([]decision.CompiledFormat, 0, len(formats))
	for _, f := range formats {
		c, err := decision.CompileFormat(f)
		if err != nil {
			return decision.ScoringProfile{}, err
		}
		compiled = append(compiled, c)
	}
	return decision.NewScoringProfile(p, compiled), nil
}

// Formats lists every custom format ordered by name.
func (r *QualityRepository) Formats(ctx context.Context) ([]decision.CustomFormat, error) {
	return LoadFormats(r.db.Conn(ctx))
}

func (r *QualityRepository) Format(ctx context.Context, id domain.CustomFormatID) (decision.CustomFormat, error) {
	return loadFormat(r.db.Conn(ctx), id)
}

// TrashProfiles lists the guide profiles of the last TRaSH sync, by app then name.
func (r *QualityRepository) TrashProfiles(ctx context.Context) ([]TrashGuideProfile, error) {
	return loadTrashProfiles(r.db.Conn(ctx))
}

func ProfileIDs(conn *gorm.DB) ([]domain.ProfileID, error) {
	var ids []domain.ProfileID
	return ids, conn.Model(&models.ProfileRow{}).Order("id").Pluck("id", &ids).Error
}

func ProfileExists(conn *gorm.DB, id domain.ProfileID) (bool, error) {
	var found int64
	err := conn.Model(&models.ProfileRow{}).Where("id = ?", id).Count(&found).Error
	return found > 0, err
}

func ProfileNameTaken(conn *gorm.DB, name string, except domain.ProfileID) (bool, error) {
	var found int64
	err := conn.Model(&models.ProfileRow{}).Where("name = ? AND id <> ?", name, except).Count(&found).Error
	return found > 0, err
}

func FormatNameTaken(conn *gorm.DB, name string, except domain.CustomFormatID) (bool, error) {
	var found int64
	err := conn.Model(&models.CustomFormatRow{}).Where("name = ? AND id <> ?", name, except).Count(&found).Error
	return found > 0, err
}

func LoadProfile(conn *gorm.DB, id domain.ProfileID) (domain.Profile, error) {
	var rows []models.ProfileRow
	if err := conn.Where("id = ?", id).Limit(1).Find(&rows).Error; err != nil {
		return domain.Profile{}, err
	}
	if len(rows) == 0 {
		return domain.Profile{}, domain.ErrProfileNotFound
	}
	row := rows[0]

	var items []models.ProfileItemRow
	if err := conn.Where("profile_id = ?", id).Order("position").Find(&items).Error; err != nil {
		return domain.Profile{}, err
	}
	var groups []models.QualityGroupRow
	if err := conn.Where("profile_id = ?", id).Find(&groups).Error; err != nil {
		return domain.Profile{}, err
	}
	var scores []scoredFormat
	err := conn.Table("acquisition_profile_format_scores AS s").
		Select("s.format_id, f.name, s.score, s.user_override").
		Joins("JOIN acquisition_custom_formats AS f ON f.id = s.format_id").
		Where("s.profile_id = ?", id).
		Order("f.name COLLATE NOCASE, f.id").
		Find(&scores).Error
	if err != nil {
		return domain.Profile{}, err
	}
	return profileFromRows(row, items, groups, scores)
}

func profileFromRows(row models.ProfileRow, items []models.ProfileItemRow, groups []models.QualityGroupRow, scores []scoredFormat) (domain.Profile, error) {
	groupsByID := make(map[int]models.QualityGroupRow, len(groups))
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
		FormatScores:          make([]domain.FormatScore, 0, len(scores)),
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
			ids = g.QualityIDs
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
	for _, s := range scores {
		p.FormatScores = append(p.FormatScores, domain.FormatScore{Format: s.FormatID, Name: s.Name, Score: s.Score, UserOverride: s.UserOverride})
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
func SaveProfile(tx *gorm.DB, p domain.Profile, now time.Time) error {
	createdAt := now
	var existing []models.ProfileRow
	if err := tx.Where("id = ?", p.ID).Limit(1).Find(&existing).Error; err != nil {
		return err
	}
	if len(existing) > 0 {
		createdAt = existing[0].CreatedAt
	}
	if err := tx.Where("id = ?", p.ID).Delete(&models.ProfileRow{}).Error; err != nil {
		return err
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

	var groups []models.QualityGroupRow
	items := make([]models.ProfileItemRow, 0, len(p.Items))
	nextGroupID := domain.FirstGroupID
	for position, item := range p.Items {
		itemRow := models.ProfileItemRow{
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
			groups = append(groups, models.QualityGroupRow{ProfileID: p.ID, ID: groupID, Name: item.Group.Name, QualityIDs: ids})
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

	if err := tx.Create(&row).Error; err != nil {
		return err
	}
	if len(groups) > 0 {
		if err := tx.Create(&groups).Error; err != nil {
			return err
		}
	}
	if len(items) > 0 {
		if err := tx.Create(&items).Error; err != nil {
			return err
		}
	}
	scores := make([]models.FormatScoreRow, 0, len(p.FormatScores))
	for _, s := range p.FormatScores {
		scores = append(scores, models.FormatScoreRow{ProfileID: p.ID, FormatID: s.Format, Score: s.Score, UserOverride: s.UserOverride})
	}
	if len(scores) > 0 {
		return tx.Create(&scores).Error
	}
	return nil
}

func DeleteProfile(tx *gorm.DB, id domain.ProfileID) error {
	result := tx.Where("id = ?", id).Delete(&models.ProfileRow{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return domain.ErrProfileNotFound
	}
	return nil
}

// UpsertFormatScore sets one profile's score for one format.
func UpsertFormatScore(tx *gorm.DB, s models.FormatScoreRow) error {
	return tx.Save(&s).Error
}

func LoadFormats(conn *gorm.DB) ([]decision.CustomFormat, error) {
	var rows []models.CustomFormatRow
	if err := conn.Order("name COLLATE NOCASE, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	formats := make([]decision.CustomFormat, 0, len(rows))
	for _, row := range rows {
		formats = append(formats, formatFromRow(row))
	}
	return formats, nil
}

func loadFormat(conn *gorm.DB, id domain.CustomFormatID) (decision.CustomFormat, error) {
	var rows []models.CustomFormatRow
	if err := conn.Where("id = ?", id).Limit(1).Find(&rows).Error; err != nil {
		return decision.CustomFormat{}, err
	}
	if len(rows) == 0 {
		return decision.CustomFormat{}, decision.ErrFormatNotFound
	}
	return formatFromRow(rows[0]), nil
}

func formatFromRow(row models.CustomFormatRow) decision.CustomFormat {
	return decision.CustomFormat{
		ID:                  row.ID,
		Name:                row.Name,
		TrashID:             deref(row.TrashID),
		TrashScores:         row.TrashScores,
		IncludeWhenRenaming: row.IncludeWhenRenaming,
		Specs:               row.Specs,
	}
}

// SaveFormat inserts or updates a format, keeping its creation time.
func SaveFormat(tx *gorm.DB, f decision.CustomFormat, now time.Time) error {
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
		TrashScores:         trashScores,
		IncludeWhenRenaming: f.IncludeWhenRenaming,
		Specs:               specs,
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	result := tx.Model(&models.CustomFormatRow{}).Where("id = ?", f.ID).
		Select("name", "trash_id", "trash_scores", "include_when_renaming", "specs", "updated_at").
		Updates(&row)
	if result.Error != nil || result.RowsAffected > 0 {
		return result.Error
	}
	return tx.Create(&row).Error
}

func DeleteFormat(tx *gorm.DB, id domain.CustomFormatID) error {
	result := tx.Where("id = ?", id).Delete(&models.CustomFormatRow{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return decision.ErrFormatNotFound
	}
	return nil
}

// TrashGuideProfile is a TRaSH guide profile as of the last sync.
type TrashGuideProfile struct {
	App      domain.TrashApp
	Profile  domain.TrashQualityProfile
	SyncedAt time.Time
}

func loadTrashProfiles(conn *gorm.DB) ([]TrashGuideProfile, error) {
	var rows []models.TrashProfileRow
	if err := conn.Order("app, name COLLATE NOCASE").Find(&rows).Error; err != nil {
		return nil, err
	}
	profiles := make([]TrashGuideProfile, 0, len(rows))
	for _, row := range rows {
		profiles = append(profiles, TrashGuideProfile{App: row.App, Profile: row.Profile, SyncedAt: row.SyncedAt})
	}
	return profiles, nil
}

func ReplaceTrashProfiles(tx *gorm.DB, profiles []TrashGuideProfile) error {
	if err := tx.Where("1 = 1").Delete(&models.TrashProfileRow{}).Error; err != nil {
		return err
	}
	rows := make([]models.TrashProfileRow, 0, len(profiles))
	seen := map[string]bool{}
	for _, p := range profiles {
		if seen[p.Profile.TrashID] {
			continue
		}
		seen[p.Profile.TrashID] = true
		rows = append(rows, models.TrashProfileRow{TrashID: p.Profile.TrashID, App: p.App, Name: p.Profile.Name, Profile: p.Profile, SyncedAt: p.SyncedAt})
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.Create(&rows).Error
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
