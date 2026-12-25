package flows_test

import (
	"net/http"
	"slices"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"

	"github.com/bwees/gusset"
)

const (
	profileFlowTmdb = domain.TmdbID(9009)
	profileFlowName = "Profile Flow"

	catalogTitlesPath   = "/api/catalog/titles/"
	acquisitionSettings = "/api/acquisition/settings"
)

func (s *stack) presetProfile(preset domain.QualityPreset) domain.ProfileID {
	s.t.Helper()
	summaries := s.admin.Get[[]dtos.ProfileSummaryResponse](profilesPath, nil)
	i := slices.IndexFunc(summaries, func(p dtos.ProfileSummaryResponse) bool { return p.Preset == preset })
	if i < 0 {
		s.t.Fatalf("profiles = %+v, want the %s preset", summaries, preset)
	}
	return summaries[i].ID
}

// A title on a deleted profile moves to the default profile, and searching it still works.
func TestDeletingAProfileMovesItsTitlesToTheDefaultAndTheyStillSearch(t *testing.T) {
	s := newStack(t)
	s.movieOnTMDB(profileFlowTmdb, profileFlowName, movieYear)
	s.request(s.admin, profileFlowTmdb)
	title := s.titleAdded(profileFlowTmdb)
	uhd := s.presetProfile(domain.Preset2160p)
	s.send[gusset.None](s.admin, http.StatusOK, http.MethodPatch, catalogTitlesPath+string(title), dtos.UpdateTitleRequest{ProfileID: &uhd})

	s.send[gusset.None](s.admin, http.StatusNoContent, http.MethodDelete, profilesPath+"/"+string(uhd), nil)

	fallback := s.admin.Get[dtos.AcquisitionSettingsResponse](acquisitionSettings, nil).DefaultProfileID
	s.awaitEvent(func(e events.ProfileChanged) bool {
		return e == events.ProfileChanged{Title: title, From: uhd, To: fallback}
	})
	if got := s.admin.Get[dtos.TitleResponse](catalogTitlesPath+string(title), nil); got.ProfileID != fallback {
		t.Errorf("title profile = %s, want the default %s", got.ProfileID, fallback)
	}
	if search := s.searchByHand(title); search.Profile.ID != fallback {
		t.Errorf("search profile = %s, want the default %s", search.Profile.ID, fallback)
	}
}
