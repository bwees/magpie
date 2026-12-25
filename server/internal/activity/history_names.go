package activity

import (
	"context"
	"errors"

	"magpie/internal/activity/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	requestsapi "magpie/internal/requests/api"
	transcodeapi "magpie/internal/transcode/api"
)

const requestSuffix = " request"

// historyNames fills in names the event itself doesn't carry: the agent's host name, and for a request
// the requester and the title it asks for. A request for a title the catalog knows joins that title's runs.
func (s *Service) historyNames(ctx context.Context, m domain.Message, entry *api.TimelineEntry) error {
	switch e := m.(type) {
	case transcodeapi.AgentOffline:
		name, err := s.agentName(ctx, e.Agent)
		entry.TopicName = name
		return err
	case requestsapi.RequestCreated:
		user, err := lookup{s: s}.userName(ctx, e.User)
		if err != nil {
			return err
		}
		entry.Text = user + " requested " + someKind + humanize(e.Kind)
		return s.requestTitle(ctx, e.Kind, e.Tmdb, entry)
	case requestsapi.RequestApproved:
		return s.requestTitle(ctx, e.Kind, e.Tmdb, entry)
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
