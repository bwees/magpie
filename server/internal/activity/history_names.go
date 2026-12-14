package activity

import (
	"context"
	"errors"

	"magpie/internal/activity/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	"magpie/internal/platform/bus"
	requestsapi "magpie/internal/requests/api"
	transcodeapi "magpie/internal/transcode/api"

	"gorm.io/gorm"
)

const requestSuffix = " request"

// historyNames fills in names the event itself doesn't carry: the agent's host name, and for a request
// the requester and the title it asks for. A request for a title the catalog knows joins that title's runs.
func (s *Service) historyNames(ctx context.Context, tx *gorm.DB, ev bus.Event, entry *api.TimelineEntry) error {
	switch ev.Type {
	case transcodeapi.TypeAgentOffline:
		offline, err := bus.Decode[transcodeapi.AgentOffline](ev)
		if err != nil {
			return err
		}
		name, err := s.agentName(ctx, offline.Agent)
		if name != "" {
			entry.TopicName = name
		}
		return err
	case requestsapi.TypeRequestCreated:
		created, err := bus.Decode[requestsapi.RequestCreated](ev)
		if err != nil {
			return err
		}
		user, err := lookup{s: s, tx: tx}.userName(ctx, created.User)
		if err != nil {
			return err
		}
		entry.Text = user + " requested " + someKind + humanize(created.Kind)
		return s.requestTitle(ctx, created.Kind, created.Tmdb, entry)
	case requestsapi.TypeRequestApproved:
		approved, err := bus.Decode[requestsapi.RequestApproved](ev)
		if err != nil {
			return err
		}
		return s.requestTitle(ctx, approved.Kind, approved.Tmdb, entry)
	}
	return nil
}

// requestTitle names a request by the catalog's title, or by its kind before the catalog has it.
func (s *Service) requestTitle(ctx context.Context, kind domain.MediaKind, tmdb domain.TmdbID, entry *api.TimelineEntry) error {
	title, err := s.catalog.TitleByTmdb(ctx, kind, tmdb)
	switch {
	case errors.Is(err, catalogapi.ErrNotFound):
		entry.TopicName = capitalize(humanize(kind)) + requestSuffix
		return nil
	case err != nil:
		return err
	}
	entry.Title = &title.ID
	entry.Topic = ""
	return nil
}
