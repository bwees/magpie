package flows_test

import (
	"fmt"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"magpie/internal/arrimport"
	"magpie/internal/clients/fakes"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/workflows"

	"github.com/bwees/gusset"
)

const (
	radarrVersion     = "6.4.4.10685"
	radarrMoviesRoot  = "/radarr/movies"
	radarrMovieID     = 40
	radarrFileID      = 41
	radarrProfileID   = 4
	radarrProfileName = "HD-1080p"
	radarrWebDL1080p  = 3
	radarrBluray1080p = 7
	radarrURL         = "http://radarr.test"
	radarrKey         = "radarr key"

	migratedTmdb   = domain.TmdbID(8008)
	migratedName   = "Migrated Flow"
	migratedYear   = 2022
	migratedFolder = "Migrated Flow (2022)"
	migratedScene  = "Migrated.Flow.2022.1080p.BluRay.x264-GRP"
)

// radarrWithOneMovie is a Radarr library holding one 1080p Blu-ray movie on its HD profile.
func radarrWithOneMovie() arrimport.ArrLibrary {
	added := time.Date(migratedYear, time.June, 1, 0, 0, 0, 0, time.UTC)
	return arrimport.ArrLibrary{
		App: arrimport.AppRadarr, Version: radarrVersion,
		Movies: []arrimport.ArrMovie{{
			ID: radarrMovieID, Title: migratedName, Year: migratedYear, TmdbID: int(migratedTmdb),
			Path: radarrMoviesRoot + "/" + migratedFolder, QualityProfileID: radarrProfileID, Monitored: true, Added: added,
			File: &arrimport.ArrFile{
				ID: radarrFileID, Path: radarrMoviesRoot + "/" + migratedFolder + "/" + migratedScene + videoExt, Size: 1,
				QualityID: radarrBluray1080p, Revision: 1, SceneName: migratedScene, DateAdded: added,
			},
		}},
		RootFolders: []arrimport.ArrRootFolder{{ID: 1, Path: radarrMoviesRoot}},
		QualityProfiles: []arrimport.ArrQualityProfile{{
			ID: radarrProfileID, Name: radarrProfileName, UpgradeAllowed: true, Cutoff: radarrBluray1080p,
			Items: []arrimport.ArrProfileItem{
				{QualityID: radarrWebDL1080p, Allowed: true}, {QualityID: radarrBluray1080p, Allowed: true},
			},
		}},
	}
}

func (s *stack) migration() dtos.MigrationResponse {
	s.t.Helper()
	return s.admin.Get[dtos.MigrationResponse](migrationPath, nil)
}

// migrate walks the import wizard: Radarr connected, Sonarr skipped, Radarr's folder mapped to the server's,
// a dry run, every review settled by default, the cutover confirmed and the commit.
func (s *stack) migrate(radarrRoot string) {
	s.t.Helper()
	steps := []struct {
		method, path string
		body         any
		status       int
	}{
		{http.MethodPut, migrationPath + "/connections", dtos.MigrationConnectRequest{App: arrimport.AppSonarr, Skip: true}, http.StatusOK},
		{http.MethodPut, migrationPath + "/connections", dtos.MigrationConnectRequest{App: arrimport.AppRadarr, URL: radarrURL, APIKey: radarrKey}, http.StatusOK},
		{http.MethodPut, migrationPath + "/paths", dtos.MigrationPathsRequest{Paths: []dtos.MigrationPathRequest{
			{App: arrimport.AppRadarr, From: radarrMoviesRoot, To: radarrRoot},
		}}, http.StatusOK},
		{http.MethodPost, migrationPath + "/dry-run", nil, http.StatusAccepted},
	}
	for _, step := range steps {
		s.send[gusset.None](s.admin, step.status, step.method, step.path, step.body)
	}
	s.eventually("the dry run reaches review", func() bool { return s.migration().Phase == arrimport.PhaseReview })
	for _, queue := range arrimport.ReviewQueues {
		s.send[gusset.None](s.admin, http.StatusOK, http.MethodPost, migrationPath+"/reviews/skip", dtos.MigrationSkipQueueRequest{Queue: queue})
	}
	s.send[gusset.None](s.admin, http.StatusOK, http.MethodPut, migrationPath+"/cutover", dtos.MigrationCutoverRequest{Confirmed: true})
	s.send[gusset.None](s.admin, http.StatusAccepted, http.MethodPost, migrationPath+"/commit", nil)
	s.eventually("the commit finishes", func() bool { return s.migration().Phase == arrimport.PhaseDone })
}

// The migration: a Radarr movie is imported through the wizard. Catalog adds it and Library links its file
// as MIGRATION; nothing is searched, the file meets its cutoff and its transcode queues in the backlog.
func TestARadarrMovieIsMigratedLinkedAndQueuedInTheBacklog(t *testing.T) {
	arr := fakes.NewArr()
	arr.Put(radarrWithOneMovie())
	s := newStack(t, arr)
	agent := connectAgent(s.harness, domain.CapEncHEVC10)
	s.drain(agent)
	s.movieOnTMDB(migratedTmdb, migratedName, migratedYear)
	video := s.placeMovie(migratedFolder, migratedScene+videoExt)

	s.migrate(s.movies)

	migrated := func() []string {
		var problems []string
		added := s.published(func(e events.TitleAdded) bool { return e.External.Tmdb == migratedTmdb })
		if len(added) != 1 || added[0].Origin != domain.OriginMigration {
			return append(problems, fmt.Sprintf("TitleAdded = %+v, want one MIGRATION", added))
		}
		imported := s.published(func(e events.FileImported) bool { return e.Title == added[0].Title })
		if len(imported) != 1 || imported[0].Origin != domain.OriginMigration || imported[0].Path != video || imported[0].Download != nil {
			return append(problems, fmt.Sprintf("FileImported = %+v, want %s linked as MIGRATION", imported, filepath.Base(video)))
		}
		file := imported[0].MediaFile
		if searches := s.Events[events.SearchStarted](); len(searches) != 0 {
			problems = append(problems, fmt.Sprintf("searches started: %v, want none", searches))
		}
		met := s.published(func(e events.CutoffMet) bool { return e.File == file })
		if len(met) != 1 || met[0].Origin != domain.OriginMigration {
			problems = append(problems, fmt.Sprintf("CutoffMet = %+v, want one MIGRATION", met))
		}
		queued := s.published(func(e events.JobQueued) bool { return e.MediaFile == file })
		if len(queued) != 1 || queued[0].Origin != domain.OriginMigration {
			problems = append(problems, fmt.Sprintf("JobQueued = %+v, want one MIGRATION transcode", queued))
		}
		if backlog := s.admin.Get[dtos.BacklogResponse](transcodeBacklogPath, nil); backlog.Backlog != 1 {
			problems = append(problems, fmt.Sprintf("backlog = %+v, want the migrated file queued", backlog))
		}
		return problems
	}
	s.settles("the migrated movie", migrated)

	s.repeat[workflows.RunMigration]()
	s.settles("the migrated movie after its jobs ran again", migrated)
}
