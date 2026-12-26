package subtitles

import (
	"context"
	"errors"
	"fmt"

	"magpie/internal/domain"
	"magpie/internal/subtitles/api"
)

// SearchNow reopens every track that isn't satisfied and searches the file now, skipping the backoff and
// any pause after a rejected login.
func (s *Service) SearchNow(ctx context.Context, file domain.MediaFileID) (FileView, error) {
	err := s.db.Write(ctx, func(ctx context.Context) error {
		st, known, err := loadState(s.db.Conn(ctx), file)
		if err != nil {
			return err
		}
		if !known {
			return ErrNotFound
		}
		sess, err := session(s.db.Conn(ctx))
		if err != nil {
			return err
		}
		sess.PausedUntil, sess.Problem = nil, ""
		if err := saveSession(s.db.Conn(ctx), sess); err != nil {
			return err
		}
		for _, row := range st.Wanted {
			if row.Status != StatusSatisfied && row.Candidate == nil {
				row.reopen(PriorityManual)
				if err := saveWanted(s.db.Conn(ctx), []wantedRow{row}); err != nil {
					return err
				}
			}
		}
		if err := s.jobs.Enqueue(ctx, SearchFile{MediaFile: file, Priority: PriorityManual}); err != nil {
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
	if errors.Is(err, ErrRateLimited) || errors.Is(err, ErrUnavailable) {
		return fmt.Errorf("%w: %w", ErrOpenSubtitlesFailed, err)
	}
	return err
}

// CandidateView is one scored OpenSubtitles result for the candidate picker.
type CandidateView struct {
	Candidate
	Score Score
	// Acceptable is whether the score reaches the minimum the automatic search accepts.
	Acceptable bool
}

// Candidates searches OpenSubtitles for one track of a file and returns every usable result, best first.
func (s *Service) Candidates(ctx context.Context, file domain.MediaFileID, lang domain.Language, forced bool) ([]CandidateView, error) {
	track := wantedTrack{Language: lang, Forced: forced}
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
		out = append(out, CandidateView{Candidate: r.Candidate, Score: r.Score, Acceptable: r.Score.Meets(t.minScore(cfg))})
	}
	return out, nil
}

// Download fetches a candidate the user picked, syncs it when auto-sync is on, and stores it as the track's
// sidecar. It fails with ErrQuotaExhausted when no downloads are left.
func (s *Service) Download(ctx context.Context, file domain.MediaFileID, lang domain.Language, forced bool, fileID int64) (FileView, error) {
	track := wantedTrack{Language: lang, Forced: forced}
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

func (s *Service) downloadPicked(ctx context.Context, st fileState, t target, track wantedTrack, fileID int64) error {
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
		return s.storeDownload(ctx, t, track, pendingDownload{Candidate: r.Candidate, Score: r.Score}, got)
	}
	return ErrCandidateNotFound
}

// manualTarget loads a file for a manual action. The track's HI preference comes from its wanted row.
func (s *Service) manualTarget(ctx context.Context, file domain.MediaFileID, track *wantedTrack) (fileState, target, error) {
	st, known, err := s.repo.state(ctx, file)
	if err != nil {
		return fileState{}, target{}, err
	}
	if !known {
		return fileState{}, target{}, ErrNotFound
	}
	for _, row := range st.Wanted {
		if row.Language == track.Language && row.Forced == track.Forced {
			track.HearingImpairedOK = row.HearingImpaired
		}
	}
	t, err := s.target(ctx, file)
	if errors.Is(err, errNoFileOnDisk) {
		return fileState{}, target{}, ErrNotFound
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
func (s *Service) DeleteSubtitle(ctx context.Context, id SubtitleID, provider ProviderFileChoice) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		sub, err := subtitle(s.db.Conn(ctx), id)
		if err != nil {
			return err
		}
		if sub.Source == api.SourceEmbedded {
			return ErrEmbedded
		}
		if err := deleteSubtitles(s.db.Conn(ctx), []SubtitleID{id}); err != nil {
			return err
		}
		if provider == BlockProviderFile && sub.ProviderFileID != nil {
			if err := block(s.db.Conn(ctx), sub.MediaFileID, *sub.ProviderFileID); err != nil {
				return err
			}
		}
		used, err := pathInUse(s.db.Conn(ctx), sub.Path)
		if err != nil {
			return err
		}
		if !used {
			if err := s.sidecars.Remove(sub.Path); err != nil {
				return err
			}
		}
		st, _, err := loadState(s.db.Conn(ctx), sub.MediaFileID)
		if err != nil {
			return err
		}
		var list []wantedRow
		for _, row := range st.Wanted {
			if row.Language == sub.Language && row.Forced == sub.Forced && covering(st.Subtitles, row.Language, row.Forced) == nil {
				row.reopen(PriorityManual)
				list = append(list, row)
			}
		}
		if len(list) == 0 {
			return nil
		}
		if err := saveWanted(s.db.Conn(ctx), list); err != nil {
			return err
		}
		if err := s.jobs.Enqueue(ctx, SearchFile{MediaFile: sub.MediaFileID, Priority: PriorityManual}); err != nil {
			return err
		}
		return s.settle(ctx, sub.MediaFileID)
	})
}
