package controllers

import (
	"context"
	"errors"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/providers"
	"magpie/internal/services"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/session"
	"github.com/bwees/gusset/web"
)

// Path is the endpoint, below /api.
const Path = "/live"

// WatchEvent is what a client sends after each connect, and when the titles or the searches that it shows change.
const WatchEvent = "watch"

type LiveController struct {
	requests *services.RequestService
	gate     *providers.FileGate
}

func NewLiveController(requests *services.RequestService, gate *providers.FileGate) *LiveController {
	return &LiveController{requests: requests, gate: gate}
}

func (c *LiveController) RegisterRoutes(r *web.Router) {
	l := r.Live(Path, web.LiveRoute{Access: web.SignedIn()})
	l.Connect(rooms)
	l.On(WatchEvent, c.watch)
	l.Disconnect(func(e events.AccessChanged) []web.Room { return []web.Room{userRoom(e.User)} })
	l.Disconnect(func(e session.Ended[models.Session]) []web.Room { return []web.Room{sessionRoom(e.Session.TokenHash)} })

	send[events.ServiceHealthChanged](l, audience)
	send[events.MigrationProgressed](l, audience)

	send[events.TitleAdded](l, audience)
	send[events.TitleRemoved](l, audience)
	send[events.MonitoringChanged](l, audience)
	send[events.ProfileChanged](l, audience)
	send[events.LanguagesChanged](l, audience)
	send[events.ScanFolderMatched](l, audience)
	send[events.EpisodesAnnounced](l, audience)
	send[events.WantedReleased](l, audience)
	send[events.EpisodeGroupChanged](l, audience)

	send[events.RequestCreated](l, audience)
	send[events.RequestApproved](l, audience)
	send[events.RequestDeclined](l, audience)
	send[events.RequestCancelled](l, audience)
	send[events.RequestLinked](l, audience)
	send[events.RequestAvailable](l, audience)
	send[events.IssueReported](l, audience)
	send[events.IssueCommented](l, audience)
	send[events.IssueActionRequested](l, audience)
	send[events.IssueResolved](l, audience)

	send[events.FolderFound](l, audience)
	send[events.FileImported](l, audience)
	send[events.ImportFailed](l, audience)
	send[events.ImportRemoved](l, audience)
	send[events.FileTranscoded](l, audience)
	send[events.FileDeleted](l, audience)
	send[events.ItemAvailable](l, audience)

	send[events.SearchStarted](l, audience)
	send[events.SearchResultsReceived](l, searchers)
	send[events.SearchCompleted](l, searchers)
	send[events.ReleaseGrabbed](l, audience)
	send[events.ReleaseRejected](l, audience)
	send[events.DownloadProgressed](l, audience)
	send[events.DownloadCompleted](l, audience)
	send[events.DownloadFailed](l, audience)
	send[events.DownloadRemoved](l, audience)
	send[events.CutoffMet](l, audience)

	send[events.SubtitleAdded](l, audience)
	send[events.SubtitleMissing](l, audience)
	send[events.CoverageSettled](l, audience)

	send[events.JobQueued](l, audience)
	send[events.JobStarted](l, audience)
	send[events.JobProgressed](l, audience)
	send[events.JobFailed](l, audience)
	send[events.JobCancelled](l, audience)
	send[events.TranscodeVerified](l, audience)
	send[events.TranscodeSkipped](l, audience)
	send[events.WhisperCompleted](l, audience)
	send[events.AgentOnline](l, audience)
	send[events.AgentOffline](l, audience)

	send[events.NotificationCreated](l, audience)
	send[events.AttentionChanged](l, audience)
	send[events.ProjectionUpdated](l, audience)
}

// send gives each published E to its rooms, with the type of the message as the name.
func send[E domain.Message](l *web.Live, rooms func(any) []web.Room) {
	var zero E
	l.Send(func(e E) ([]web.Room, E) { return rooms(e), e }, web.LiveOptions{Name: zero.Type()})
}

// rooms are the ones that a connection always has.
func rooms(user domain.Principal) []web.Room {
	always := []web.Room{userRoom(user.User), sessionRoom(user.Session)}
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
func (c *LiveController) watch(ctx context.Context, conn *web.Connection, in dtos.Watch) (gusset.None, error) {
	var watched []web.Room
	var refused error
	if !in.User.Admin {
		titles, err := c.requests.RequestedTitles(ctx, in.User)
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
