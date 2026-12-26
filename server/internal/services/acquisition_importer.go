package services

import (
	"context"
	"fmt"
	"strings"
	"time"

	"magpie/internal/domain"
	"magpie/internal/repositories"
	"magpie/internal/settings"
	"magpie/internal/utils/decision"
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
		formats, err := i.quality.Formats(ctx)
		if err != nil {
			return err
		}
		byName := map[string]domain.CustomFormatID{}
		for _, f := range formats {
			byName[nameKey(f.Name)] = f.ID
		}
		for _, imported := range in {
			id, err := i.acquisition.ImportedTarget(ctx, imported.Source, importSourceFormat)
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
		if err := i.quality.SaveFormat(ctx, f, i.clock.Now()); err != nil {
			return "", err
		}
		id = f.ID
		byName[nameKey(name)] = id
	}
	return string(id), i.acquisition.SaveImportSource(ctx, in.Source, importSourceFormat, string(id))
}

func (i *QualityImportService) ImportQualityProfiles(ctx context.Context, in []domain.ImportQualityProfile) (map[domain.SourceKey]domain.ProfileID, error) {
	out := map[domain.SourceKey]domain.ProfileID{}
	err := i.db.Write(ctx, func(ctx context.Context) error {
		for _, imported := range in {
			id, err := i.acquisition.ImportedTarget(ctx, imported.Source, importSourceProfile)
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
	stored, err := i.quality.ProfileNamed(ctx, name)
	if err != nil {
		return "", err
	}
	if stored != "" {
		return string(stored), i.acquisition.SaveImportSource(ctx, in.Source, importSourceProfile, string(stored))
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
	formats, err := i.quality.Formats(ctx)
	if err != nil {
		return "", err
	}
	if err := applyOverrides(&p, formatsByID(formats)); err != nil {
		return "", fmt.Errorf("profile %q: %w", name, err)
	}
	if err := i.quality.SaveProfile(ctx, p, i.clock.Now()); err != nil {
		return "", err
	}
	return string(p.ID), i.acquisition.SaveImportSource(ctx, in.Source, importSourceProfile, string(p.ID))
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
			id, err := i.acquisition.ImportedTarget(ctx, row.Source, importSourceBlocklist)
			if err != nil {
				return err
			}
			if id != "" {
				continue
			}
			entry, err := i.acquisition.AddToBlocklist(ctx, domain.BlocklistEntry{
				Title: row.Title, InfoHash: strings.ToLower(row.InfoHash), ReleaseName: row.ReleaseName,
				Indexer: row.Indexer, Reason: domain.BlocklistMigrated, At: row.At.UTC(),
			})
			if err != nil {
				return err
			}
			if err := i.acquisition.SaveImportSource(ctx, row.Source, importSourceBlocklist, entry.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

func nameKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
