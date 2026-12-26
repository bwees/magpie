package catalog_test

import (
	"context"
	"testing"

	"magpie/internal/clients"
	"magpie/internal/domain"
	"magpie/internal/events"
)

const (
	anoraTmdb domain.TmdbID    = 1064213
	profileR  domain.ProfileID = "R"
)

func anora() clients.TmdbMovie {
	movie := conclave()
	movie.ID, movie.Title, movie.OriginalTitle = anoraTmdb, "Anora", "Anora"
	return movie
}

// Seed catalog #21.
func TestProfileDeletedMovesItsTitlesToTheReplacement(t *testing.T) {
	h := newHarness(t)
	moved := addMovie(t, h, conclave())
	h.tmdb.PutMovie(anora())
	other := approved(profileQ)
	other.Tmdb = anoraTmdb
	h.deliver(other)
	kept, err := h.repo.TitleByTmdb(context.Background(), domain.MediaKindMovie, anoraTmdb)
	if err != nil {
		t.Fatal(err)
	}
	deleted := events.ProfileDeleted{Profile: profileP, ReplacedBy: profileR}

	h.deliver(deleted)
	h.deliver(deleted)

	if got := h.titleProfile(moved.ID); got != profileR {
		t.Errorf("moved title profile = %s, want %s", got, profileR)
	}
	if got := h.titleProfile(kept.ID); got != profileQ {
		t.Errorf("other title profile = %s, want %s kept", got, profileQ)
	}
	changed := h.app.Events[events.ProfileChanged]()
	if len(changed) != 1 || changed[0] != (events.ProfileChanged{Title: moved.ID, From: profileP, To: profileR}) {
		t.Errorf("ProfileChanged = %+v, want one for the moved title", changed)
	}
}
