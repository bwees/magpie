package domain

const (
	SubtitlePercent = 100
	// upgradeMargin: a provider subtitle scoring below max − upgradeMargin is still re-searched for a better one.
	upgradeMargin = 3
	// ExtraPoint is the weight of each minor attribute: audio and video codec, resolution, HI and streaming service.
	ExtraPoint = 1
	ImdbPrefix = "tt"
)

// SubtitleScore is a candidate's points out of the most its kind can reach.
type SubtitleScore struct {
	Points int
	Max    int
}

func (s SubtitleScore) Percent() int {
	if s.Max == 0 {
		return 0
	}
	return s.Points * SubtitlePercent / s.Max
}

// Meets reports whether the score reaches minPercent of the maximum.
func (s SubtitleScore) Meets(minPercent int) bool {
	return s.Points*SubtitlePercent >= minPercent*s.Max
}

// Upgradable reports whether a better subtitle is still worth looking for.
func (s SubtitleScore) Upgradable() bool {
	return s.Points < s.Max-upgradeMargin
}

// WantedTrack is one wanted (language, forced) and whether hearing-impaired subtitles are fine for it.
type WantedTrack struct {
	Language          Language
	Forced            bool
	HearingImpairedOK bool
}
