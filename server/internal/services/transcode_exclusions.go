package services

import (
	"context"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/repositories"
)

// Exclusion keeps a title or a root folder out of transcoding.
type Exclusion struct {
	Scope domain.ExclusionScope
	Ref   string
}

func (e Exclusion) Row() models.ExclusionRow {
	if e.Scope == domain.ExcludeRootFolder {
		e.Ref = domain.CleanFolder(e.Ref)
	}
	return models.ExclusionRow(e)
}

// Exclusions lists every exclusion, titles first.
func (s *TranscodeService) Exclusions(ctx context.Context) ([]Exclusion, error) {
	rows, err := s.transcodes.Exclusions(ctx)
	if err != nil {
		return nil, err
	}
	exclusions := make([]Exclusion, 0, len(rows))
	for _, row := range rows {
		exclusions = append(exclusions, Exclusion(row))
	}
	return exclusions, nil
}

// Exclude keeps a title or root folder out of transcoding: its queued jobs are cancelled and its files
// skipped as EXCLUDED. Jobs agents already hold finish.
func (s *TranscodeService) Exclude(ctx context.Context, e Exclusion) error {
	row := e.Row()
	return s.db.Write(ctx, func(ctx context.Context) error {
		if err := s.transcodes.SaveExclusion(ctx, row); err != nil {
			return err
		}
		return s.reevaluate(ctx, row)
	})
}

// Include ends an exclusion and evaluates the files it kept out again.
func (s *TranscodeService) Include(ctx context.Context, e Exclusion) error {
	row := e.Row()
	return s.db.Write(ctx, func(ctx context.Context) error {
		if err := s.transcodes.DeleteExclusion(ctx, row); err != nil {
			return err
		}
		return s.reevaluate(ctx, row)
	})
}

// reevaluate runs the policy on a title's files at once. A root folder may hold the whole library, so
// it sweeps the backlog instead.
func (s *TranscodeService) reevaluate(ctx context.Context, row models.ExclusionRow) error {
	if row.Scope == domain.ExcludeRootFolder {
		return s.jobs.Enqueue(ctx, SweepBacklog{}, sweepOnce)
	}
	policy, err := repositories.PolicyKey.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	files, err := s.transcodes.EligibleOfTitle(ctx, domain.TitleID(row.Ref))
	if err != nil {
		return err
	}
	for _, file := range files {
		if err := s.evaluate(ctx, file, policy); err != nil {
			return err
		}
	}
	return nil
}
