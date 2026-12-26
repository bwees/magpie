package flows_test

import (
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/services"

	"github.com/bwees/gusset"
)

const (
	exactTmdb   = domain.TmdbID(7001)
	exactName   = "Exact Flow"
	exactYear   = 2023
	exactFolder = "Exact Flow (2023) [tmdbid-7001]"
	exactVideo  = "Exact Flow (2023).mkv"

	// The folder says "Alien" and TMDB only knows "Aliens": alike, but not enough to match without asking.
	fuzzyTmdb   = domain.TmdbID(7002)
	fuzzyName   = "Aliens"
	fuzzyYear   = 1986
	fuzzyFolder = "Alien (1986)"
	fuzzyVideo  = "Alien (1986).mkv"

	transcodeBacklogPath = "/api/transcode/backlog"
)

// scanned is one folder that a scan linked into the library.
type scanned struct {
	folder string
	title  domain.TitleID
	file   events.FileImported
}

// placeMovie puts a movie folder holding one video in the Movies root folder.
func (s *stack) placeMovie(folder, video string) string {
	s.t.Helper()
	path := filepath.Join(s.movies, folder, video)
	s.writeVideo(path, h264Movie())
	return path
}

// linked waits until a folder's movie is added as LIBRARY_SCAN and its video linked in place.
func (s *stack) linked(tmdb domain.TmdbID, folder string) scanned {
	s.t.Helper()
	added := s.awaitEvent(func(e events.TitleAdded) bool { return e.External.Tmdb == tmdb })
	file := s.awaitEvent(func(e events.FileImported) bool { return e.Title == added.Title })
	return scanned{folder: filepath.Join(s.movies, folder), title: added.Title, file: file}
}

// scannedProblems lists what is wrong if a linked folder didn't follow flow 7 to a queued backlog job.
func (s *stack) scannedProblems(found scanned, video string) []string {
	s.t.Helper()
	var problems []string
	added := s.published(func(e events.TitleAdded) bool { return e.Title == found.title })
	if len(added) != 1 || added[0].Origin != domain.OriginLibraryScan || added[0].ScanFolder != found.folder {
		problems = append(problems, fmt.Sprintf("TitleAdded = %+v, want one LIBRARY_SCAN for %s", added, found.folder))
	}
	matched := s.published(func(e events.ScanFolderMatched) bool { return e.Title == found.title })
	if len(matched) != 1 || matched[0].Folder != found.folder {
		problems = append(problems, fmt.Sprintf("ScanFolderMatched = %+v, want one for %s", matched, found.folder))
	}
	imported := s.published(func(e events.FileImported) bool { return e.Title == found.title })
	if len(imported) != 1 || imported[0].Origin != domain.OriginLibraryScan || imported[0].Download != nil ||
		imported[0].Path != filepath.Join(found.folder, video) {
		problems = append(problems, fmt.Sprintf("FileImported = %+v, want one LIBRARY_SCAN linked in place", imported))
	}
	met := s.published(func(e events.CutoffMet) bool { return e.File == found.file.MediaFile })
	if len(met) != 1 || met[0].Origin != domain.OriginLibraryScan {
		problems = append(problems, fmt.Sprintf("CutoffMet = %+v, want one LIBRARY_SCAN; cutoff %+v", met, s.cutoff(found.title)))
	}
	queued := s.published(func(e events.JobQueued) bool { return e.MediaFile == found.file.MediaFile })
	if len(queued) != 1 || queued[0].Origin != domain.OriginLibraryScan || queued[0].Kind != domain.JobKindTranscode {
		problems = append(problems, fmt.Sprintf("JobQueued = %+v, want one LIBRARY_SCAN transcode", queued))
	}
	return problems
}

// Flow 7: a scan finds two movie folders. The one named with its TMDB ID is matched at once; the one only
// like a TMDB title waits in the review queue until the admin picks the match. Both are linked in place,
// never searched, meet their cutoff and queue transcodes in the backlog behind downloads.
func TestLibraryScanLinksFoldersAndQueuesBacklogTranscodes(t *testing.T) {
	s := newStack(t)
	agent := connectAgent(s.harness, domain.CapEncHEVC10)
	s.drain(agent)
	s.movieOnTMDB(exactTmdb, exactName, exactYear)
	s.movieOnTMDB(fuzzyTmdb, fuzzyName, fuzzyYear)
	s.placeMovie(exactFolder, exactVideo)
	s.placeMovie(fuzzyFolder, fuzzyVideo)

	s.scan()
	exact := s.linked(exactTmdb, exactFolder)

	var reviews []dtos.ScanReviewResponse
	s.eventually("the unsure folder waits for review", func() bool {
		reviews = s.admin.Get[[]dtos.ScanReviewResponse](scanReviewPath, nil)
		return len(reviews) == 1
	})
	review := reviews[0]
	if review.FolderPath != filepath.Join(s.movies, fuzzyFolder) ||
		!slices.ContainsFunc(review.Candidates, func(c dtos.ScanCandidateResponse) bool { return c.TmdbID == fuzzyTmdb }) {
		t.Fatalf("review = %+v, want %s with %s as a candidate", review, fuzzyFolder, fuzzyName)
	}
	if added := s.published(func(e events.TitleAdded) bool { return e.External.Tmdb == fuzzyTmdb }); len(added) != 0 {
		t.Fatalf("the unsure folder was added before review: %+v", added)
	}
	s.send[gusset.None](s.admin, http.StatusOK, http.MethodPost, scanReviewPath+"/"+review.ID+"/match", dtos.MatchScanReviewRequest{TmdbID: fuzzyTmdb})
	fuzzy := s.linked(fuzzyTmdb, fuzzyFolder)

	settledScan := func() []string {
		problems := append(s.scannedProblems(exact, exactVideo), s.scannedProblems(fuzzy, fuzzyVideo)...)
		if searches := s.Events[events.SearchStarted](); len(searches) != 0 {
			problems = append(problems, fmt.Sprintf("searches started: %v, want none", searches))
		}
		if backlog := s.admin.Get[dtos.BacklogResponse](transcodeBacklogPath, nil); backlog.Backlog != 2 {
			problems = append(problems, fmt.Sprintf("backlog = %+v, want both files queued", backlog))
		}
		return problems
	}
	s.settles("the scanned folders", settledScan)

	s.repeat[services.ScanLibrary]()
	s.repeat[services.MatchFolder]()
	s.repeat[services.LinkScanFolder]()
	s.settles("the scanned folders after its jobs ran again", settledScan)
}
