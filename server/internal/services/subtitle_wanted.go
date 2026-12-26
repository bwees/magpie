package services

import (
	"slices"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"
)

// sourcePrecedence decides which subtitle satisfies a track when several do.
var sourcePrecedence = []domain.SubtitleSource{domain.SourceEmbedded, domain.SourceRelease, domain.SourceProvider, domain.SourceWhisper}

// tracks expands a wanted-language list into wanted tracks: each language, plus its forced track when wanted.
func tracks(list []domain.WantedLanguage) []domain.WantedTrack {
	out := make([]domain.WantedTrack, 0, len(list))
	for _, lang := range list {
		out = append(out, domain.WantedTrack{Language: lang.Language, HearingImpairedOK: lang.HearingImpaired})
		if lang.Forced {
			out = append(out, domain.WantedTrack{Language: lang.Language, Forced: true, HearingImpairedOK: lang.HearingImpaired})
		}
	}
	return out
}

// covering returns the subtitle that satisfies a track, by source precedence, or nil.
func covering(subs []models.SubtitleRow, language domain.Language, forced bool) *models.SubtitleRow {
	var best *models.SubtitleRow
	for i := range subs {
		sub := &subs[i]
		if sub.Language != language || sub.Forced != forced {
			continue
		}
		if best == nil || slices.Index(sourcePrecedence, sub.Source) < slices.Index(sourcePrecedence, best.Source) {
			best = sub
		}
	}
	return best
}

// reconcile brings a file's wanted rows in line with the wanted list and the subtitles it has. A track that
// lost its subtitle goes back to PENDING with the given priority. It returns the rows to save and the rows
// of tracks no longer wanted.
func reconcile(file domain.MediaFileID, existing []models.WantedRow, list []domain.WantedLanguage, subs []models.SubtitleRow, priority domain.WantedPriority, now time.Time) (keep, drop []models.WantedRow) {
	wanted := tracks(list)
	for position, track := range wanted {
		i := slices.IndexFunc(existing, func(r models.WantedRow) bool { return r.Language == track.Language && r.Forced == track.Forced })
		row := models.WantedRow{
			MediaFileID: file, Language: track.Language, Forced: track.Forced,
			Status: domain.WantedStatusPending, Priority: priority, CreatedAt: now,
		}
		if i >= 0 {
			row = existing[i]
		}
		row.Position = position
		row.HearingImpaired = track.HearingImpairedOK
		if sub := covering(subs, track.Language, track.Forced); sub != nil {
			row.Satisfy(sub.Source)
		} else if row.Status == domain.WantedStatusSatisfied || i < 0 {
			row.Reopen(priority)
		}
		keep = append(keep, row)
	}
	for _, row := range existing {
		if !slices.ContainsFunc(wanted, func(t domain.WantedTrack) bool { return t.Language == row.Language && t.Forced == row.Forced }) {
			drop = append(drop, row)
		}
	}
	return keep, drop
}

// settledLanguages splits a file's wanted languages into satisfied and missing, in wanted order. A language
// is missing when any of its tracks is.
func settledLanguages(rows []models.WantedRow) (satisfied, missing []domain.Language) {
	satisfied, missing = []domain.Language{}, []domain.Language{}
	ordered := slices.Clone(rows)
	slices.SortStableFunc(ordered, func(a, b models.WantedRow) int { return a.Position - b.Position })
	for _, row := range ordered {
		if row.Status == domain.WantedStatusMissing && !slices.Contains(missing, row.Language) {
			missing = append(missing, row.Language)
		}
	}
	for _, row := range ordered {
		if row.Status == domain.WantedStatusSatisfied && !slices.Contains(missing, row.Language) && !slices.Contains(satisfied, row.Language) {
			satisfied = append(satisfied, row.Language)
		}
	}
	return satisfied, missing
}
