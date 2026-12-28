package flows_test

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"magpie/internal/clients"
	"magpie/internal/clients/fakes"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/seeds"
	"magpie/internal/services"

	"github.com/bwees/gusset/gussettest"
)

const (
	seerrPath     = "/api/v1"
	severanceTmdb = domain.TmdbID(95396)
)

type seerrFlow struct{ *requestFlow }

func newSeerrFlow(t *testing.T) *seerrFlow {
	t.Helper()
	f := &seerrFlow{newRequestFlow(t, fakes.NewJellyfinFilter())}
	f.tmdb.PutAnswer("/trending/all/day", fmt.Sprintf(`{"page":1,"total_pages":3,"results":[
		{"id":%d,"media_type":"movie","title":"Dune: Part Two","backdrop_path":"/sand.jpg"},
		{"id":%d,"media_type":"tv","name":"Severance"},
		{"id":5,"media_type":"person","name":"Someone"}]}`, duneTmdb, severanceTmdb))
	f.tmdb.PutAnswer("/discover/movie", fmt.Sprintf(`{"results":[{"id":%d,"title":"Conclave"}]}`, conclaveTmdb))
	f.tmdb.PutAnswer("/collection/726871", fmt.Sprintf(`{"id":726871,"parts":[{"id":%d,"media_type":"movie"}]}`, duneTmdb))
	f.tmdb.PutAnswer("/person/7/combined_credits", fmt.Sprintf(`{"cast":[{"id":%d,"media_type":"movie","vote_count":9}],"crew":[]}`, duneTmdb))
	f.tmdb.PutAnswer(fmt.Sprintf("/tv/%d", severanceTmdb), `{"id":95396,"name":"Severance",
		"seasons":[{"season_number":0,"episode_count":2},{"season_number":1,"episode_count":9}],
		"external_ids":{"tvdb_id":371980},"created_by":[{"id":7,"name":"Dan","profile_path":"/dan.jpg"}],
		"content_ratings":{"results":[{"iso_3166_1":"US","rating":"TV-MA"}]},"videos":{"results":[{"key":"abc"}]}}`)
	f.tmdb.PutAnswer(fmt.Sprintf("/movie/%d", duneTmdb), `{"id":693134,"belongs_to_collection":{"id":726871},
		"release_dates":{"results":[{"iso_3166_1":"US","release_dates":[{"certification":"PG-13"}]}]}}`)
	return f
}

// connect signs in as a Seerr client does.
func (f *seerrFlow) connect(name, password string) *gussettest.Client {
	f.t.Helper()
	client := f.browser()
	f.send[dtos.SeerrUser](client, http.StatusOK, http.MethodPost, seerrPath+"/auth/jellyfin", dtos.SeerrSignInRequest{Username: name, Password: password})
	return client
}

func (f *seerrFlow) refuse(client *gussettest.Client, status int, method, path string, in any) {
	f.t.Helper()
	if rec := client.Do(method, seerrPath+path, in); rec.Code != status {
		f.t.Errorf("%s %s = %d, want %d: %s", method, path, rec.Code, status, rec.Body)
	}
}

// connectAdmin is bob after the local admin promoted him.
func (f *seerrFlow) connectAdmin() *gussettest.Client {
	f.t.Helper()
	me := f.bob.Get[dtos.MeResponse](mePath, nil)
	role := domain.RoleAdmin
	f.send[dtos.UserResponse](f.admin, http.StatusOK, http.MethodPatch, usersPath+"/"+string(me.ID), dtos.UpdateUserRequest{UserChange: domain.UserChange{Role: &role}})
	return f.connect(otherRequesterName, otherPassword)
}

func (f *seerrFlow) askForDune(client *gussettest.Client) dtos.SeerrRequest {
	f.t.Helper()
	return f.send[dtos.SeerrRequest](client, http.StatusCreated, http.MethodPost, seerrPath+"/request", dtos.SeerrNewRequest{MediaType: dtos.SeerrMovie, MediaID: duneTmdb})
}

type seerrCard struct {
	MediaType    string               `json:"mediaType"`
	BackdropPath string               `json:"backdropPath"`
	MediaInfo    *dtos.SeerrMediaInfo `json:"mediaInfo"`
}

type seerrCards struct {
	TotalPages int         `json:"totalPages"`
	Results    []seerrCard `json:"results"`
	Parts      []seerrCard `json:"parts"`
	Cast       []seerrCard `json:"cast"`
}

func TestSeerrClientSignsInWithAPassword(t *testing.T) {
	f := newSeerrFlow(t)
	f.refuse(f.browser(), http.StatusUnauthorized, http.MethodPost, "/auth/jellyfin", dtos.SeerrSignInRequest{Username: requesterName, Password: "wrong"})

	alice := f.connect(requesterName, requesterPassword)
	me := alice.Get[dtos.SeerrUser](seerrPath+"/auth/me", nil)
	if me.JellyfinUserID == nil || *me.JellyfinUserID != "jf-alice" || me.ID <= 0 || me.Permissions&dtos.SeerrAdmin != 0 {
		t.Errorf("me = %+v, want alice as a requester", me)
	}
	if admin := f.connectAdmin().Get[dtos.SeerrUser](seerrPath+"/auth/me", nil); admin.Permissions&dtos.SeerrAdmin == 0 {
		t.Errorf("admin = %+v, want the admin bit", admin)
	}

	f.send[map[string]string](alice, http.StatusOK, http.MethodPost, seerrPath+"/auth/logout", nil)
	if ended := f.send[dtos.SeerrError](alice, http.StatusForbidden, http.MethodGet, seerrPath+"/auth/me", nil); ended.Reason == "" {
		t.Errorf("ended session = %+v, want the error field, which makes clients sign in again", ended)
	}
}

func TestSeerrClientLearnsThatSetupIsNotComplete(t *testing.T) {
	h := boot(t, fakes.NewJellyfinAuth())
	settings := func() dtos.SeerrPublicSettings {
		return h.browser().Get[dtos.SeerrPublicSettings](seerrPath+"/settings/public", nil)
	}
	if before := settings(); before.Initialized {
		t.Errorf("before the setup = %+v", before)
	}
	h.signInAsAdmin()
	if after := settings(); !after.Initialized || after.MediaServerType != dtos.SeerrMediaServerJellyfin {
		t.Errorf("after the setup = %+v", after)
	}
}

func TestSeerrClientSignsInWithQuickConnect(t *testing.T) {
	f := newSeerrFlow(t)
	const quickConnect = "/auth/jellyfin/quickconnect"
	client := f.browser()
	started := f.send[dtos.SeerrQuickConnectCode](client, http.StatusOK, http.MethodPost, seerrPath+quickConnect+"/initiate", nil)
	secret := dtos.SeerrQuickConnectRequest{Secret: started.Secret}

	f.refuse(client, http.StatusNotFound, http.MethodPost, quickConnect+"/authenticate", secret)
	if err := f.jellyfinAuth.ApproveQuickConnect(f.jellyfinAuth.SecretForCode(started.Code), requesterName); err != nil {
		t.Fatal(err)
	}
	f.send[dtos.SeerrUser](client, http.StatusOK, http.MethodPost, seerrPath+quickConnect+"/authenticate", secret)
	if me := client.Get[dtos.SeerrUser](seerrPath+"/auth/me", nil); *me.JellyfinUserID != "jf-alice" {
		t.Errorf("me = %+v, want alice", me)
	}
}

func TestSeerrRequestIsDecidedByAnAdmin(t *testing.T) {
	f := newSeerrFlow(t)
	alice, admin := f.connect(requesterName, requesterPassword), f.connectAdmin()

	asked := f.askForDune(alice)
	if asked.Status != dtos.SeerrRequestPending || asked.Media.Status != dtos.SeerrMediaPending || asked.Media.TmdbID != duneTmdb {
		t.Fatalf("asked = %+v, want a pending request", asked)
	}
	f.refuse(alice, http.StatusConflict, http.MethodPost, "/request", dtos.SeerrNewRequest{MediaType: dtos.SeerrMovie, MediaID: duneTmdb})
	path := fmt.Sprintf("/request/%d", asked.ID)
	f.refuse(alice, http.StatusForbidden, http.MethodPost, path+"/approve", nil)
	f.refuse(alice, http.StatusNotFound, http.MethodPut, path, dtos.SeerrNewRequest{MediaType: dtos.SeerrMovie})
	if count := admin.Get[dtos.SeerrRequestCount](seerrPath+"/request/count", nil); count.Pending != 1 {
		t.Errorf("pending = %d, want 1", count.Pending)
	}

	f.send[dtos.SeerrRequest](admin, http.StatusOK, http.MethodPost, seerrPath+path+"/approve", nil)
	f.Settle()
	own := alice.Get[dtos.SeerrRequestPage](fmt.Sprintf("%s/user/%d/requests?take=20", seerrPath, asked.RequestedBy.ID), nil)
	if len(own.Results) != 1 || own.Results[0].Status != dtos.SeerrRequestApproved || own.Results[0].Media.Status != dtos.SeerrMediaProcessing {
		t.Errorf("own requests = %+v, want the approved one", own)
	}
	f.refuse(admin, http.StatusConflict, http.MethodPost, path+"/approve", nil)
	f.refuse(alice, http.StatusConflict, http.MethodDelete, path, nil)
}

func TestSeerrRequestIsWithdrawn(t *testing.T) {
	f := newSeerrFlow(t)
	alice, admin := f.connect(requesterName, requesterPassword), f.connectAdmin()
	withdraw := func(client *gussettest.Client, request dtos.SeerrRequest) {
		t.Helper()
		if rec := client.Do(http.MethodDelete, fmt.Sprintf("%s/request/%d", seerrPath, request.ID), nil); rec.Code != http.StatusNoContent {
			t.Fatalf("withdraw = %d: %s", rec.Code, rec.Body)
		}
	}
	list := func() dtos.SeerrRequestPage {
		return admin.Get[dtos.SeerrRequestPage](seerrPath+"/request?take=1&filter=all&sort=added", nil)
	}

	withdraw(alice, f.askForDune(alice))
	if page := list(); page.PageInfo.Results != 0 {
		t.Errorf("requests after the requester withdrew = %+v, want none", page)
	}
	withdraw(admin, f.askForDune(alice))
	if page := list(); len(page.Results) != 1 || page.Results[0].Status != dtos.SeerrRequestDeclined {
		t.Errorf("requests after an admin removed one = %+v, want it declined", page)
	}
}

func TestSeerrListsCarryTheStandingOfEachTitle(t *testing.T) {
	f := newSeerrFlow(t)
	alice := f.connect(requesterName, requesterPassword)
	f.askForDune(alice)

	trending := alice.Get[seerrCards](seerrPath+"/discover/trending?page=1&language=en", nil)
	if trending.TotalPages != 3 || len(trending.Results) != 3 || trending.Results[0].BackdropPath != "/sand.jpg" || trending.Results[1].MediaInfo != nil {
		t.Fatalf("trending = %+v", trending)
	}
	for name, dune := range map[string]seerrCard{
		"trending":   trending.Results[0],
		"collection": alice.Get[seerrCards](seerrPath+"/collection/726871", nil).Parts[0],
		"credits":    alice.Get[seerrCards](seerrPath+"/person/7/combined_credits", nil).Cast[0],
	} {
		if dune.MediaInfo == nil || dune.MediaInfo.Status != dtos.SeerrMediaPending || len(dune.MediaInfo.Requests) != 1 {
			t.Errorf("dune in %s = %+v, want its pending request", name, dune.MediaInfo)
		}
	}
	if upcoming := alice.Get[seerrCards](seerrPath+"/discover/movies/upcoming", nil); upcoming.Results[0].MediaType != "movie" {
		t.Errorf("upcoming = %+v, want the type that TMDB leaves out", upcoming)
	}
	if files := alice.Get[[]string](seerrPath+"/backdrops", nil); !slices.Equal(files, []string{"sand.jpg"}) {
		t.Errorf("backdrops = %v", files)
	}
}

func TestSeerrTitleDetails(t *testing.T) {
	f := newSeerrFlow(t)
	f.send[dtos.RequestResponse](f.alice, http.StatusCreated, http.MethodPost, requestsPath, dtos.CreateRequestRequest{Kind: domain.MediaKindSeries, TmdbID: severanceTmdb, Scope: domain.ScopeAllSeasons})
	alice := f.connect(requesterName, requesterPassword)

	series := alice.Do(http.MethodGet, fmt.Sprintf("%s/tv/%d?language=en", seerrPath, severanceTmdb), nil).Body.String()
	movie := alice.Do(http.MethodGet, fmt.Sprintf("%s/movie/%d", seerrPath, duneTmdb), nil).Body.String()
	for want, in := range map[string]string{
		`"externalIds":{"tvdbId":371980}`:                               series,
		`"episodeCount":9,"seasonNumber":1`:                             series,
		`"relatedVideos":[{"key":"abc"}]`:                               series,
		`"createdBy":[{"id":7,"name":"Dan","profile_path":"/dan.jpg"}]`: series,
		`"contentRatings":{"results":[{"iso_3166_1":"US"`:               series,
		`"collection":{"id":726871}`:                                    movie,
		`"release_dates":[{"certification":"PG-13"}]`:                   movie,
	} {
		if !strings.Contains(in, want) {
			t.Errorf("%s is not in %s", want, in)
		}
	}

	var got struct {
		MediaInfo dtos.SeerrMediaInfo `json:"mediaInfo"`
	}
	if err := json.Unmarshal([]byte(series), &got); err != nil {
		t.Fatal(err)
	}
	want := []dtos.SeerrSeasonRequest{{SeasonNumber: 1, Status: dtos.SeerrRequestPending}}
	if len(got.MediaInfo.Requests) != 1 || !slices.Equal(got.MediaInfo.Requests[0].Seasons, want) {
		t.Errorf("requests = %+v, want every season but the specials", got.MediaInfo.Requests)
	}
	f.refuse(alice, http.StatusInternalServerError, http.MethodGet, "/movie/1", nil)
}

func TestSeerrAvailabilityFollowsTheLibrary(t *testing.T) {
	f := newSeerrFlow(t)
	const profile = domain.ProfileID("1080p")
	series, movie := domain.NewID[domain.TitleID](), domain.NewID[domain.TitleID]()
	catalog, library := seeds.NewCatalog(t, f.DB()), seeds.NewLibrary(t, f.DB())
	catalog.PutTitle(domain.Title{ID: movie, Kind: domain.MediaKindMovie, External: domain.ExternalIDs{Tmdb: duneTmdb}, Profile: profile, Monitored: true})
	catalog.PutTitle(domain.Title{ID: series, Kind: domain.MediaKindSeries, External: domain.ExternalIDs{Tmdb: severanceTmdb}, Profile: profile, Monitored: true})
	refs := map[string]domain.EpisodeRef{}
	for _, episode := range []struct {
		season, number int
		monitored      bool
	}{{0, 1, false}, {1, 1, false}, {2, 1, true}, {2, 2, true}, {3, 1, true}, {4, 1, true}, {4, 2, false}, {5, 1, false}, {5, 2, false}} {
		id := domain.NewID[domain.EpisodeID]()
		catalog.PutEpisode(domain.Episode{ID: id, Title: series, Season: episode.season, Number: episode.number, Monitored: episode.monitored})
		refs[fmt.Sprint(episode.season, episode.number)] = domain.EpisodeRef{Episode: id, Season: episode.season, Number: episode.number}
	}
	library.Put(domain.MediaFile{ID: domain.NewID[domain.MediaFileID](), Title: movie, RootFolder: f.movies, Path: "dune.mkv", Available: true}, "")
	library.Put(domain.MediaFile{ID: domain.NewID[domain.MediaFileID](), Title: series, RootFolder: f.movies, Path: "severance.mkv", Available: true,
		Episodes: []domain.EpisodeRef{refs["1 1"], refs["2 1"], refs["5 1"]}}, "")

	alice := f.connect(requesterName, requesterPassword)
	standing := func() (dune, severance *dtos.SeerrMediaInfo) {
		cards := alice.Get[seerrCards](seerrPath+"/discover/trending", nil).Results
		return cards[0].MediaInfo, cards[1].MediaInfo
	}
	dune, severance := standing()
	if dune == nil || dune.Status != dtos.SeerrMediaAvailable {
		t.Errorf("dune = %+v, want it available", dune)
	}
	want := []dtos.SeerrMediaStatus{dtos.SeerrMediaUnknown, dtos.SeerrMediaAvailable, dtos.SeerrMediaPartiallyAvailable, dtos.SeerrMediaProcessing, dtos.SeerrMediaUnknown, dtos.SeerrMediaPartiallyAvailable}
	if severance == nil || severance.Status != dtos.SeerrMediaPartiallyAvailable || len(severance.Seasons) != len(want) {
		t.Fatalf("severance = %+v, want it partially available", severance)
	}
	for number, status := range want {
		if severance.Seasons[number].Status != status {
			t.Errorf("season %d = %d, want %d", number, severance.Seasons[number].Status, status)
		}
	}

	f.send[dtos.MeResponse](f.alice, http.StatusOK, http.MethodPut, mePath+"/preferences", dtos.PreferencesRequest{OnlyOwnTitles: true})
	me := f.alice.Get[dtos.MeResponse](mePath, nil)
	f.send[dtos.UserResponse](f.admin, http.StatusOK, http.MethodPatch, usersPath+"/"+string(me.ID), dtos.UpdateUserRequest{UserChange: domain.UserChange{ViewOthersRequests: new(true)}})
	f.askForDune(f.connect(otherRequesterName, otherPassword))
	if dune, _ := standing(); dune != nil {
		t.Errorf("dune = %+v for a user who sees only their own titles, want it free to request", dune)
	}
	if page := alice.Get[dtos.SeerrRequestPage](seerrPath+"/request", nil); page.PageInfo.Results != 1 {
		t.Errorf("requests = %+v, want bob's", page)
	}
}

func TestSeerrTitleIsFreeAgainAfterItsRemoval(t *testing.T) {
	f := newSeerrFlow(t)
	alice := f.connect(requesterName, requesterPassword)
	old := f.askForDune(alice)
	approveNewest := func() domain.TitleID {
		t.Helper()
		request := f.admin.Get[dtos.RequestListResponse](requestsPath, nil).Items[0].ID
		f.approve(request)
		f.Settle()
		return *f.admin.Get[dtos.RequestResponse](requestsPath+"/"+string(request), nil).TitleID
	}
	title := approveNewest()

	if rec := f.admin.Do(http.MethodDelete, "/api/catalog/titles/"+string(title), nil); rec.Code != http.StatusOK {
		t.Fatalf("remove the title = %d: %s", rec.Code, rec.Body)
	}
	f.Settle()
	if dune := alice.Get[seerrCards](seerrPath+"/discover/trending", nil).Results[0]; dune.MediaInfo != nil {
		t.Errorf("dune = %+v, want it free to request", dune.MediaInfo)
	}

	f.askForDune(alice)
	replacement := approveNewest()
	seeds.NewLibrary(t, f.DB()).Put(domain.MediaFile{ID: domain.NewID[domain.MediaFileID](), Title: replacement, RootFolder: f.movies, Path: "dune.mkv", Available: true}, "")
	for _, request := range alice.Get[dtos.SeerrRequestPage](seerrPath+"/request", nil).Results {
		if isAvailable := request.Media.Status == dtos.SeerrMediaAvailable; isAvailable == (request.ID == old.ID) {
			t.Errorf("request = %+v with media %+v, want only the new one available", request, request.Media)
		}
	}
}

func TestSeerrTitlesTellHowTheirDownloadGoes(t *testing.T) {
	const torrentSize = releaseSize + 1<<20
	f := newSeerrFlow(t)
	release := f.release("Dune.Part.Two.2024.1080p.WEB-DL.DDP5.1.H.264-GRP", releaseSeeders)
	f.answer(release)
	alice, admin := f.connect(requesterName, requesterPassword), f.connectAdmin()
	asked := f.askForDune(alice)
	f.send[dtos.SeerrRequest](admin, http.StatusOK, http.MethodPost, fmt.Sprintf("%s/request/%d/approve", seerrPath, asked.ID), nil)
	grab := f.startDownload(release, videoOf(release))
	f.qbit.Update(hashOf(release), func(torrent *clients.Torrent) {
		torrent.Progress, torrent.ETA, torrent.SizeBytes = 0.75, 26*time.Hour+12*time.Minute, torrentSize
	})
	f.poll()

	path := fmt.Sprintf("%s/movie/%d", seerrPath, duneTmdb)
	want := dtos.SeerrDownload{
		DownloadID: grab.Download, MediaType: dtos.SeerrMovie, Status: dtos.SeerrDownloadLoading,
		Size: torrentSize, SizeLeft: torrentSize / 4, TimeLeft: "1.02:12:00",
	}
	for name, media := range map[string]*dtos.SeerrMediaInfo{
		"page":     alice.Get[seerrCard](path, nil).MediaInfo,
		"trending": alice.Get[seerrCards](seerrPath+"/discover/trending", nil).Results[0].MediaInfo,
		"request":  alice.Get[dtos.SeerrRequestPage](seerrPath+"/request", nil).Results[0].Media,
	} {
		if !slices.Equal(media.DownloadStatus, []dtos.SeerrDownload{want}) {
			t.Errorf("downloads in the %s = %+v, want %+v", name, media.DownloadStatus, want)
		}
	}
	if page := alice.Do(http.MethodGet, path, nil).Body.String(); strings.Contains(page, release.Title) {
		t.Errorf("%s names the release to a requester", page)
	}

	f.qbit.Update(hashOf(release), func(torrent *clients.Torrent) { torrent.Status = domain.TorrentQueuedDL })
	f.poll()
	if got := alice.Get[seerrCard](path, nil).MediaInfo.DownloadStatus[0].Status; got != dtos.SeerrDownloadQueued {
		t.Errorf("status of a queued torrent = %s", got)
	}

	f.finishTorrent(release, h264Movie(), videoOf(release))
	f.poll()
	f.awaitEvent(func(e events.FileImported) bool { return e.Title == grab.Title })
	f.Settle()
	if dune := alice.Get[seerrCard](path, nil).MediaInfo; dune.Status != dtos.SeerrMediaAvailable || len(dune.DownloadStatus) != 0 {
		t.Errorf("dune after the import = %+v, want it available without a download", dune)
	}
}

func TestSeerrSeasonDownloadIsListedForEachEpisode(t *testing.T) {
	f := newSeerrFlow(t)
	series, download := domain.NewID[domain.TitleID](), domain.NewID[domain.DownloadID]()
	catalog := seeds.NewCatalog(t, f.DB())
	catalog.PutTitle(domain.Title{ID: series, Kind: domain.MediaKindSeries, External: domain.ExternalIDs{Tmdb: severanceTmdb}, Profile: "1080p", Monitored: true})
	episodes := []domain.EpisodeID{}
	for number, name := range []string{"Good News About Hell", "Half Loop", "In Perpetuity"} {
		id := domain.NewID[domain.EpisodeID]()
		catalog.PutEpisode(domain.Episode{ID: id, Title: series, Season: 1, Number: number + 1, Name: name, Monitored: true})
		episodes = append(episodes, id)
	}
	seeds.NewAcquisition(t, f.DB()).PutDownload(domain.Download{ID: download, Title: series, Episodes: episodes[:2], State: domain.DownloadStateCompleted, Progress: 1, GrabbedAt: f.Now()})

	page := f.connect(requesterName, requesterPassword).Get[seerrCard](fmt.Sprintf("%s/tv/%d", seerrPath, severanceTmdb), nil)
	listed := []dtos.SeerrEpisode{}
	for _, entry := range page.MediaInfo.DownloadStatus {
		if entry.DownloadID != download || entry.Status != dtos.SeerrDownloadCompleted {
			t.Errorf("entry = %+v, want the completed download", entry)
		}
		listed = append(listed, *entry.Episode)
	}
	want := []dtos.SeerrEpisode{{SeasonNumber: 1, EpisodeNumber: 1, Title: "Good News About Hell"}, {SeasonNumber: 1, EpisodeNumber: 2, Title: "Half Loop"}}
	if !slices.Equal(listed, want) {
		t.Errorf("episodes = %+v, want %+v", listed, want)
	}
}

// The Everyfin plugin holds one key, and asks for each Jellyfin user with their number.
func TestSeerrKeyActsForAJellyfinUser(t *testing.T) {
	f := newSeerrFlow(t)
	const (
		carolID, davidID = "a1b2c3d4e5f60718293a4b5c6d7e8f90", "b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0"
		userHeader       = "X-API-User"
		// largestNumber is the limit of the plugin.
		largestNumber = 1<<31 - 1
	)
	f.jellyfinAuth.AddUser(clients.JellyfinUser{ID: carolID, Name: "carol"}, "carol jellyfin password")
	created := f.send[dtos.CreatedAPIKeyResponse](f.admin, http.StatusCreated, http.MethodPost, "/api/identity/api-keys", dtos.CreateAPIKeyRequest{Name: "Everyfin"})
	key := f.browser().With("X-API-Key", created.Key)

	if server := key.Get[dtos.SeerrJellyfinSettings](seerrPath+"/settings/jellyfin", nil); server.ServerID != fakes.JellyfinServerID {
		t.Errorf("Jellyfin server = %+v", server)
	}
	f.refuse(key, http.StatusBadRequest, http.MethodGet, "/user/jellyfin/nobody", nil)
	f.refuse(key, http.StatusNotFound, http.MethodGet, "/user/jellyfin/"+carolID, nil)
	f.refuse(key, http.StatusInternalServerError, http.MethodPost, "/user/import-from-jellyfin", dtos.SeerrImportRequest{JellyfinUserIDs: []string{davidID}})
	for range 2 {
		f.send[[]dtos.SeerrUser](key, http.StatusCreated, http.MethodPost, seerrPath+"/user/import-from-jellyfin", dtos.SeerrImportRequest{JellyfinUserIDs: []string{carolID}})
	}
	carol := key.Get[dtos.SeerrUser](seerrPath+"/user/jellyfin/"+carolID, nil)
	if carol.ID <= 0 || carol.ID > largestNumber || *carol.JellyfinUserID != carolID || carol.Permissions&dtos.SeerrAdmin != 0 {
		t.Fatalf("carol = %+v, want a requester with a 32-bit number", carol)
	}

	asCarol := key.With(userHeader, fmt.Sprint(carol.ID))
	asked := f.askForDune(asCarol)
	if asked.RequestedBy.ID != carol.ID || asked.Status != dtos.SeerrRequestPending || asked.ID > largestNumber {
		t.Errorf("asked = %+v, want carol's pending request", asked)
	}
	f.refuse(asCarol, http.StatusForbidden, http.MethodPost, fmt.Sprintf("/request/%d/approve", asked.ID), nil)
	f.refuse(asCarol, http.StatusForbidden, http.MethodGet, "/settings/jellyfin", nil)
	for _, wrong := range []string{"", "0", "nobody", fmt.Sprint(carol.ID + 1)} {
		f.refuse(key.With(userHeader, wrong), http.StatusForbidden, http.MethodGet, "/auth/me", nil)
	}
	f.send[dtos.SeerrRequest](key, http.StatusOK, http.MethodPost, fmt.Sprintf("%s/request/%d/approve", seerrPath, asked.ID), nil)

	users := f.admin.Get[[]dtos.UserResponse](usersPath, nil)
	carolUser := users[slices.IndexFunc(users, func(u dtos.UserResponse) bool { return u.Username == "carol" })].ID
	f.send[dtos.UserResponse](f.admin, http.StatusOK, http.MethodPatch, usersPath+"/"+string(carolUser), dtos.UpdateUserRequest{UserChange: domain.UserChange{Disabled: new(true)}})
	f.refuse(asCarol, http.StatusForbidden, http.MethodGet, "/auth/me", nil)

	alice := f.browser().With(userHeader, fmt.Sprint(carol.ID))
	f.send[dtos.SeerrUser](alice, http.StatusOK, http.MethodPost, seerrPath+"/auth/jellyfin", dtos.SeerrSignInRequest{Username: requesterName, Password: requesterPassword})
	if me := alice.Get[dtos.SeerrUser](seerrPath+"/auth/me", nil); me.ID == carol.ID {
		t.Error("a session acts for a different user")
	}

	f.send[services.SignInSettings](f.admin, http.StatusOK, http.MethodPut, "/api/identity/sign-in-settings", services.SignInSettings{AllowJellyfin: false})
	if settings := key.Get[dtos.SeerrPublicSettings](seerrPath+"/settings/public", nil); settings.NewPlexLogin {
		t.Error("new users can sign in while Jellyfin sign-in is off")
	}
}
