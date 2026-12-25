package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
)

var errNoFileOnDisk = errors.New("subtitles: the media file is gone")

// pausedError: OpenSubtitles calls are on hold until a time.
type pausedError struct{ until time.Time }

func (e *pausedError) Error() string {
	return fmt.Sprintf("subtitles: OpenSubtitles paused until %s", e.until.Format(time.RFC3339))
}

func (e *pausedError) Unwrap() error { return domain.ErrOpenSubtitlesPaused }

// quotaWaitError: no downloads are left until the quota resets.
type quotaWaitError struct{ until time.Time }

func (e *quotaWaitError) Error() string {
	return fmt.Sprintf("subtitles: no OpenSubtitles downloads left until %s", e.until.Format(time.RFC3339))
}

func (e *quotaWaitError) Unwrap() error {
	return domain.ErrQuotaExhausted.With("No OpenSubtitles downloads left today. They reset at %s.", e.until.UTC().Format(time.RFC3339))
}

// subtitleSidecarPath is <video basename>.<lang>[.forced|.sdh].srt.
func subtitleSidecarPath(video string, lang domain.Language, forced, sdh bool) string {
	parts := []string{strings.TrimSuffix(video, filepath.Ext(video)), string(lang)}
	switch {
	case forced:
		parts = append(parts, domain.ForcedTag)
	case sdh:
		parts = append(parts, domain.SdhTag)
	}
	return strings.Join(parts, domain.NameSep) + domain.SrtExt
}

// target is the media file a search is for, with what scoring and the query need.
type target struct {
	File  domain.MediaFile
	Title domain.Title
	Video video
	Query clients.SubtitleQuery
}

func (t target) query(lang domain.Language) clients.SubtitleQuery {
	q := t.Query
	q.Language = lang
	return q
}

func (t target) minScore(cfg SubtitleSettings) int {
	if t.Title.Kind == domain.MediaKindSeries {
		return cfg.MinScoreEpisode
	}
	return cfg.MinScoreMovie
}

func (s *SubtitleService) target(ctx context.Context, id domain.MediaFileID) (target, error) {
	file, err := s.library.File(ctx, id)
	if errors.Is(err, apperr.ErrNotFound) {
		return target{}, errNoFileOnDisk
	}
	if err != nil {
		return target{}, err
	}
	title, err := s.catalog.Title(ctx, file.Title)
	if errors.Is(err, apperr.ErrNotFound) {
		return target{}, errNoFileOnDisk
	}
	if err != nil {
		return target{}, err
	}
	season, episode := 0, 0
	if title.Kind == domain.MediaKindSeries && len(file.Episodes) > 0 {
		first := file.Episodes[0]
		season, episode = first.Season, first.Number
		if ep, err := s.catalog.Episode(ctx, first.Episode); err == nil {
			season, episode = ep.AiredSeason, ep.AiredNumber
		}
	}
	imdb := ""
	if title.External.Imdb != nil {
		imdb = *title.External.Imdb
	}
	name := file.ReleaseName
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(file.Path), filepath.Ext(file.Path))
	}
	return target{
		File:  file,
		Title: title,
		Video: video{
			Kind: title.Kind, Tmdb: title.External.Tmdb, Imdb: imdb, Year: title.Year,
			Season: season, Episode: episode, Release: traitsOf(name, title.Kind),
		},
		Query: clients.SubtitleQuery{MovieHash: file.OSHash, Tmdb: title.External.Tmdb, Imdb: imdb, Season: season, Episode: episode},
	}, nil
}

// searcher runs one pass's searches, asking OpenSubtitles once per language.
type searcher struct {
	s     *SubtitleService
	cache map[clients.SubtitleQuery][]domain.SubtitleCandidate
}

func (s *SubtitleService) newSearcher() *searcher {
	return &searcher{s: s, cache: map[clients.SubtitleQuery][]domain.SubtitleCandidate{}}
}

func (sr *searcher) search(ctx context.Context, q clients.SubtitleQuery) ([]domain.SubtitleCandidate, error) {
	if cands, ok := sr.cache[q]; ok {
		return cands, nil
	}
	var cands []domain.SubtitleCandidate
	err := sr.s.withLogin(ctx, func() error {
		var err error
		cands, err = sr.s.openSubtitles.Search(ctx, q)
		return err
	})
	if err != nil {
		return nil, err
	}
	sr.cache[q] = cands
	return cands, nil
}

// searchFile searches every open track of a file, downloads what scores high enough, and marks the rest missing.
func (s *SubtitleService) searchFile(ctx context.Context, job SearchFile) error {
	file, priority := job.MediaFile, job.Priority
	unlock := s.lockFile(file)
	defer unlock()
	st, known, err := s.subtitles.State(ctx, file)
	if err != nil || !known {
		return err
	}
	now := s.clock.Now()
	var due []models.WantedRow
	for _, row := range st.Wanted {
		open := row.Status == domain.WantedStatusPending || row.Status == domain.WantedStatusMissing
		if open && row.Candidate == nil && (row.NextAttemptAt == nil || !now.Before(*row.NextAttemptAt)) {
			due = append(due, row)
		}
	}
	if len(due) == 0 {
		return nil
	}
	t, err := s.target(ctx, file)
	if errors.Is(err, errNoFileOnDisk) {
		return nil
	}
	if err != nil {
		return err
	}
	cfg, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	sr := s.newSearcher()
	for i, row := range due {
		err := s.searchTrack(ctx, sr, t, row, st.Blocked, cfg, priority)
		if until, retry := retryTime(err, s.clock.Now()); retry {
			return s.retryLater(ctx, file, due[i:], priority, until)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// retryTime says when to try again after an OpenSubtitles failure. Other errors aren't retried here.
func retryTime(err error, now time.Time) (time.Time, bool) {
	var paused *pausedError
	var rateLimited *clients.RetryAfterError
	switch {
	case err == nil:
		return time.Time{}, false
	case errors.As(err, &paused):
		return paused.until, true
	case errors.As(err, &rateLimited):
		return now.Add(rateLimited.Wait), true
	case errors.Is(err, clients.ErrRateLimited), errors.Is(err, clients.ErrOpenSubtitlesUnavailable):
		return now.Add(domain.UnavailableRetry), true
	}
	return time.Time{}, false
}

func (s *SubtitleService) startAt(at time.Time) gusset.EnqueueOptions {
	return gusset.EnqueueOptions{Delay: at.Sub(s.clock.Now())}
}

// retryLater keeps the rows' status and books another search at until.
func (s *SubtitleService) retryLater(ctx context.Context, file domain.MediaFileID, rows []models.WantedRow, priority domain.WantedPriority, until time.Time) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		for _, row := range rows {
			row.NextAttemptAt = &until
			if err := repositories.SaveWanted(s.db.Conn(ctx), []models.WantedRow{row}); err != nil {
				return err
			}
		}
		return s.jobs.Enqueue(ctx, SearchFile{MediaFile: file, Priority: priority}, s.startAt(until))
	})
}

// searchTrack searches one wanted track and records the outcome.
func (s *SubtitleService) searchTrack(ctx context.Context, sr *searcher, t target, row models.WantedRow, blocked map[int64]bool, cfg SubtitleSettings, priority domain.WantedPriority) error {
	cands, err := sr.search(ctx, t.query(row.Language))
	if err != nil {
		return err
	}
	ranked := rank(t.Video, row.Track(), cands, blocked)
	if len(ranked) == 0 || !ranked[0].Score.Meets(t.minScore(cfg)) {
		if wantsWhisper(cfg, row, t.Title.OriginalLanguage) {
			return s.requestWhisper(ctx, row, cfg)
		}
		return s.markMissing(ctx, t, row, cfg)
	}
	return s.fetchAndStore(ctx, t, row, domain.PendingDownload{Candidate: ranked[0].SubtitleCandidate, Score: ranked[0].Score}, cfg, priority)
}

// missingReason is why nothing was found and Whisper won't be asked.
func missingReason(cfg SubtitleSettings, row models.WantedRow, original domain.Language) events.MissingReason {
	switch {
	case !cfg.WhisperEnabled:
		return events.MissingNoMatch
	case row.Language != original:
		return events.MissingNotOriginalLanguage
	case row.WhisperAttempts >= maxWhisperAttempts:
		return events.MissingWhisperFailed
	}
	return events.MissingNoMatch
}

// nextMissingAttempt retries a missing track on every sweep for a week after import, then daily.
func nextMissingAttempt(cfg SubtitleSettings, created, now time.Time) time.Time {
	if now.Sub(created) < domain.FrequentRetries {
		return now.Add(cfg.UpgradeCheckInterval.Std())
	}
	return now.Add(domain.Day)
}

// markMissing moves a track to MISSING. SubtitleMissing is published only when it wasn't missing already.
func (s *SubtitleService) markMissing(ctx context.Context, t target, row models.WantedRow, cfg SubtitleSettings) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		now := s.clock.Now()
		next := nextMissingAttempt(cfg, row.CreatedAt, now)
		reason := missingReason(cfg, row, t.Title.OriginalLanguage)
		wasMissing := row.Status == domain.WantedStatusMissing
		row.Status, row.Reason, row.NextAttemptAt, row.Source, row.Candidate = domain.WantedStatusMissing, reason, &next, nil, nil
		if err := repositories.SaveWanted(s.db.Conn(ctx), []models.WantedRow{row}); err != nil {
			return err
		}
		if wasMissing {
			return s.settle(ctx, row.MediaFileID)
		}
		return s.settle(ctx, row.MediaFileID, events.SubtitleMissing{MediaFile: row.MediaFileID, Language: row.Language, Forced: row.Forced, Reason: reason})
	})
}

// fetchAndStore downloads an accepted candidate and writes it as the track's sidecar. Without quota the
// candidate waits on the row until the quota resets.
func (s *SubtitleService) fetchAndStore(ctx context.Context, t target, row models.WantedRow, pick domain.PendingDownload, cfg SubtitleSettings, priority domain.WantedPriority) error {
	got, err := s.fetch(ctx, t, pick.Candidate.FileID, cfg)
	var wait *quotaWaitError
	if errors.As(err, &wait) {
		return s.waitForQuota(ctx, row, pick, priority, wait.until)
	}
	if err != nil {
		return err
	}
	return s.storeDownload(ctx, t, row.Track(), pick, got)
}

// waitForQuota keeps the accepted candidate on the row and books the waiting downloads for the reset.
func (s *SubtitleService) waitForQuota(ctx context.Context, row models.WantedRow, pick domain.PendingDownload, priority domain.WantedPriority, until time.Time) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		current, err := repositories.WantedOf(s.db.Conn(ctx), row.MediaFileID)
		if err != nil {
			return err
		}
		for _, r := range current {
			if r.Language != row.Language || r.Forced != row.Forced {
				continue
			}
			if err := r.SetCandidate(pick); err != nil {
				return err
			}
			r.NextAttemptAt, r.Priority = &until, priority
			if r.Status != domain.WantedStatusSatisfied {
				r.Status = domain.WantedStatusPending
			}
			if err := repositories.SaveWanted(s.db.Conn(ctx), []models.WantedRow{r}); err != nil {
				return err
			}
		}
		if err := s.jobs.Enqueue(ctx, DrainDownloads{}, s.startAt(until)); err != nil {
			return err
		}
		return s.settle(ctx, row.MediaFileID)
	})
}

// fetched is a downloaded subtitle, synced when auto-sync could align it.
type fetched struct {
	Content []byte
	Synced  bool
	Offset  time.Duration
}

func (s *SubtitleService) fetch(ctx context.Context, t target, fileID int64, cfg SubtitleSettings) (fetched, error) {
	content, err := s.download(ctx, fileID)
	if err != nil {
		return fetched{}, err
	}
	if !cfg.AutoSync {
		return fetched{Content: content}, nil
	}
	synced, offset, err := s.syncer.Sync(ctx, t.File.Path, content)
	switch {
	case err == nil:
		return fetched{Content: synced, Synced: true, Offset: offset}, nil
	case ctx.Err() != nil:
		return fetched{}, ctx.Err()
	case !errors.Is(err, clients.ErrNoSpeech):
		slog.WarnContext(ctx, "subtitle sync failed; keeping it unsynced", "file", t.File.ID, "error", err)
	}
	return fetched{Content: content}, nil
}

// storeDownload writes a downloaded subtitle as the track's sidecar, replacing any provider or Whisper subtitle of
// the track and anything else at that path, and publishes SubtitleAdded.
func (s *SubtitleService) storeDownload(ctx context.Context, t target, track domain.WantedTrack, pick domain.PendingDownload, got fetched) error {
	cfg, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	return s.db.Write(ctx, func(ctx context.Context) error {
		st, known, err := repositories.LoadState(s.db.Conn(ctx), t.File.ID)
		if err != nil || !known {
			return err
		}
		now := s.clock.Now()
		c := pick.Candidate
		path := subtitleSidecarPath(t.File.Path, track.Language, track.Forced, c.HearingImpaired)
		points, max, fileID := pick.Score.Points, pick.Score.Max, c.FileID
		row := models.SubtitleRow{
			ID: NewSubtitleID(), MediaFileID: t.File.ID, Language: track.Language, Forced: track.Forced,
			SDH: c.HearingImpaired && !track.Forced, Source: domain.SourceProvider, ProviderFileID: &fileID,
			ReleaseName: c.ReleaseName, Score: &points, MaxScore: &max, Synced: got.Synced, Path: path, AddedAt: now,
		}
		if got.Synced {
			ms := got.Offset.Milliseconds()
			row.SyncOffsetMs = &ms
		}
		if window := cfg.UpgradeWindow(); pick.Score.Upgradable() && window > 0 {
			until := now.Add(window)
			row.UpgradeUntil = &until
		}
		return s.keep(ctx, st, row, func() error { return s.sidecars.Write(path, got.Content) })
	})
}

// keep stores sub as its track's sidecar, replacing the track's provider or Whisper subtitle and anything
// else at its path, and publishes SubtitleAdded. write puts the file at sub.Path.
func (s *SubtitleService) keep(ctx context.Context, st repositories.FileState, sub models.SubtitleRow, write func() error) error {
	track := domain.WantedTrack{Language: sub.Language, Forced: sub.Forced}
	var replaced []domain.SubtitleID
	var stalePaths []string
	replaces := false
	for _, old := range st.Subtitles {
		sameTrack := old.Language == track.Language && old.Forced == track.Forced &&
			(old.Source == domain.SourceProvider || old.Source == domain.SourceWhisper)
		if !sameTrack && (old.Path != sub.Path || old.Source == domain.SourceEmbedded) {
			continue
		}
		replaced = append(replaced, old.ID)
		replaces = replaces || sameTrack
		if old.Path != sub.Path {
			stalePaths = append(stalePaths, old.Path)
		}
	}
	if err := repositories.DeleteSubtitles(s.db.Conn(ctx), replaced); err != nil {
		return err
	}
	if err := repositories.SaveSubtitle(s.db.Conn(ctx), sub); err != nil {
		return err
	}
	if err := s.markSatisfied(ctx, st.Wanted, track, sub.Source); err != nil {
		return err
	}
	if err := write(); err != nil {
		return err
	}
	for _, stale := range stalePaths {
		used, err := repositories.PathInUse(s.db.Conn(ctx), stale)
		if err != nil {
			return err
		}
		if used {
			continue
		}
		if err := s.sidecars.Remove(stale); err != nil {
			return err
		}
	}
	return s.settle(ctx, sub.MediaFileID, events.SubtitleAdded{
		MediaFile: sub.MediaFileID, Title: st.File.TitleID, Episodes: append([]domain.EpisodeID{}, st.File.EpisodeIDs...),
		Language: sub.Language, Forced: sub.Forced, SDH: sub.SDH,
		Source: sub.Source, Synced: sub.Synced, Replaces: replaces,
	})
}

// markSatisfied closes the wanted row of a track, if the track is wanted.
func (s *SubtitleService) markSatisfied(ctx context.Context, rows []models.WantedRow, track domain.WantedTrack, source domain.SubtitleSource) error {
	for _, row := range rows {
		if row.Language == track.Language && row.Forced == track.Forced {
			row.Satisfy(source)
			return repositories.SaveWanted(s.db.Conn(ctx), []models.WantedRow{row})
		}
	}
	return nil
}

// download spends one download of the daily quota. Without quota it returns a *quotaWaitError and makes
// no call.
func (s *SubtitleService) download(ctx context.Context, fileID int64) ([]byte, error) {
	sess, err := repositories.Session(s.db.Conn(ctx))
	if err != nil {
		return nil, err
	}
	if ok, until := sess.QuotaLeft(s.clock.Now()); !ok {
		return nil, &quotaWaitError{until: until}
	}
	var content []byte
	var remaining int
	var resetAt time.Time
	err = s.withLogin(ctx, func() error {
		var err error
		content, remaining, resetAt, err = s.openSubtitles.Download(ctx, fileID)
		return err
	})
	if errors.Is(err, clients.ErrQuotaExceeded) {
		if resetAt.IsZero() {
			resetAt = s.clock.Now().Add(domain.QuotaPeriod)
		}
		return nil, errors.Join(s.recordQuota(ctx, 0, resetAt), &quotaWaitError{until: resetAt})
	}
	if err != nil {
		return nil, err
	}
	return content, s.recordQuota(ctx, remaining, resetAt)
}

func (s *SubtitleService) recordQuota(ctx context.Context, remaining int, resetAt time.Time) error {
	return s.updateSession(ctx, func(sess *models.SubtitleSessionRow) {
		sess.DownloadsRemaining = &remaining
		if !resetAt.IsZero() {
			sess.ResetAt = &resetAt
		}
	})
}

func (s *SubtitleService) updateSession(ctx context.Context, change func(*models.SubtitleSessionRow)) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		sess, err := repositories.Session(s.db.Conn(ctx))
		if err != nil {
			return err
		}
		change(&sess)
		return repositories.SubtitleSaveSession(s.db.Conn(ctx), sess)
	})
}

// withLogin runs an OpenSubtitles call. On ErrAuth it logs in once and retries; a second rejection pauses
// every call for authPause and is shown on the quota badge.
func (s *SubtitleService) withLogin(ctx context.Context, call func() error) error {
	sess, err := repositories.Session(s.db.Conn(ctx))
	if err != nil {
		return err
	}
	if paused, until := sess.Paused(s.clock.Now()); paused {
		return &pausedError{until: until}
	}
	err = call()
	if !errors.Is(err, clients.ErrAuth) {
		return err
	}
	if err := s.login(ctx); err != nil {
		if errors.Is(err, clients.ErrAuth) {
			return s.pause(ctx, err)
		}
		return err
	}
	err = call()
	if errors.Is(err, clients.ErrAuth) {
		return s.pause(ctx, err)
	}
	return err
}

func (s *SubtitleService) login(ctx context.Context) error {
	token, err := s.openSubtitles.Login(ctx)
	if err != nil {
		return err
	}
	return s.updateSession(ctx, func(sess *models.SubtitleSessionRow) {
		expires := token.ExpiresAt
		sess.VIP, sess.TokenExpiresAt, sess.PausedUntil, sess.Problem = token.VIP, &expires, nil, ""
		if sess.DownloadsRemaining == nil && token.AllowedDownloads > 0 {
			allowed, reset := token.AllowedDownloads, nextUTCMidnight(s.clock.Now())
			sess.DownloadsRemaining, sess.ResetAt = &allowed, &reset
		}
	})
}

// nextUTCMidnight is when OpenSubtitles resets the daily quota.
func nextUTCMidnight(now time.Time) time.Time {
	return now.UTC().Truncate(domain.Day).Add(domain.Day)
}

func (s *SubtitleService) pause(ctx context.Context, cause error) error {
	until := s.clock.Now().Add(domain.AuthPause)
	slog.WarnContext(ctx, "OpenSubtitles rejected the login; pausing subtitle downloads", "until", until, "error", cause)
	if err := s.updateSession(ctx, func(sess *models.SubtitleSessionRow) { sess.PausedUntil, sess.Problem = &until, domain.AuthProblem }); err != nil {
		return err
	}
	return &pausedError{until: until}
}
