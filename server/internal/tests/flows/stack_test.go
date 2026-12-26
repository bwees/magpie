package flows_test

import (
	"crypto/sha1"
	"encoding/hex"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"magpie/internal/app"
	"magpie/internal/clients"
	"magpie/internal/clients/fakes"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/restart"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/gussettest"
)

const (
	flowIndexerID   = 1
	flowIndexerName = "Flow Indexer"
	moviesCategory  = 2000
	releaseSeeders  = 10
	// topSeeders ranks a release above an otherwise equal one with releaseSeeders.
	topSeeders = 100

	// releaseSize fits the default profile's size limits for a movie of movieRuntime.
	releaseSize     int64 = 4 << 30
	movieRuntime          = 120
	movieLength           = movieRuntime * time.Minute
	movieKbps             = 12000
	movieWidth            = 1920
	movieHeight           = 1080
	hdWidth               = 1280
	hdHeight              = 720
	eightBit              = 8
	tenBit                = 10
	videoExt              = ".mkv"
	magnetPrefix          = "magnet:?xt=urn:btih:"
	magnetNameParam       = "&dn="

	dirMode  = 0o755
	fileMode = 0o644

	requestsPath      = "/api/requests"
	rootFoldersPath   = "/api/library/root-folders"
	libraryScanPath   = "/api/library/scan"
	libraryFilesPath  = "/api/library/files"
	indexerSyncPath   = "/api/acquisition/indexers/sync"
	downloadsPath     = "/api/acquisition/downloads"
	searchesPath      = "/api/acquisition/searches"
	cutoffPath        = "/api/acquisition/cutoff"
	pipelinePath      = "/api/activity/pipeline"
	transcodeJobsPath = "/api/transcode/jobs"
	scanReviewPath    = "/api/catalog/scan-review"
	profilesPath      = "/api/acquisition/profiles"
	qualitiesPath     = "/api/acquisition/qualities"
	titleQuery        = "?title="
	activeQuery       = "?active=true"
)

// stack is the whole app with every external system faked: TMDB, Prowlarr, qBittorrent, ffprobe, Jellyfin
// and OpenSubtitles. Files live on the real disk under a temp dir, with one Movies root folder and the
// download folder next to it, so imports hardlink as they do on one volume.
type stack struct {
	*harness
	tmdb         *fakes.TMDB
	jellyfinAuth *fakes.JellyfinAuth
	prowlarr     *fakes.Prowlarr
	qbit         *fakes.QBittorrent
	prober       *fakes.MediaProber
	jellyfin     *fakes.JellyfinLibrary
	movies       string
	downloadDir  string
}

// newStack boots the app on fakes, signs in the admin, adds the Movies root folder and syncs one indexer.
func newStack(t *testing.T, clientFakes ...any) *stack {
	t.Helper()
	disk := t.TempDir()
	s := &stack{
		tmdb: fakes.NewTMDB(), jellyfinAuth: fakes.NewJellyfinAuth(),
		prowlarr: fakes.NewProwlarr(), qbit: fakes.NewQBittorrent(),
		prober: fakes.NewMediaProber(), jellyfin: fakes.NewJellyfinLibrary(),
		movies: filepath.Join(disk, "movies"), downloadDir: filepath.Join(disk, "downloads"),
	}
	for _, dir := range []string{s.movies, s.downloadDir} {
		if err := os.MkdirAll(dir, dirMode); err != nil {
			t.Fatal(err)
		}
	}
	s.prowlarr.AddIndexer(domain.ProwlarrIndexer{
		ID: flowIndexerID, Name: flowIndexerName, Privacy: domain.PrivacyPublic,
		Caps: &domain.TorznabCaps{
			MovieSearch: true, MovieParams: []domain.TorznabParam{domain.ParamTMDB, domain.ParamQuery},
			Categories: []int{moviesCategory},
		},
	})
	location := fakes.NewDownloadLocation()
	location.Set(s.downloadDir)

	s.harness = start(t, app.New(&restart.Request{}), append([]any{
		s.jellyfinAuth, s.tmdb, s.prowlarr, s.qbit, location, s.prober, s.jellyfin, fakes.NewOpenSubtitles(), fakes.NewSyncer(),
	}, clientFakes...)...)
	s.signInAsAdmin()

	s.send[dtos.RootFolderResponse](s.admin, http.StatusCreated, http.MethodPost, rootFoldersPath, dtos.AddRootFolderRequest{Kind: domain.MediaKindMovie, Path: s.movies})
	s.send[gusset.None](s.admin, http.StatusOK, http.MethodPost, indexerSyncPath, nil)
	return s
}

func (s *stack) request(user *gussettest.Client, tmdb domain.TmdbID) dtos.RequestResponse {
	s.t.Helper()
	return s.send[dtos.RequestResponse](user, http.StatusCreated, http.MethodPost, requestsPath, dtos.CreateRequestRequest{Kind: domain.MediaKindMovie, TmdbID: tmdb, Scope: domain.ScopeMovie})
}

// movieOnTMDB makes TMDB know a two-hour English movie released digitally in year.
func (s *stack) movieOnTMDB(id domain.TmdbID, name string, year int) {
	released := time.Date(year, time.March, 1, 0, 0, 0, 0, time.UTC)
	s.tmdb.PutMovie(clients.TmdbMovie{
		ID: id, Title: name, OriginalLanguage: english, ReleaseDate: &released, RuntimeMinutes: movieRuntime,
		ReleaseDates: []clients.TmdbReleaseDate{{Type: clients.TmdbReleaseDigital, Date: released}},
	})
}

// titleAdded waits for Catalog to add the movie and returns the title's ID.
func (s *stack) titleAdded(tmdb domain.TmdbID) domain.TitleID {
	s.t.Helper()
	return s.awaitEvent(func(e events.TitleAdded) bool { return e.External.Tmdb == tmdb }).Title
}

// release is a movie release offered as a magnet.
func (s *stack) release(name string, seeders int) domain.TorznabItem {
	hash := sha1.Sum([]byte(name))
	return domain.TorznabItem{
		GUID: name, Title: name, MagnetURI: magnetPrefix + hex.EncodeToString(hash[:]) + magnetNameParam + url.QueryEscape(name),
		SizeBytes: releaseSize, Seeders: seeders, PublishedAt: s.Now(), Categories: []int{moviesCategory},
		DownloadVolumeFactor: 1, UploadVolumeFactor: 1,
	}
}

// answer makes the indexer answer every search with items.
func (s *stack) answer(items ...domain.TorznabItem) {
	s.prowlarr.SetResults(flowIndexerID, items...)
}

// grabbed waits for Acquisition to grab the release.
func (s *stack) grabbed(item domain.TorznabItem) events.ReleaseGrabbed {
	s.t.Helper()
	return s.awaitEvent(func(e events.ReleaseGrabbed) bool { return e.Release == item.Title })
}

func hashOf(item domain.TorznabItem) string {
	return fakes.HashOf(clients.TorrentRequest{Magnet: item.MagnetURI})
}

// poll moves the clock to the next download poll and waits for the work that it causes.
func (s *stack) poll() {
	s.t.Helper()
	s.Advance(domain.ActivePollInterval)
}

func (s *stack) downloadState(id domain.DownloadID) domain.DownloadState {
	s.t.Helper()
	list := s.admin.Get[[]dtos.DownloadResponse](downloadsPath, nil)
	i := slices.IndexFunc(list, func(d dtos.DownloadResponse) bool { return d.ID == id })
	if i < 0 {
		s.t.Fatalf("download %s is not listed: %+v", id, list)
	}
	return list[i].State
}

// torrentFiles lists the files of a release's torrent, each under the release's folder.
func torrentFiles(item domain.TorznabItem, names ...string) []clients.TorrentFile {
	files := make([]clients.TorrentFile, 0, len(names))
	for i, name := range names {
		files = append(files, clients.TorrentFile{Index: i, Path: item.Title + "/" + name, Size: releaseSize, Priority: 1})
	}
	return files
}

// receiveMetadata gives the magnet its file list, as qBittorrent does once peers send it.
func (s *stack) receiveMetadata(item domain.TorznabItem, files ...clients.TorrentFile) {
	s.qbit.SetFiles(hashOf(item), files...)
}

// videoOf is the video file a release's torrent holds unless a test names another.
func videoOf(item domain.TorznabItem) string {
	return item.Title + videoExt
}

// finishTorrent writes the release's video and extra files to the download folder and marks the torrent done.
func (s *stack) finishTorrent(item domain.TorznabItem, info domain.MediaInfo, video string, extras ...string) {
	s.t.Helper()
	content := filepath.Join(s.downloadDir, item.Title)
	s.writeVideo(filepath.Join(content, video), info)
	for _, extra := range extras {
		writeFile(s.t, filepath.Join(content, extra), []byte(extra))
	}
	s.qbit.Update(hashOf(item), func(t *clients.Torrent) {
		t.Progress, t.Status, t.ContentPath = 1, domain.TorrentUploading, content
	})
}

// startDownload passes the grabbed release's metadata check with clean files.
func (s *stack) startDownload(item domain.TorznabItem, files ...string) events.ReleaseGrabbed {
	s.t.Helper()
	grab := s.grabbed(item)
	s.receiveMetadata(item, torrentFiles(item, files...)...)
	s.poll()
	s.poll() // the state is the one that a poll saw, and the first poll only starts the check
	if state := s.downloadState(grab.Download); state != domain.DownloadStateDownloading {
		s.t.Fatalf("download = %s, want DOWNLOADING", state)
	}
	return grab
}

// download runs a grabbed release, its video and extra files, to its import.
func (s *stack) download(item domain.TorznabItem, info domain.MediaInfo, extras ...string) events.FileImported {
	s.t.Helper()
	return s.downloadNamed(item, info, videoOf(item), extras...)
}

// downloadNamed is download for a release whose video has another name.
func (s *stack) downloadNamed(item domain.TorznabItem, info domain.MediaInfo, video string, extras ...string) events.FileImported {
	s.t.Helper()
	grab := s.startDownload(item, append([]string{video}, extras...)...)
	s.finishTorrent(item, info, video, extras...)
	s.poll()
	return s.imported(grab.Download)
}

// imported waits for Library to import the download.
func (s *stack) imported(download domain.DownloadID) events.FileImported {
	s.t.Helper()
	return s.awaitEvent(func(e events.FileImported) bool {
		return e.Download != nil && *e.Download == download
	})
}

// writeVideo puts a video on disk and tells the fake ffprobe what it holds.
func (s *stack) writeVideo(path string, info domain.MediaInfo) {
	s.t.Helper()
	writeFile(s.t, path, []byte("video "+path))
	s.prober.Set(path, info)
}

func writeFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, fileMode); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// h264Movie is a two-hour 1080p H.264 movie at a bitrate worth transcoding, with English audio.
func h264Movie() domain.MediaInfo {
	return domain.MediaInfo{
		Container: "matroska", Duration: domain.Duration(movieLength), BitrateKbps: movieKbps, Width: movieWidth, Height: movieHeight,
		HDR: domain.HDRNone,
		Streams: []domain.Stream{
			{Index: 0, Kind: domain.StreamVideo, Codec: "h264", BitDepth: eightBit},
			{Index: 1, Kind: domain.StreamAudio, Codec: "aac", Language: english},
		},
	}
}

// hevcOf is how ffprobe reads a good HEVC 10-bit transcode of info.
func hevcOf(info domain.MediaInfo) domain.MediaInfo {
	info.Streams = slices.Clone(info.Streams)
	info.Streams[0] = domain.Stream{Index: 0, Kind: domain.StreamVideo, Codec: domain.VideoCodecHEVC, BitDepth: tenBit}
	return info
}

// scan asks Library to walk the root folders, as Settings → Library → Scan does.
func (s *stack) scan() {
	s.t.Helper()
	s.send[gusset.None](s.admin, http.StatusAccepted, http.MethodPost, libraryScanPath, nil)
}

func (s *stack) libraryFile(id domain.MediaFileID) dtos.MediaFileResponse {
	s.t.Helper()
	return s.admin.Get[dtos.MediaFileResponse](libraryFilesPath+"/"+string(id), nil)
}

func (s *stack) cutoff(title domain.TitleID) []dtos.CutoffStatusResponse {
	s.t.Helper()
	return s.admin.Get[[]dtos.CutoffStatusResponse](cutoffPath+titleQuery+string(title), nil)
}

func (s *stack) transcodeJob(id domain.JobID) dtos.JobResponse {
	s.t.Helper()
	list := s.admin.Get[dtos.JobListResponse](transcodeJobsPath, nil)
	i := slices.IndexFunc(list.Jobs, func(j dtos.JobResponse) bool { return j.ID == string(id) })
	if i < 0 {
		s.t.Fatalf("job %s is not listed: %+v", id, list.Jobs)
	}
	return list.Jobs[i]
}

func (s *stack) awaitJobState(id domain.JobID, state domain.JobState) {
	s.t.Helper()
	s.eventually("job "+string(id)+" is "+string(state), func() bool { return s.transcodeJob(id).State == state })
}

// drain stops new offers to the agent, as the admin's Drain toggle does. The agent keeps its capabilities.
func (s *stack) drain(agent *fakeAgent) {
	s.t.Helper()
	s.eventually("the agent is registered", func() bool {
		agents := s.admin.Get[[]dtos.AgentResponse](agentsPath, nil)
		return slices.ContainsFunc(agents, func(a dtos.AgentResponse) bool { return a.ID == string(agent.id) })
	})
	body := dtos.UpdateAgentRequest{Mode: domain.TransferDownloadFirst, Draining: true}
	s.send[gusset.None](s.admin, http.StatusOK, http.MethodPatch, agentsPath+"/"+string(agent.id), body)
}

// Size limits for a quality group added to a profile, in MB per minute of runtime.
const (
	groupMinMBPerMin       = 10
	groupPreferredMBPerMin = 1999
	groupMaxMBPerMin       = 2000
)

// editDefaultProfile changes the 1080p profile every new title gets, as Settings → Quality does.
func (s *stack) editDefaultProfile(change func(*dtos.ProfileRequest)) {
	s.t.Helper()
	summaries := s.admin.Get[[]dtos.ProfileSummaryResponse](profilesPath, nil)
	i := slices.IndexFunc(summaries, func(p dtos.ProfileSummaryResponse) bool { return p.Preset == domain.Preset1080p })
	if i < 0 {
		s.t.Fatalf("profiles = %+v, want the 1080p preset", summaries)
	}
	path := profilesPath + "/" + string(summaries[i].ID)
	p := s.admin.Get[dtos.ProfileResponse](path, nil)
	req := dtos.ProfileRequest{
		Name: p.Name, UpgradeAllowed: p.UpgradeAllowed, Cutoff: p.Cutoff, MinFormatScore: p.MinFormatScore,
		CutoffFormatScore: p.CutoffFormatScore, MinUpgradeFormatScore: p.MinUpgradeFormatScore, PropersMode: p.PropersMode,
		FormatScores: []dtos.FormatScoreRequest{},
	}
	for _, score := range p.FormatScores {
		req.FormatScores = append(req.FormatScores, dtos.FormatScoreRequest{FormatID: score.FormatID, Score: score.Score})
	}
	for _, item := range p.Items {
		out := dtos.ProfileItemRequest{
			Allowed: item.Allowed, MinMBPerMin: item.MinMBPerMin, PreferredMBPerMin: item.PreferredMBPerMin, MaxMBPerMin: item.MaxMBPerMin,
		}
		if item.Group != nil {
			out.GroupName = item.Group.Name
		}
		for _, q := range item.Qualities {
			out.QualityIDs = append(out.QualityIDs, q.ID)
		}
		req.Items = append(req.Items, out)
	}
	change(&req)
	s.send[gusset.None](s.admin, http.StatusOK, http.MethodPut, path, req)
}

// qualityGroup is an allowed profile item holding every quality at one resolution.
func (s *stack) qualityGroup(name string, resolution int) dtos.ProfileItemRequest {
	s.t.Helper()
	group := dtos.ProfileItemRequest{
		GroupName: name, Allowed: true,
		MinMBPerMin: groupMinMBPerMin, PreferredMBPerMin: groupPreferredMBPerMin, MaxMBPerMin: groupMaxMBPerMin,
	}
	for _, q := range s.admin.Get[[]dtos.QualityResponse](qualitiesPath, nil) {
		if q.Resolution == resolution {
			group.QualityIDs = append(group.QualityIDs, q.ID)
		}
	}
	return group
}

// searchByHand runs the title page's interactive search and returns it once every indexer answered.
func (s *stack) searchByHand(title domain.TitleID) dtos.SearchResponse {
	s.t.Helper()
	started := s.send[dtos.SearchResponse](s.admin, http.StatusCreated, http.MethodPost, searchesPath, dtos.StartSearchRequest{Title: title, Interactive: true})
	var search dtos.SearchResponse
	s.eventually("the interactive search completes", func() bool {
		search = s.admin.Get[dtos.SearchResponse](searchesPath+"/"+string(started.SearchID), nil)
		return search.Completed
	})
	return search
}
