package domain

// SuggestionReason says why the storage page suggests deleting a movie or season.
type SuggestionReason string

func (SuggestionReason) Values() []SuggestionReason {
	return []SuggestionReason{ReasonNeverWatched, ReasonStale, ReasonFinishedSeason, ReasonLarge}
}

const (
	// ReasonNeverWatched: no Jellyfin user started it since it was imported a while ago.
	ReasonNeverWatched SuggestionReason = "NEVER_WATCHED"
	// ReasonStale: nobody has played it for a long time.
	ReasonStale SuggestionReason = "STALE"
	// ReasonFinishedSeason: every episode of the season was watched, and not lately.
	ReasonFinishedSeason SuggestionReason = "FINISHED_SEASON"
	// ReasonLarge only ranks a suggestion: the files take more space per hour than the threshold.
	ReasonLarge SuggestionReason = "LARGE"
)
