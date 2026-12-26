package services

import (
	"context"
	"errors"

	"magpie/internal/domain"
	"magpie/internal/events"

	"github.com/bwees/gusset/apperr"
)

const requestSuffix = " request"

// historyNames fills in names the event itself doesn't carry: the agent's host name, and for a request
// the requester and the title it asks for. A request for a title the catalog knows joins that title's runs.
func (s *ActivityService) historyNames(ctx context.Context, m domain.Message, entry *domain.TimelineEntry) error {
	switch e := m.(type) {
	case events.AgentOffline:
		name, err := s.agentName(ctx, e.Agent)
		entry.TopicName = name
		return err
	case events.RequestCreated:
		user, err := lookup{s: s}.userName(ctx, e.User)
		if err != nil {
			return err
		}
		entry.Text = user + " requested " + someKind + humanize(e.Kind)
		return s.requestTitle(ctx, e.Kind, e.Tmdb, entry)
	case events.RequestApproved:
		return s.requestTitle(ctx, e.Kind, e.Tmdb, entry)
	}
	return nil
}

// requestTitle names a request by the catalog's title, or by its kind before the catalog has it.
func (s *ActivityService) requestTitle(ctx context.Context, kind domain.MediaKind, tmdb domain.TmdbID, entry *domain.TimelineEntry) error {
	title, err := s.catalog.TitleByTmdb(ctx, kind, tmdb)
	switch {
	case errors.Is(err, apperr.ErrNotFound):
		entry.TopicName = capitalize(humanize(kind)) + requestSuffix
		return nil
	case err != nil:
		return err
	}
	entry.Title = &title.ID
	entry.Topic = ""
	return nil
}
