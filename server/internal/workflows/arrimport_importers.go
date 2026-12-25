package workflows

import (
	"context"

	"magpie/internal/domain"
)

// QualityImporter is the migration entrypoint (platform migration job only). Each call is idempotent on the
// source keys and runs in one Acquisition transaction. Spec: docs/spec/11-migration.md.
type QualityImporter interface {
	// ImportCustomFormats runs first, since profiles reference formats. Same name and same specs → one format.
	ImportCustomFormats(ctx context.Context, in []domain.ImportCustomFormat) (map[domain.SourceKey]domain.CustomFormatID, error)
	// ImportQualityProfiles adds profiles to the one pool shared by movies and TV.
	ImportQualityProfiles(ctx context.Context, in []domain.ImportQualityProfile) (map[domain.SourceKey]domain.ProfileID, error)
	ImportDelayProfiles(ctx context.Context, in []domain.ImportDelayProfile) error
	// ImportBlocklist stores rows as permanent MIGRATED entries. Rows without a hash match by title + indexer.
	ImportBlocklist(ctx context.Context, in []domain.ImportBlockedRelease) error
}

// TimelineImporter is the migration entrypoint (platform migration job only). Idempotent on Source.
// Rows keep their original timestamps; no notifications or attention items are created.
type TimelineImporter interface {
	// ImportTimeline writes history rows onto title timelines and the global history.
	ImportTimeline(ctx context.Context, in []domain.ImportTimelineEvent) error
}

// TitleImporter is the migration entrypoint, called only by the platform migration job. It is idempotent on
// the source key and on (kind, tmdbId). Imported Titles get Origin MIGRATION. Spec: docs/spec/11-migration.md.
type TitleImporter interface {
	// ImportTitles creates or finds each Title and its episodes, and returns their Magpie IDs keyed by source.
	ImportTitles(ctx context.Context, in []domain.ImportTitle) (domain.ImportedTitles, error)
}

// FileImporter is the migration entrypoint (platform migration job only). Idempotent on the source key.
// Spec: docs/spec/11-migration.md.
type FileImporter interface {
	// ImportRootFolders stores root folders after checking access and running the hardlink test.
	// An inaccessible root fails the call.
	ImportRootFolders(ctx context.Context, in []domain.ImportRootFolder) error
	// ImportMediaFiles links existing files to Titles without moving or renaming them and publishes
	// FileImported{Origin: MIGRATION} per new file. Returns Magpie IDs keyed by source.
	ImportMediaFiles(ctx context.Context, in []domain.ImportMediaFile) (map[domain.SourceKey]domain.MediaFileID, error)
}
