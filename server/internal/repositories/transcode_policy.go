package repositories

import (
	"context"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/owner"
	"magpie/internal/settings"

	"github.com/skudra-go/ant"
)

var PolicyKey = settings.NewKey(owner.Transcode, "policy", domain.TranscodePolicy{
	Enabled:     true,
	TargetCodec: domain.TargetHEVC10,
	Preset:      domain.PresetHigh,
	CapsMbps: map[domain.ResolutionClass]int{
		domain.Resolution2160: domain.DefaultCap2160Mbps,
		domain.Resolution1080: domain.DefaultCap1080Mbps,
		domain.Resolution720:  domain.DefaultCap720Mbps,
		domain.ResolutionSD:   domain.DefaultCapSDMbps,
	},
	SkipAlreadyTarget: true,
	SkipLowBitrate:    true,
	LowBitratePct:     domain.DefaultLowBitratePct,
	MinSavingPct:      domain.DefaultMinSavingPct,
	EncoderOverrides:  map[string]int{},
})

// SaveEligible makes a file eligible for a transcode.
func (r *TranscodeRepository) SaveEligible(ctx context.Context, row models.EligibleFileRow) error {
	return only(database.Tables(ctx, r.db).EligibleFiles.Upsert(ctx, &row, ant.OnConflict(&models.EligibleFiles.MediaFileID)))
}

func (r *TranscodeRepository) DeleteEligible(ctx context.Context, file domain.MediaFileID) error {
	return only(database.Tables(ctx, r.db).EligibleFiles.Where(ant.Eq(&models.EligibleFiles.MediaFileID, file)).Delete(ctx))
}

func (r *TranscodeRepository) EligibleCount(ctx context.Context) (int64, error) {
	return database.Tables(ctx, r.db).EligibleFiles.Count(ctx)
}

// EligibleAfter lists eligible files in ID order after a cursor, optionally only those skipped for a reason.
func (r *TranscodeRepository) EligibleAfter(ctx context.Context, after domain.MediaFileID, skipped domain.SkipReason, limit int) ([]models.EligibleFileRow, error) {
	tables := database.Tables(ctx, r.db)
	q := tables.EligibleFiles.Where(ant.Gt(&models.EligibleFiles.MediaFileID, after))
	if skipped != "" {
		skips := tables.TranscodeSkips.Where(ant.Eq(&models.TranscodeSkips.Reason, skipped))
		q = q.Where(ant.InSub(&models.EligibleFiles.MediaFileID, ant.SubOf(skips, &models.TranscodeSkips.MediaFileID)))
	}
	return all(q.OrderBy(&models.EligibleFiles.MediaFileID).Limit(limit).All(ctx))
}

func (r *TranscodeRepository) EligibleOfTitle(ctx context.Context, title domain.TitleID) ([]models.EligibleFileRow, error) {
	return all(database.Tables(ctx, r.db).EligibleFiles.Where(ant.Eq(&models.EligibleFiles.TitleID, title)).OrderBy(&models.EligibleFiles.MediaFileID).All(ctx))
}

// ForgetTitle drops the eligible files of a title, their skips and the exclusion of the title.
func (r *TranscodeRepository) ForgetTitle(ctx context.Context, title domain.TitleID) error {
	tables := database.Tables(ctx, r.db)
	files := tables.EligibleFiles.Where(ant.Eq(&models.EligibleFiles.TitleID, title))
	_, err := tables.TranscodeSkips.Where(ant.InSub(&models.TranscodeSkips.MediaFileID, ant.SubOf(files, &models.EligibleFiles.MediaFileID))).Delete(ctx)
	if err != nil {
		return err
	}
	if _, err := files.Delete(ctx); err != nil {
		return err
	}
	return r.DeleteExclusion(ctx, models.ExclusionRow{Scope: domain.ExcludeTitle, Ref: string(title)})
}

// Skip returns why the file was skipped, or apperr.ErrNotFound.
func (r *TranscodeRepository) Skip(ctx context.Context, file domain.MediaFileID) (models.SkipRow, error) {
	return one(database.Tables(ctx, r.db).TranscodeSkips.Find(ctx, file))
}

func (r *TranscodeRepository) SaveSkip(ctx context.Context, row models.SkipRow) error {
	return only(database.Tables(ctx, r.db).TranscodeSkips.Upsert(ctx, &row, ant.OnConflict(&models.TranscodeSkips.MediaFileID)))
}

func (r *TranscodeRepository) DeleteSkip(ctx context.Context, file domain.MediaFileID) error {
	return only(database.Tables(ctx, r.db).TranscodeSkips.Where(ant.Eq(&models.TranscodeSkips.MediaFileID, file)).Delete(ctx))
}

// SkipCounts counts the skipped files that are still eligible, per reason.
func (r *TranscodeRepository) SkipCounts(ctx context.Context) (map[domain.SkipReason]int, error) {
	tables := database.Tables(ctx, r.db)
	eligible := ant.SubOf(tables.EligibleFiles.Query(), &models.EligibleFiles.MediaFileID)
	return countBy(ctx, tables.TranscodeSkips.Where(ant.InSub(&models.TranscodeSkips.MediaFileID, eligible)), &models.TranscodeSkips.Reason, skipCounts)
}

// DoneUnderPolicy reports whether Magpie transcoded the file, or found it not worth it, under the policy.
func (r *TranscodeRepository) DoneUnderPolicy(ctx context.Context, file domain.MediaFileID, policyHash string) (bool, error) {
	tables := database.Tables(ctx, r.db)
	settled, err := tables.TranscodeSkips.Where(ant.Eq(&models.TranscodeSkips.MediaFileID, file),
		ant.In(&models.TranscodeSkips.Reason, domain.SkipNotWorthIt, domain.SkipFailedChecks), ant.Eq(&models.TranscodeSkips.PolicyHash, policyHash)).Exists(ctx)
	if err != nil || settled {
		return settled, err
	}
	return tables.Jobs.Where(ant.Eq(&models.Jobs.MediaFileID, file), ant.Eq(&models.Jobs.Kind, domain.JobKindTranscode),
		ant.Eq(&models.Jobs.State, domain.JobStateSwapped), ant.Eq(&models.Jobs.PolicyHash, policyHash)).Exists(ctx)
}

// Exclusions lists every exclusion, titles first.
func (r *TranscodeRepository) Exclusions(ctx context.Context) ([]models.ExclusionRow, error) {
	return all(database.Tables(ctx, r.db).TranscodeExclusions.OrderByDesc(&models.TranscodeExclusions.Scope).ThenBy(&models.TranscodeExclusions.Ref).All(ctx))
}

func (r *TranscodeRepository) SaveExclusion(ctx context.Context, row models.ExclusionRow) error {
	return only(database.Tables(ctx, r.db).TranscodeExclusions.
		Upsert(ctx, &row, ant.OnConflict(&models.TranscodeExclusions.Scope).And(ant.F(&models.TranscodeExclusions.Ref)).DoNothing()))
}

func (r *TranscodeRepository) DeleteExclusion(ctx context.Context, row models.ExclusionRow) error {
	return only(database.Tables(ctx, r.db).TranscodeExclusions.Where(excludes(row.Scope, row.Ref)).Delete(ctx))
}

func excludes(scope domain.ExclusionScope, ref string) ant.Cond {
	return ant.And(ant.Eq(&models.TranscodeExclusions.Scope, scope), ant.Eq(&models.TranscodeExclusions.Ref, ref))
}

// IsExcluded reports whether the title or the root folder of a file is excluded.
func (r *TranscodeRepository) IsExcluded(ctx context.Context, title domain.TitleID, rootFolder string) (bool, error) {
	return database.Tables(ctx, r.db).TranscodeExclusions.
		Where(ant.Or(excludes(domain.ExcludeTitle, string(title)), excludes(domain.ExcludeRootFolder, domain.CleanFolder(rootFolder)))).Exists(ctx)
}

// EverPassed reports whether any agent, online or not, has passed the capability.
func (r *TranscodeRepository) EverPassed(ctx context.Context, c domain.Capability) (bool, error) {
	return database.Tables(ctx, r.db).PassedCapabilities.Where(ant.Eq(&models.PassedCapabilities.Capability, c)).Exists(ctx)
}
