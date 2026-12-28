package services

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"maps"
	"slices"

	"magpie/internal/clients"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/providers"
	"magpie/internal/utils"

	"github.com/bwees/gusset/apperr"
)

// SeerrService describes Magpie's titles and requests in the words of Seerr, for Jellyfin apps with Seerr support.
type SeerrService struct {
	*Base
	tmdb clients.TMDB
	live *providers.LiveProgress
	// jellyfin is the server that the users come from.
	jellyfin clients.JellyfinServer
}

func NewSeerrService(base *Base, tmdb clients.TMDB, live *providers.LiveProgress, jellyfin clients.JellyfinServer) *SeerrService {
	return &SeerrService{Base: base, tmdb: tmdb, live: live, jellyfin: jellyfin}
}

var seerrRequestStatuses = map[domain.RequestStatus]dtos.SeerrRequestStatus{
	domain.StatusPending:            dtos.SeerrRequestPending,
	domain.StatusApproved:           dtos.SeerrRequestApproved,
	domain.StatusProcessing:         dtos.SeerrRequestApproved,
	domain.StatusPartiallyAvailable: dtos.SeerrRequestApproved,
	domain.StatusAvailable:          dtos.SeerrRequestCompleted,
	domain.StatusDeclined:           dtos.SeerrRequestDeclined,
	domain.StatusFailed:             dtos.SeerrRequestFailed,
}

func seerrMediaType(kind domain.MediaKind) dtos.SeerrMediaType {
	if kind == domain.MediaKindMovie {
		return dtos.SeerrMovie
	}
	return dtos.SeerrTV
}

// SeerrKind is the kind behind a media type. A person or a collection has none.
func SeerrKind(media dtos.SeerrMediaType) (kind domain.MediaKind, ok bool) {
	switch media {
	case dtos.SeerrMovie:
		return domain.MediaKindMovie, true
	case dtos.SeerrTV:
		return domain.MediaKindSeries, true
	default:
		return "", false
	}
}

// numberBits is the size of the largest number that the Everyfin plugin reads, which is a signed 32-bit integer.
const numberBits = 31

// seerrNumber gives a ULID the integer that Seerr clients need. The same ID always has the same number.
func seerrNumber[T domain.ID](id T) int64 {
	sum := sha256.Sum256([]byte(id))
	return int64(binary.BigEndian.Uint64(sum[:]) >> (64 - numberBits))
}

// SeerrTitle names a title as TMDB and Seerr do.
type SeerrTitle struct {
	Kind domain.MediaKind
	Tmdb domain.TmdbID
}

// SeerrViewer is a signed-in user with the requests that they may see.
type SeerrViewer struct {
	domain.User
	requests []RequestView
	// owned is nil for a user who sees every title in Jellyfin, and not only their own.
	owned map[domain.TitleID]bool
}

func (s *SeerrService) Viewer(ctx context.Context, id domain.UserID, visible []RequestView) (SeerrViewer, error) {
	user, err := s.users.User(ctx, id)
	viewer := SeerrViewer{User: user, requests: visible}
	if err != nil || !user.OnlyOwnTitles {
		return viewer, err
	}
	titles, err := s.requests.OwnedTitles(ctx, id)
	viewer.owned = map[domain.TitleID]bool{}
	for _, title := range titles {
		viewer.owned[title] = true
	}
	return viewer, err
}

func (v SeerrViewer) sees(title domain.TitleID) bool { return v.owned == nil || v.owned[title] }

// requestsFor returns the requests that decide if the viewer can request a title. The request of a different user does not
// count for a viewer who sees only their own titles.
func (v SeerrViewer) requestsFor(ref SeerrTitle, current domain.TitleID) []RequestView {
	return slices.DeleteFunc(slices.Clone(v.requests), func(r RequestView) bool {
		isOther := r.Kind != ref.Kind || r.Tmdb != ref.Tmdb
		isHidden := v.owned != nil && r.User != v.ID
		return isOther || isHidden || isHistory(r, current)
	})
}

// isHistory is true for a request whose Title was removed, also when Catalog has a new one for the same TMDB ID. current
// is empty while Catalog has none.
func isHistory(request RequestView, current domain.TitleID) bool {
	return request.Title != nil && *request.Title != current
}

// Request finds a visible request by its number.
func (v SeerrViewer) Request(number int64) (RequestView, error) {
	at := slices.IndexFunc(v.requests, func(r RequestView) bool { return seerrNumber(r.ID) == number })
	if at < 0 {
		return RequestView{}, domain.ErrRequestNotFound
	}
	return v.requests[at], nil
}

func (v SeerrViewer) Profile() dtos.SeerrUser {
	granted := dtos.SeerrMayRequest
	for right, has := range map[dtos.SeerrPermission]bool{
		dtos.SeerrAdmin:             v.IsAdmin(),
		dtos.SeerrAutoApproveMovies: v.Permissions.AutoApproveMovies,
		dtos.SeerrAutoApproveTV:     v.Permissions.AutoApproveTV,
		dtos.SeerrViewRequests:      v.Permissions.ViewOthersRequests,
	} {
		if has {
			granted |= right
		}
	}
	return dtos.SeerrUser{ID: seerrNumber(v.ID), DisplayName: v.DisplayName, JellyfinUserID: v.JellyfinUserID, Permissions: granted}
}

func (v SeerrViewer) CountRequests() dtos.SeerrRequestCount {
	count := dtos.SeerrRequestCount{Total: len(v.requests)}
	for _, request := range v.requests {
		switch seerrRequestStatuses[request.Status] {
		case dtos.SeerrRequestPending:
			count.Pending++
		case dtos.SeerrRequestApproved:
			count.Approved++
		case dtos.SeerrRequestDeclined:
			count.Declined++
		case dtos.SeerrRequestCompleted:
			count.Completed++
		}
	}
	return count
}

// SeerrRequestQuery fields that are zero don't filter.
type SeerrRequestQuery struct {
	Requester   int64
	PendingOnly bool
	// Take is at least 1.
	Take, Skip int
}

func (s *SeerrService) Requests(ctx context.Context, viewer SeerrViewer, q SeerrRequestQuery) (dtos.SeerrRequestPage, error) {
	matching := slices.DeleteFunc(slices.Clone(viewer.requests), func(r RequestView) bool {
		return (q.Requester != 0 && q.Requester != seerrNumber(r.User)) || (q.PendingOnly && r.Status != domain.StatusPending)
	})
	pagesFor := func(requests int) int { return (requests + q.Take - 1) / q.Take }
	page := dtos.SeerrRequestPage{Results: []dtos.SeerrRequest{}, PageInfo: dtos.SeerrPageInfo{
		Page: pagesFor(q.Skip) + 1, Pages: pagesFor(len(matching)), PageSize: q.Take, Results: len(matching),
	}}
	from := min(q.Skip, len(matching))
	for _, request := range matching[from : from+min(q.Take, len(matching)-from)] {
		result, err := s.Request(ctx, viewer, request)
		if err != nil {
			return dtos.SeerrRequestPage{}, err
		}
		page.Results = append(page.Results, result)
	}
	return page, nil
}

// Request is a request with the title that it is about.
func (s *SeerrService) Request(ctx context.Context, viewer SeerrViewer, request RequestView) (dtos.SeerrRequest, error) {
	ref := SeerrTitle{request.Kind, request.Tmdb}
	held, err := s.holdings(ctx, viewer, ref)
	if err != nil {
		return dtos.SeerrRequest{}, err
	}
	if isHistory(request, held.title) {
		held = holdings{status: dtos.SeerrMediaUnknown}
	}
	media := seerrMediaInfo(ref, held, []RequestView{request}, nil)
	result := media.Requests[0]
	media.Requests = nil
	result.Media = &media
	return result, nil
}

// holdings is what a viewer sees in the library of one title. seasons is nil for a series that Magpie does not track.
type holdings struct {
	// title is empty while Catalog does not have the title.
	title     domain.TitleID
	status    dtos.SeerrMediaStatus
	seasons   map[int]dtos.SeerrMediaStatus
	downloads []dtos.SeerrDownload
}

func (s *SeerrService) holdings(ctx context.Context, viewer SeerrViewer, ref SeerrTitle) (holdings, error) {
	title, err := s.catalog.TitleByTmdb(ctx, ref.Kind, ref.Tmdb)
	if errors.Is(err, apperr.ErrNotFound) {
		return holdings{status: dtos.SeerrMediaUnknown}, nil
	}
	if err != nil {
		return holdings{}, err
	}
	if !viewer.sees(title.ID) {
		return holdings{title: title.ID, status: dtos.SeerrMediaUnknown}, nil
	}
	incoming, err := s.acquisition.IncomingDownloads(ctx, title.ID)
	if err != nil {
		return holdings{}, err
	}
	if ref.Kind == domain.MediaKindMovie {
		files, err := s.library.FilesForTitle(ctx, title.ID)
		movie := tally{total: 1, monitored: title.Monitored}
		if slices.ContainsFunc(files, func(file domain.MediaFile) bool { return file.Available }) {
			movie.available = 1
		}
		return holdings{title: title.ID, status: movie.status(), downloads: s.movieDownloads(incoming)}, err
	}
	episodes, err := s.catalog.Episodes(ctx, title.ID)
	if err != nil {
		return holdings{}, err
	}
	available, err := s.library.AvailableEpisodes(ctx, title.ID)
	held := seriesHoldings(title, episodes, available)
	held.downloads = s.episodeDownloads(incoming, episodes)
	return held, err
}

func seriesHoldings(title domain.Title, episodes []domain.Episode, available []domain.EpisodeID) holdings {
	bySeason := map[int][]domain.Episode{}
	for _, episode := range episodes {
		bySeason[episode.Season] = append(bySeason[episode.Season], episode)
	}
	whole := tally{monitored: title.Monitored}
	held := holdings{title: title.ID, seasons: map[int]dtos.SeerrMediaStatus{}}
	for number, inSeason := range bySeason {
		season := tally{total: len(inSeason), monitored: title.Monitored && allMonitored(inSeason)}
		for _, episode := range inSeason {
			if slices.Contains(available, episode.ID) {
				season.available++
			}
		}
		held.seasons[number] = season.status()
		if number != SpecialsSeason {
			whole.available += season.available
			whole.total += season.total
		}
	}
	held.status = whole.status()
	return held
}

// tally counts the parts of a movie, a season or a series.
type tally struct {
	available, total int
	monitored        bool
}

func (t tally) status() dtos.SeerrMediaStatus {
	switch {
	case t.available > 0 && t.available == t.total:
		return dtos.SeerrMediaAvailable
	case t.available > 0:
		return dtos.SeerrMediaPartiallyAvailable
	case t.monitored:
		return dtos.SeerrMediaProcessing
	default:
		return dtos.SeerrMediaUnknown
	}
}

// seerrMediaInfo says how it stands with a title. listed are TMDB's seasons, for a series that Magpie does not track.
func seerrMediaInfo(ref SeerrTitle, held holdings, requests []RequestView, listed []int) dtos.SeerrMediaInfo {
	info := dtos.SeerrMediaInfo{
		ID: ref.Tmdb, TmdbID: ref.Tmdb, MediaType: seerrMediaType(ref.Kind),
		Status: held.status, Status4K: dtos.SeerrMediaUnknown, DownloadStatus: utils.NonNil(held.downloads), Seasons: []dtos.SeerrSeason{},
	}
	for _, number := range slices.Sorted(maps.Keys(held.seasons)) {
		info.Seasons = append(info.Seasons, dtos.SeerrSeason{SeasonNumber: number, Status: held.seasons[number], Status4K: dtos.SeerrMediaUnknown})
	}
	for _, request := range requests {
		asked := seerrRequest(request, held, listed)
		info.Requests = append(info.Requests, asked)
		if held.status == dtos.SeerrMediaUnknown {
			info.Status = max(info.Status, statusFromRequest(asked.Status))
		}
	}
	return info
}

// statusFromRequest is the status of a title that only a request knows about.
func statusFromRequest(status dtos.SeerrRequestStatus) dtos.SeerrMediaStatus {
	switch status {
	case dtos.SeerrRequestPending:
		return dtos.SeerrMediaPending
	case dtos.SeerrRequestApproved:
		return dtos.SeerrMediaProcessing
	default:
		return dtos.SeerrMediaUnknown
	}
}

func seerrRequest(request RequestView, held holdings, listed []int) dtos.SeerrRequest {
	seasons := request.Seasons
	if request.Scope == domain.ScopeAllSeasons {
		if held.seasons != nil {
			listed = slices.Sorted(maps.Keys(held.seasons))
		}
		seasons = slices.DeleteFunc(slices.Clone(listed), func(number int) bool { return number == SpecialsSeason })
	}
	asked := dtos.SeerrRequest{
		ID:          seerrNumber(request.ID),
		Type:        seerrMediaType(request.Kind),
		Status:      seerrRequestStatuses[request.Status],
		RequestedBy: dtos.SeerrRequester{ID: seerrNumber(request.User), DisplayName: request.RequesterName},
		Seasons:     make([]dtos.SeerrSeasonRequest, 0, len(seasons)),
		CreatedAt:   request.CreatedAt,
		UpdatedAt:   request.CreatedAt,
	}
	if request.DecidedAt != nil {
		asked.UpdatedAt = *request.DecidedAt
	}
	for _, number := range seasons {
		status := asked.Status
		if held.seasons[number] == dtos.SeerrMediaAvailable {
			status = dtos.SeerrRequestCompleted
		}
		asked.Seasons = append(asked.Seasons, dtos.SeerrSeasonRequest{SeasonNumber: number, Status: status})
	}
	return asked
}
