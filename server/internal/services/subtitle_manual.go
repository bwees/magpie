package services

import (
	"context"
	"errors"
	"fmt"

	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/repositories"
)

// SearchNow reopens every track that isn't satisfied and searches the file now, skipping the backoff and
// any pause after a rejected login.
func (s *SubtitleService) SearchNow(ctx context.Context, file domain.MediaFileID) (FileView, error) {
	err := s.db.Write(ctx, func(ctx context.Context) error {
		st, known, err := repositories.LoadState(s.db.Conn(ctx), file)
		if err != nil {
			return err
		}
		if !known {
			return domain.ErrNotFound
		}
		sess, err := repositories.Session(s.db.Conn(ctx))
		if err != nil {
			return err
		}
		sess.PausedUntil, sess.Problem = nil, ""
		if err := repositories.SubtitleSaveSession(s.db.Conn(ctx), sess); err != nil {
			return err
		}
		for _, row := range st.Wanted {
			if row.Status != domain.WantedStatusSatisfied && row.Candidate == nil {
				row.Reopen(domain.PriorityManual)
				if err := repositories.SaveWanted(s.db.Conn(ctx), []models.WantedRow{row}); err != nil {
					return err
				}
			}
		}
		if err := s.jobs.Enqueue(ctx, SearchFile{MediaFile: file, Priority: domain.PriorityManual}); err != nil {
			return err
		}
		return s.settle(ctx, file)
	})
	if err != nil {
		return FileView{}, err
	}
	return s.File(ctx, file)
}

// forClient gives a failure of the OpenSubtitles adapter a text for the client. The others have one already.
func forClient(err error) error {
	if errors.Is(err, clients.ErrRateLimited) || errors.Is(err, clients.ErrOpenSubtitlesUnavailable) {
		return fmt.Errorf("%w: %w", domain.ErrOpenSubtitlesFailed, err)
	}
	return err
}

// CandidateView is one scored OpenSubtitles result for the candidate picker.
type CandidateView struct {
	domain.SubtitleCandidate
	Score domain.SubtitleScore
	// Acceptable is whether the score reaches the minimum the automatic search accepts.
	Acceptable bool
}

// Candidates searches OpenSubtitles for one track of a file and returns every usable result, best first.
func (s *SubtitleService) Candidates(ctx context.Context, file domain.MediaFileID, lang domain.Language, forced bool) ([]CandidateView, error) {
	track := domain.WantedTrack{Language: lang, Forced: forced}
	st, t, err := s.manualTarget(ctx, file, &track)
	if err != nil {
		return nil, err
	}
	cfg, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	cands, err := s.newSearcher().search(ctx, t.query(track.Language))
	if err != nil {
		return nil, forClient(err)
	}
	ranked := rank(t.Video, track, cands, st.Blocked)
	out := make([]CandidateView, 0, len(ranked))
	for _, r := range ranked {
		out = append(out, CandidateView{SubtitleCandidate: r.SubtitleCandidate, Score: r.Score, Acceptable: r.Score.Meets(t.minScore(cfg))})
	}
	return out, nil
}

// Download fetches a candidate the user picked, syncs it when auto-sync is on, and stores it as the track's
// sidecar. It fails with ErrQuotaExhausted when no downloads are left.
func (s *SubtitleService) Download(ctx context.Context, file domain.MediaFileID, lang domain.Language, forced bool, fileID int64) (FileView, error) {
	track := domain.WantedTrack{Language: lang, Forced: forced}
	unlock := s.lockFile(file)
	st, t, err := s.manualTarget(ctx, file, &track)
	if err != nil {
		unlock()
		return FileView{}, err
	}
	err = s.downloadPicked(ctx, st, t, track, fileID)
	unlock()
	if err != nil {
		return FileView{}, forClient(err)
	}
	return s.File(ctx, file)
}

func (s *SubtitleService) downloadPicked(ctx context.Context, st repositories.FileState, t target, track domain.WantedTrack, fileID int64) error {
	cfg, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	cands, err := s.newSearcher().search(ctx, t.query(track.Language))
	if err != nil {
		return err
	}
	for _, r := range rank(t.Video, track, cands, st.Blocked) {
		if r.FileID != fileID {
			continue
		}
		got, err := s.fetch(ctx, t, fileID, cfg)
		if err != nil {
			return err
		}
		return s.storeDownload(ctx, t, track, domain.PendingDownload{Candidate: r.SubtitleCandidate, Score: r.Score}, got)
	}
	return domain.ErrCandidateNotFound
}

// manualTarget loads a file for a manual action. The track's HI preference comes from its wanted row.
func (s *SubtitleService) manualTarget(ctx context.Context, file domain.MediaFileID, track *domain.WantedTrack) (repositories.FileState, target, error) {
	st, known, err := s.subtitles.State(ctx, file)
	if err != nil {
		return repositories.FileState{}, target{}, err
	}
	if !known {
		return repositories.FileState{}, target{}, domain.ErrNotFound
	}
	for _, row := range st.Wanted {
		if row.Language == track.Language && row.Forced == track.Forced {
			track.HearingImpairedOK = row.HearingImpaired
		}
	}
	t, err := s.target(ctx, file)
	if errors.Is(err, errNoFileOnDisk) {
		return repositories.FileState{}, target{}, domain.ErrNotFound
	}
	return st, t, err
}

// ProviderFileChoice says what a delete does with the subtitle's OpenSubtitles file.
type ProviderFileChoice bool

const (
	// KeepProviderFile lets a later search pick the same provider file again.
	KeepProviderFile ProviderFileChoice = false
	// BlockProviderFile stops searches from picking the provider file for this media file again.
	BlockProviderFile ProviderFileChoice = true
)

// DeleteSubtitle removes a sidecar and its record. With BlockProviderFile, a provider file is blocklisted
// for this media file. A wanted track left without a subtitle is searched again.
func (s *SubtitleService) DeleteSubtitle(ctx context.Context, id domain.SubtitleID, provider ProviderFileChoice) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		sub, err := repositories.Subtitle(s.db.Conn(ctx), id)
		if err != nil {
			return err
		}
		if sub.Source == domain.SourceEmbedded {
			return domain.ErrEmbedded
		}
		if err := repositories.DeleteSubtitles(s.db.Conn(ctx), []domain.SubtitleID{id}); err != nil {
			return err
		}
		if provider == BlockProviderFile && sub.ProviderFileID != nil {
			if err := repositories.Block(s.db.Conn(ctx), sub.MediaFileID, *sub.ProviderFileID); err != nil {
				return err
			}
		}
		used, err := repositories.PathInUse(s.db.Conn(ctx), sub.Path)
		if err != nil {
			return err
		}
		if !used {
			if err := s.sidecars.Remove(sub.Path); err != nil {
				return err
			}
		}
		st, _, err := repositories.LoadState(s.db.Conn(ctx), sub.MediaFileID)
		if err != nil {
			return err
		}
		var list []models.WantedRow
		for _, row := range st.Wanted {
			if row.Language == sub.Language && row.Forced == sub.Forced && covering(st.Subtitles, row.Language, row.Forced) == nil {
				row.Reopen(domain.PriorityManual)
				list = append(list, row)
			}
		}
		if len(list) == 0 {
			return nil
		}
		if err := repositories.SaveWanted(s.db.Conn(ctx), list); err != nil {
			return err
		}
		if err := s.jobs.Enqueue(ctx, SearchFile{MediaFile: sub.MediaFileID, Priority: domain.PriorityManual}); err != nil {
			return err
		}
		return s.settle(ctx, sub.MediaFileID)
	})
}
