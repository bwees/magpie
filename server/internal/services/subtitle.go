package services

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
)

type SubtitleService struct {
	*Base
	openSubtitles clients.OpenSubtitles
	syncer        clients.Syncer
	sidecars      clients.SidecarFiles

	// fileLocks serialise the searches of one file, so two passes never download the same track.
	fileLocks sync.Map
	// drainLock lets one pass at a time spend quota on waiting downloads.
	drainLock sync.Mutex
}

func NewSubtitleService(base *Base, openSubtitles clients.OpenSubtitles, syncer clients.Syncer, sidecars clients.SidecarFiles) *SubtitleService {
	return &SubtitleService{Base: base, openSubtitles: openSubtitles, syncer: syncer, sidecars: sidecars}
}

func (s *SubtitleService) lockFile(file domain.MediaFileID) func() {
	value, _ := s.fileLocks.LoadOrStore(file, &sync.Mutex{})
	mu := value.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (s *SubtitleService) Settings(ctx context.Context) (SubtitleSettings, error) {
	return SubtitleSettingsKey.Get(ctx, s.settings)
}

func (s *SubtitleService) SetSettings(ctx context.Context, next SubtitleSettings) error {
	return SubtitleSettingsKey.Set(ctx, s.settings, next)
}

// QuotaView is the OpenSubtitles quota badge. Remaining is nil until OpenSubtitles first reports it.
type QuotaView struct {
	Remaining   *int
	ResetAt     *time.Time
	VIP         bool
	PausedUntil *time.Time
	Problem     string
}

func (s *SubtitleService) Quota(ctx context.Context) (QuotaView, error) {
	sess, err := repositories.Session(s.db.Conn(ctx))
	if err != nil {
		return QuotaView{}, err
	}
	view := QuotaView{Remaining: sess.DownloadsRemaining, ResetAt: sess.ResetAt, VIP: sess.VIP}
	if paused, until := sess.Paused(s.clock.Now()); paused {
		view.PausedUntil, view.Problem = &until, sess.Problem
	}
	return view, nil
}

// FileView is a file's subtitles and wanted tracks for the Files tab.
type FileView struct {
	Subtitles []models.SubtitleRow
	Wanted    []models.WantedRow
}

// File returns what Subtitles knows about a media file; an unknown file has no subtitles and no coverage.
func (s *SubtitleService) File(ctx context.Context, file domain.MediaFileID) (FileView, error) {
	st, _, err := s.subtitles.State(ctx, file)
	if err != nil {
		return FileView{}, err
	}
	return FileView{Subtitles: subtitleNonNil(st.Subtitles), Wanted: subtitleNonNil(st.Wanted)}, nil
}

// FileTitle returns the title a media file belongs to. ErrNotFound if Library doesn't know the file.
func (s *SubtitleService) FileTitle(ctx context.Context, file domain.MediaFileID) (domain.TitleID, error) {
	f, err := s.library.File(ctx, file)
	if errors.Is(err, apperr.ErrNotFound) {
		return "", domain.ErrNotFound
	}
	return f.Title, err
}

// SubtitleTitle returns the title of the media file a subtitle belongs to.
func (s *SubtitleService) SubtitleTitle(ctx context.Context, id domain.SubtitleID) (domain.TitleID, error) {
	sub, err := repositories.Subtitle(s.db.Conn(ctx), id)
	if err != nil {
		return "", err
	}
	return s.FileTitle(ctx, sub.MediaFileID)
}

func subtitleNonNil[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

// settle records whether a file still has work in progress and then publishes the events, with CoverageSettled
// after them when the last in-progress track finished. A handler of an event thus sees all rows.
func (s *SubtitleService) settle(ctx context.Context, file domain.MediaFileID, messages ...domain.Message) error {
	st, known, err := repositories.LoadState(s.db.Conn(ctx), file)
	if err != nil {
		return err
	}
	inProgress := slices.ContainsFunc(st.Wanted, func(row models.WantedRow) bool { return row.Status.InProgress() })
	if known && st.File.Settled == inProgress {
		st.File.Settled = !inProgress
		if err := repositories.SaveFile(s.db.Conn(ctx), st.File); err != nil {
			return err
		}
		if !inProgress {
			satisfied, missing := settledLanguages(st.Wanted)
			messages = append(messages, events.CoverageSettled{MediaFile: file, Title: st.File.TitleID, Satisfied: satisfied, Missing: missing})
		}
	}
	for _, e := range messages {
		if err := s.events.Publish(ctx, e); err != nil {
			return err
		}
	}
	return nil
}

// hasOpenTrack reports whether any row still needs a search.
func hasOpenTrack(rows []models.WantedRow) bool {
	for _, row := range rows {
		if row.Status == domain.WantedStatusPending && row.Candidate == nil {
			return true
		}
	}
	return false
}
