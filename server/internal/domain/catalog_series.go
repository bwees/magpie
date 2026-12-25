package domain

import (
	"github.com/bwees/gusset/apperr"
)

var (
	ErrNotASeries          = apperr.New(apperr.KindConflict, "not_a_series", "only series have seasons and episode groups")
	ErrUnknownEpisodeGroup = apperr.New(apperr.KindInvalid, "unknown_episode_group", "TMDB lists no such episode group for this series")
	ErrSeasonNotFound      = apperr.New(apperr.KindNotFound, "season_not_found", "no such season")
	ErrEpisodeNotFound     = apperr.New(apperr.KindNotFound, "episode_not_found", "no such episode")
)
