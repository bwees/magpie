package domain

import (
	"time"
)

type ImportTitle struct {
	Source SourceKey // "sonarr:12" | "radarr:40"
	Kind   MediaKind
	Tmdb   TmdbID
	// External keeps Sonarr's tvdbId / imdbId even when TMDB lacks the link.
	External ExternalIDs
	// Profile was already imported by Acquisition.
	Profile           ProfileID
	Monitored         bool
	MonitorNewSeasons bool
	// EpisodeGroup is the TMDB episode group ID, when the user confirmed one.
	EpisodeGroup *string
	// Episodes is set for series only, already translated to Magpie numbering.
	Episodes []ImportEpisode
	Tags     []string
	// Aliases are extra names (Sonarr's alternate titles) added to TMDB's, when the user opted in.
	Aliases []string
	AddedAt time.Time
}

type ImportEpisode struct {
	Source         SourceKey
	Season, Number int
	Monitored      bool
}

// ImportedTitles maps each ImportTitle.Source and ImportEpisode.Source to its Magpie ID.
type ImportedTitles struct {
	Titles   map[SourceKey]TitleID
	Episodes map[SourceKey]EpisodeID
}
