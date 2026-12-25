package subtitles

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	libraryapi "magpie/internal/library/api"
	"magpie/internal/platform/db"
	"magpie/internal/platform/settings"
	"magpie/internal/subtitles/api"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
)

var (
	ErrNotFound            = apperr.New(apperr.KindNotFound, "subtitles_file_not_found", "Subtitles knows no such media file")
	ErrSubtitleNotFound    = apperr.New(apperr.KindNotFound, "subtitle_not_found", "No such subtitle")
	ErrEmbedded            = apperr.New(apperr.KindConflict, "embedded_subtitle", "An embedded track is part of the video and can't be removed")
	ErrCandidateNotFound   = apperr.New(apperr.KindNotFound, "subtitle_candidate_not_found", "OpenSubtitles no longer offers that subtitle. Search again.")
	ErrQuotaExhausted      = apperr.New(apperr.KindTooManyRequests, "subtitle_quota_exhausted", "No OpenSubtitles downloads left today")
	ErrOpenSubtitlesPaused = apperr.New(apperr.KindUnavailable, "opensubtitles_paused", authProblem)
	ErrOpenSubtitlesFailed = apperr.New(apperr.KindUnavailable, "opensubtitles_unavailable", "OpenSubtitles didn't answer. Try again in a minute.")
)

// Service keeps every media file's subtitles in line with its wanted languages.
type Service struct {
	db            *db.DB
	repo          *Repository
	store         *settings.Store
	events        *gusset.Events
	jobs          *gusset.Jobs
	clock         *gusset.Clock
	catalog       catalogapi.Reader
	library       libraryapi.Reader
	openSubtitles OpenSubtitles
	syncer        Syncer
	sidecars      SidecarFiles

	// fileLocks serialise the searches of one file, so two passes never download the same track.
	fileLocks sync.Map
	// drainLock lets one pass at a time spend quota on waiting downloads.
	drainLock sync.Mutex
}

func NewService(
	d *db.DB, repo *Repository, store *settings.Store, events *gusset.Events, jobs *gusset.Jobs, clock *gusset.Clock,
	catalog catalogapi.Reader, library libraryapi.Reader, openSubtitles OpenSubtitles, syncer Syncer, sidecars SidecarFiles,
) *Service {
	return &Service{
		db: d, repo: repo, store: store, events: events, jobs: jobs, clock: clock,
		catalog: catalog, library: library, openSubtitles: openSubtitles, syncer: syncer, sidecars: sidecars,
	}
}

func (s *Service) lockFile(file domain.MediaFileID) func() {
	value, _ := s.fileLocks.LoadOrStore(file, &sync.Mutex{})
	mu := value.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (s *Service) Settings(ctx context.Context) (Settings, error) {
	return SettingsKey.Get(ctx, s.store)
}

func (s *Service) SetSettings(ctx context.Context, next Settings) error {
	return SettingsKey.Set(ctx, s.store, next)
}

// QuotaView is the OpenSubtitles quota badge. Remaining is nil until OpenSubtitles first reports it.
type QuotaView struct {
	Remaining   *int
	ResetAt     *time.Time
	VIP         bool
	PausedUntil *time.Time
	Problem     string
}

func (s *Service) Quota(ctx context.Context) (QuotaView, error) {
	sess, err := session(s.db.Conn(ctx))
	if err != nil {
		return QuotaView{}, err
	}
	view := QuotaView{Remaining: sess.DownloadsRemaining, ResetAt: sess.ResetAt, VIP: sess.VIP}
	if paused, until := sess.paused(s.clock.Now()); paused {
		view.PausedUntil, view.Problem = &until, sess.Problem
	}
	return view, nil
}

// FileView is a file's subtitles and wanted tracks for the Files tab.
type FileView struct {
	Subtitles []subtitleRow
	Wanted    []wantedRow
}

// File returns what Subtitles knows about a media file; an unknown file has no subtitles and no coverage.
func (s *Service) File(ctx context.Context, file domain.MediaFileID) (FileView, error) {
	st, _, err := s.repo.state(ctx, file)
	if err != nil {
		return FileView{}, err
	}
	return FileView{Subtitles: nonNil(st.Subtitles), Wanted: nonNil(st.Wanted)}, nil
}

// FileTitle returns the title a media file belongs to. ErrNotFound if Library doesn't know the file.
func (s *Service) FileTitle(ctx context.Context, file domain.MediaFileID) (domain.TitleID, error) {
	f, err := s.library.File(ctx, file)
	if errors.Is(err, libraryapi.ErrNotFound) {
		return "", ErrNotFound
	}
	return f.Title, err
}

// SubtitleTitle returns the title of the media file a subtitle belongs to.
func (s *Service) SubtitleTitle(ctx context.Context, id SubtitleID) (domain.TitleID, error) {
	sub, err := subtitle(s.db.Conn(ctx), id)
	if err != nil {
		return "", err
	}
	return s.FileTitle(ctx, sub.MediaFileID)
}

func nonNil[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

// settle records whether a file still has work in progress and then publishes the events, with CoverageSettled
// after them when the last in-progress track finished. A handler of an event thus sees all rows.
func (s *Service) settle(ctx context.Context, file domain.MediaFileID, events ...domain.Message) error {
	st, known, err := loadState(s.db.Conn(ctx), file)
	if err != nil {
		return err
	}
	inProgress := slices.ContainsFunc(st.Wanted, func(row wantedRow) bool { return row.Status.InProgress() })
	if known && st.File.Settled == inProgress {
		st.File.Settled = !inProgress
		if err := saveFile(s.db.Conn(ctx), st.File); err != nil {
			return err
		}
		if !inProgress {
			satisfied, missing := settledLanguages(st.Wanted)
			events = append(events, api.CoverageSettled{MediaFile: file, Title: st.File.TitleID, Satisfied: satisfied, Missing: missing})
		}
	}
	for _, e := range events {
		if err := s.events.Publish(ctx, e); err != nil {
			return err
		}
	}
	return nil
}

// hasOpenTrack reports whether any row still needs a search.
func hasOpenTrack(rows []wantedRow) bool {
	for _, row := range rows {
		if row.Status == StatusPending && row.Candidate == nil {
			return true
		}
	}
	return false
}
