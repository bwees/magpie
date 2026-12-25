package services

import (
	"context"
	"fmt"
	"strings"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/repositories"
	"magpie/internal/settings"
	"magpie/internal/utils/decision"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	importSourceFormat    domain.ImportSourceKind = "CUSTOM_FORMAT"
	importSourceProfile   domain.ImportSourceKind = "QUALITY_PROFILE"
	importSourceBlocklist domain.ImportSourceKind = "BLOCKLIST"
)

// QualityImportService is the migration's way into the profiles, the formats and the blocklist. Every call is one
// transaction and idempotent on the source keys. A format or profile whose name is already stored is merged into it:
// the stored one is kept, so a TRaSH-synced format stays TRaSH's.
type QualityImportService struct{ *Base }

func NewQualityImportService(base *Base) *QualityImportService {
	return &QualityImportService{Base: base}
}

func (i *QualityImportService) ImportCustomFormats(ctx context.Context, in []domain.ImportCustomFormat) (map[domain.SourceKey]domain.CustomFormatID, error) {
	out := map[domain.SourceKey]domain.CustomFormatID{}
	err := i.db.Write(ctx, func(ctx context.Context) error {
		formats, err := repositories.LoadFormats(i.db.Conn(ctx))
		if err != nil {
			return err
		}
		byName := map[string]domain.CustomFormatID{}
		for _, f := range formats {
			byName[nameKey(f.Name)] = f.ID
		}
		for _, imported := range in {
			id, err := importedTarget(i.db.Conn(ctx), imported.Source, importSourceFormat)
			if err != nil {
				return err
			}
			if id == "" {
				if id, err = i.importFormat(ctx, imported, byName); err != nil {
					return err
				}
			}
			out[imported.Source] = domain.CustomFormatID(id)
		}
		return nil
	})
	return out, err
}

func (i *QualityImportService) importFormat(ctx context.Context, in domain.ImportCustomFormat, byName map[string]domain.CustomFormatID) (string, error) {
	name := strings.TrimSpace(in.Name)
	id, merged := byName[nameKey(name)]
	if !merged {
		f := decision.CustomFormat{ID: domain.NewID[domain.CustomFormatID](), Name: name, IncludeWhenRenaming: in.IncludeWhenRenaming, Specs: in.Specs}
		if _, err := decision.CompileFormat(f); err != nil {
			return "", err
		}
		if err := repositories.SaveFormat(i.db.Conn(ctx), f, i.clock.Now()); err != nil {
			return "", err
		}
		id = f.ID
		byName[nameKey(name)] = id
	}
	return string(id), saveImportSource(i.db.Conn(ctx), in.Source, importSourceFormat, string(id))
}

func (i *QualityImportService) ImportQualityProfiles(ctx context.Context, in []domain.ImportQualityProfile) (map[domain.SourceKey]domain.ProfileID, error) {
	out := map[domain.SourceKey]domain.ProfileID{}
	err := i.db.Write(ctx, func(ctx context.Context) error {
		for _, imported := range in {
			id, err := importedTarget(i.db.Conn(ctx), imported.Source, importSourceProfile)
			if err != nil {
				return err
			}
			if id == "" {
				if id, err = i.importProfile(ctx, imported); err != nil {
					return err
				}
			}
			out[imported.Source] = domain.ProfileID(id)
		}
		return nil
	})
	return out, err
}

func (i *QualityImportService) importProfile(ctx context.Context, in domain.ImportQualityProfile) (string, error) {
	name := strings.TrimSpace(in.Name)
	var named []models.ProfileRow
	if err := i.db.Conn(ctx).Where("name = ?", name).Limit(1).Find(&named).Error; err != nil {
		return "", err
	}
	if len(named) > 0 {
		id := string(named[0].ID)
		return id, saveImportSource(i.db.Conn(ctx), in.Source, importSourceProfile, id)
	}
	p := domain.Profile{
		ID:                    domain.NewID[domain.ProfileID](),
		Name:                  name,
		UpgradeAllowed:        in.UpgradeAllowed,
		Cutoff:                in.Cutoff,
		MinFormatScore:        in.MinFormatScore,
		CutoffFormatScore:     in.CutoffFormatScore,
		MinUpgradeFormatScore: in.MinUpgradeFormatScore,
		PropersMode:           domain.PropersPreferAndUpgrade,
		Items:                 make([]domain.ProfileItem, 0, len(in.Items)),
		FormatScores:          make([]domain.FormatScore, 0, len(in.FormatScores)),
	}
	for _, item := range in.Items {
		profileItem := domain.ProfileItem{Qualities: item.Qualities, Allowed: item.Allowed, Sizes: item.Sizes}
		if item.Group != "" {
			profileItem.Group = &domain.QualityGroup{Name: item.Group}
		}
		p.Items = append(p.Items, profileItem)
	}
	for format, score := range in.FormatScores {
		p.FormatScores = append(p.FormatScores, domain.FormatScore{Format: format, Score: score})
	}
	if err := validateProfile(p); err != nil {
		return "", fmt.Errorf("profile %q: %w", name, err)
	}
	formats, err := repositories.LoadFormats(i.db.Conn(ctx))
	if err != nil {
		return "", err
	}
	if err := applyOverrides(&p, formatsByID(formats)); err != nil {
		return "", fmt.Errorf("profile %q: %w", name, err)
	}
	if err := repositories.SaveProfile(i.db.Conn(ctx), p, i.clock.Now()); err != nil {
		return "", err
	}
	return string(p.ID), saveImportSource(i.db.Conn(ctx), in.Source, importSourceProfile, string(p.ID))
}

// ImportDelayProfiles sets the default delay to the shortest untagged delay. Magpie has no tag-scoped
// delays, so tagged profiles change nothing.
func (i *QualityImportService) ImportDelayProfiles(ctx context.Context, in []domain.ImportDelayProfile) error {
	var shortest *time.Duration
	for _, p := range in {
		if len(p.Tags) == 0 && (shortest == nil || p.Delay < *shortest) {
			delay := min(max(p.Delay, domain.MinDefaultDelay), domain.MaxDefaultDelay)
			shortest = &delay
		}
	}
	if shortest == nil {
		return nil
	}
	return i.db.Write(ctx, func(ctx context.Context) error {
		return repositories.DefaultDelayKey.Set(ctx, i.settings, settings.Duration(*shortest))
	})
}

// ImportBlocklist stores each row once as a permanent MIGRATED entry.
func (i *QualityImportService) ImportBlocklist(ctx context.Context, in []domain.ImportBlockedRelease) error {
	return i.db.Write(ctx, func(ctx context.Context) error {
		for _, row := range in {
			id, err := importedTarget(i.db.Conn(ctx), row.Source, importSourceBlocklist)
			if err != nil {
				return err
			}
			if id != "" {
				continue
			}
			entry, err := repositories.InsertBlocklistEntry(i.db.Conn(ctx), domain.BlocklistEntry{
				Title: row.Title, InfoHash: strings.ToLower(row.InfoHash), ReleaseName: row.ReleaseName,
				Indexer: row.Indexer, Reason: domain.BlocklistMigrated, At: row.At.UTC(),
			})
			if err != nil {
				return err
			}
			if err := saveImportSource(i.db.Conn(ctx), row.Source, importSourceBlocklist, entry.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

func nameKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// importedTarget is what a source was imported as, or "" when it wasn't.
func importedTarget(tx *gorm.DB, source domain.SourceKey, kind domain.ImportSourceKind) (string, error) {
	var rows []models.AcquisitionImportSourceRow
	err := tx.Where("source_key = ? AND kind = ?", source, kind).Limit(1).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return "", err
	}
	return rows[0].TargetID, nil
}

func saveImportSource(tx *gorm.DB, source domain.SourceKey, kind domain.ImportSourceKind, target string) error {
	row := models.AcquisitionImportSourceRow{SourceKey: source, Kind: kind, TargetID: target}
	return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}
