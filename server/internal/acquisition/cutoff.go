package acquisition

import (
	"context"
	"errors"

	"magpie/internal/acquisition/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	libraryapi "magpie/internal/library/api"
	"magpie/internal/platform/db"
	"magpie/internal/platform/settings"

	"github.com/bwees/gusset"
)

// CutoffService keeps Acquisition's scores of library files and says when a file is good enough. A file
// that first meets its profile's cutoff is published as CutoffMet, so Transcode can queue it.
type CutoffService struct {
	db      *db.DB
	repo    *Repository
	quality *QualityRepository
	catalog catalogapi.Reader
	store   *settings.Store
	events  *gusset.Events
	clock   *gusset.Clock
}

func NewCutoffService(
	d *db.DB, repo *Repository, quality *QualityRepository, catalog catalogapi.Reader, store *settings.Store, events *gusset.Events,
	clock *gusset.Clock,
) *CutoffService {
	return &CutoffService{db: d, repo: repo, quality: quality, catalog: catalog, store: store, events: events, clock: clock}
}

// fileScorer scores the files of one title under its profile.
type fileScorer struct {
	title   catalogapi.Title
	profile ScoringProfile
}

// scorerFor reports false when the title is gone.
func (s *CutoffService) scorerFor(ctx context.Context, id domain.TitleID) (fileScorer, bool, error) {
	title, err := s.catalog.Title(ctx, id)
	if errors.Is(err, catalogapi.ErrNotFound) {
		return fileScorer{}, false, nil
	}
	if err != nil {
		return fileScorer{}, false, err
	}
	profile, err := s.quality.TitleProfile(ctx, title)
	if err != nil {
		return fileScorer{}, false, err
	}
	return fileScorer{title: title, profile: profile}, true, nil
}

// score evaluates a file again under the scorer's profile; what it was scored from stays.
func (s fileScorer) score(f FileScore) FileScore {
	media := libraryapi.MediaFile{ReleaseName: f.ReleaseName, Path: f.Path, Quality: f.Quality, Size: f.SizeBytes}
	eval := scoreFile(media, s.title, s.profile).Eval
	f.Quality, f.CFScore, f.CutoffMet = eval.Quality, eval.Score, eval.CutoffMet
	f.Profile = s.profile.Profile().ID
	return f
}

// RecordImport scores an imported file and publishes CutoffMet when it meets the cutoff. A repeated
// import keeps what is known about the file, so CutoffMet goes out once.
func (s *CutoffService) RecordImport(ctx context.Context, e libraryapi.FileImported) error {
	scorer, found, err := s.scorerFor(ctx, e.Title)
	if err != nil || !found {
		return err
	}
	before, _, err := loadFileScore(s.db.Conn(ctx), e.MediaFile)
	if err != nil {
		return err
	}
	episodes := make([]domain.EpisodeID, 0, len(e.Episodes))
	for _, ref := range e.Episodes {
		episodes = append(episodes, ref.Episode)
	}
	after := scorer.score(FileScore{
		File: e.MediaFile, Title: e.Title, Episodes: episodes, Quality: e.Quality, ReleaseName: e.ReleaseName,
		Path: e.Path, SizeBytes: e.Size, Transcoded: before.Transcoded, Origin: e.Origin,
	})
	return s.save(ctx, scoreChange{before: before, after: after})
}

// RecordTranscode stops upgrades for a transcoded file. Its score stays the original's.
func (s *CutoffService) RecordTranscode(ctx context.Context, e libraryapi.FileTranscoded) error {
	return markFileTranscoded(s.db.Conn(ctx), e.MediaFile)
}

// Forget drops a deleted file's score, whatever the reason.
func (s *CutoffService) Forget(ctx context.Context, e libraryapi.FileDeleted) error {
	return deleteFileScore(s.db.Conn(ctx), e.MediaFile)
}

// RescoreTitle evaluates a title's files against its current profile, publishing CutoffMet for files that
// newly meet it.
func (s *CutoffService) RescoreTitle(ctx context.Context, title domain.TitleID) error {
	scores, err := titleFileScores(s.db.Conn(ctx), title)
	if err != nil || len(scores) == 0 {
		return err
	}
	scorer, found, err := s.scorerFor(ctx, title)
	if err != nil || !found {
		return err
	}
	changes := make([]scoreChange, 0, len(scores))
	for _, before := range scores {
		changes = append(changes, scoreChange{before: before, after: scorer.score(before)})
	}
	return s.save(ctx, changes...)
}

// Rescore evaluates again every file scored under the profile, or every file without one, one title per
// transaction.
func (s *CutoffService) Rescore(ctx context.Context, job RescoreFiles) error {
	titles, err := scoredTitles(s.db.Conn(ctx), job.Profile)
	if err != nil {
		return err
	}
	for _, title := range titles {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := s.db.Write(ctx, func(ctx context.Context) error { return s.RescoreTitle(ctx, title) })
		if err != nil {
			return err
		}
	}
	return nil
}

type scoreChange struct{ before, after FileScore }

// save stores the scores. Each file that now meets the cutoff and didn't before is then published, unless it
// was transcoded, which only happens after it met the cutoff.
func (s *CutoffService) save(ctx context.Context, changes ...scoreChange) error {
	for _, c := range changes {
		if err := saveFileScore(s.db.Conn(ctx), c.after, s.clock.Now().UTC()); err != nil {
			return err
		}
	}
	for _, c := range changes {
		if c.before.CutoffMet || !c.after.CutoffMet || c.after.Transcoded {
			continue
		}
		err := s.events.Publish(ctx, api.CutoffMet{
			File: c.after.File, Title: c.after.Title, Episodes: nonNil(c.after.Episodes), Quality: c.after.Quality,
			CFScore: c.after.CFScore, Origin: c.after.Origin,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// CutoffStatuses lists the cutoff state of a title's scored files for the title page.
func (s *CutoffService) CutoffStatuses(ctx context.Context, title domain.TitleID) ([]api.CutoffStatus, error) {
	statuses, err := s.repo.CutoffStatuses(ctx, title)
	if err != nil {
		return nil, err
	}
	t, err := s.catalog.Title(ctx, title)
	if errors.Is(err, catalogapi.ErrNotFound) {
		return statuses, nil
	}
	if err != nil {
		return nil, err
	}
	upgrades, err := titleUpgradesEnabled(ctx, s.store, t)
	if err != nil {
		return nil, err
	}
	for i := range statuses {
		statuses[i].UpgradesAllowed = statuses[i].UpgradesAllowed && upgrades
	}
	return statuses, nil
}
