package domain

// SpecialsSeason holds TMDB's specials, and episodes an episode group doesn't place.
const SpecialsSeason = 0

type EpisodeNumber struct {
	Season, Number int
}
