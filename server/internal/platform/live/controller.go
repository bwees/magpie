// Package live sends the events of the application to the connected browsers.
package live

import (
	"context"
	"errors"

	acquisitionapi "magpie/internal/acquisition/api"
	activityapi "magpie/internal/activity/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	identityapi "magpie/internal/identity/api"
	libraryapi "magpie/internal/library/api"
	"magpie/internal/platform/access"
	platformapi "magpie/internal/platform/api"
	requestsapi "magpie/internal/requests/api"
	subtitlesapi "magpie/internal/subtitles/api"
	transcodeapi "magpie/internal/transcode/api"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

// Path is the endpoint, below /api.
const Path = "/live"

// WatchEvent is what a client sends after each connect, and when the titles or the searches that it shows change.
const WatchEvent = "watch"

// WatchedSearch is an interactive search that the page shows.
type WatchedSearch struct {
	Search domain.SearchID `json:"search"`
	Title  domain.TitleID  `json:"title"`
}

type Watch struct {
	Searches []WatchedSearch `json:"searches,omitzero" maxItems:"10"`
	User     domain.Principal
}

type Controller struct {
	requests requestsapi.Reader
	gate     *access.FileGate
}

func NewController(requests requestsapi.Reader, gate *access.FileGate) *Controller {
	return &Controller{requests: requests, gate: gate}
}

func (c *Controller) RegisterRoutes(r *web.Router) {
	l := r.Live(Path, web.LiveRoute{Access: web.SignedIn()})
	l.Connect(rooms)
	l.On(WatchEvent, c.watch)
	l.Disconnect(func(e identityapi.AccessChanged) []web.Room { return []web.Room{userRoom(e.User)} })

	send[platformapi.ServiceHealthChanged](l, audience)
	send[platformapi.MigrationProgressed](l, audience)

	send[catalogapi.TitleAdded](l, audience)
	send[catalogapi.TitleRemoved](l, audience)
	send[catalogapi.MonitoringChanged](l, audience)
	send[catalogapi.ProfileChanged](l, audience)
	send[catalogapi.LanguagesChanged](l, audience)
	send[catalogapi.ScanFolderMatched](l, audience)
	send[catalogapi.EpisodesAnnounced](l, audience)
	send[catalogapi.WantedReleased](l, audience)
	send[catalogapi.EpisodeGroupChanged](l, audience)

	send[requestsapi.RequestCreated](l, audience)
	send[requestsapi.RequestApproved](l, audience)
	send[requestsapi.RequestDeclined](l, audience)
	send[requestsapi.RequestCancelled](l, audience)
	send[requestsapi.RequestLinked](l, audience)
	send[requestsapi.RequestAvailable](l, audience)
	send[requestsapi.IssueReported](l, audience)
	send[requestsapi.IssueCommented](l, audience)
	send[requestsapi.IssueActionRequested](l, audience)
	send[requestsapi.IssueResolved](l, audience)

	send[libraryapi.FolderFound](l, audience)
	send[libraryapi.FileImported](l, audience)
	send[libraryapi.ImportFailed](l, audience)
	send[libraryapi.ImportRemoved](l, audience)
	send[libraryapi.FileTranscoded](l, audience)
	send[libraryapi.FileDeleted](l, audience)
	send[libraryapi.ItemAvailable](l, audience)

	send[acquisitionapi.SearchStarted](l, audience)
	send[acquisitionapi.SearchResultsReceived](l, searchers)
	send[acquisitionapi.SearchCompleted](l, searchers)
	send[acquisitionapi.ReleaseGrabbed](l, audience)
	send[acquisitionapi.ReleaseRejected](l, audience)
	send[acquisitionapi.DownloadProgressed](l, audience)
	send[acquisitionapi.DownloadCompleted](l, audience)
	send[acquisitionapi.DownloadFailed](l, audience)
	send[acquisitionapi.DownloadRemoved](l, audience)
	send[acquisitionapi.CutoffMet](l, audience)

	send[subtitlesapi.SubtitleAdded](l, audience)
	send[subtitlesapi.SubtitleMissing](l, audience)
	send[subtitlesapi.CoverageSettled](l, audience)

	send[transcodeapi.JobQueued](l, audience)
	send[transcodeapi.JobStarted](l, audience)
	send[transcodeapi.JobProgressed](l, audience)
	send[transcodeapi.JobFailed](l, audience)
	send[transcodeapi.JobCancelled](l, audience)
	send[transcodeapi.TranscodeVerified](l, audience)
	send[transcodeapi.TranscodeSkipped](l, audience)
	send[transcodeapi.WhisperCompleted](l, audience)
	send[transcodeapi.AgentOnline](l, audience)
	send[transcodeapi.AgentOffline](l, audience)

	send[activityapi.NotificationCreated](l, audience)
	send[activityapi.AttentionChanged](l, audience)
	send[activityapi.ProjectionUpdated](l, audience)
}

// send gives each published E to its rooms, with the type of the message as the name.
func send[E domain.Message](l *web.Live, rooms func(any) []web.Room) {
	var zero E
	l.Send(func(e E) ([]web.Room, E) { return rooms(e), e }, web.LiveOptions{Name: zero.Type()})
}

// rooms are the ones that a connection always has.
func rooms(user domain.Principal) []web.Room {
	always := []web.Room{userRoom(user.User)}
	if user.Admin {
		always = append(always, roomAdmins)
	}
	if user.Permissions.ViewOthersRequests {
		always = append(always, roomRequests)
	}
	return always
}

// watch replaces the titles and the searches of the connection. An admin gets the events of all titles anyway.
// A refused search does not stop the events of the others.
func (c *Controller) watch(ctx context.Context, conn *web.Connection, in Watch) (gusset.None, error) {
	var watched []web.Room
	var refused error
	if !in.User.Admin {
		titles, err := c.requests.RequestedTitles(ctx, in.User.User, in.User.Permissions.ViewOthersRequests)
		if err != nil {
			return gusset.None{}, err
		}
		for _, title := range titles {
			watched = append(watched, titleRoom(title))
		}
	}
	for _, s := range in.Searches {
		if in.User.Admin {
			watched = append(watched, searchRoom(s.Search))
			continue
		}
		if err := c.gate.Require(ctx, in.User, s.Title); err != nil {
			refused = err
			continue
		}
		watched = append(watched, searchTitleRoom(s.Search, s.Title))
	}
	return gusset.None{}, errors.Join(conn.SetRooms(ctx, watched...), refused)
}
