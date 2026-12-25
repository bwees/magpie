package services

import (
	"context"
	"errors"
	"time"

	"magpie/internal/clients"
	"magpie/internal/domain"
	"magpie/internal/events"

	"github.com/bwees/gusset/apperr"
)

const (
	// Jellyfin finds a new file some minutes after Library reports it, so the job tries for that long.
	tagTitleAttempts   = 7
	tagLibraryInterval = 24 * time.Hour
	tagLibraryTimeout  = time.Hour
)

var ErrNotOwner = apperr.New(apperr.KindNotFound, "not_in_library", "the title is not in your library")

// Owner is a user who has a Title in their library.
type Owner struct {
	ID   domain.UserID
	Name string
}

// TagTitle is the job that sets the owner tags of one Title in Jellyfin.
type TagTitle struct {
	Title domain.TitleID `json:"title"`
}

// own adds the users to the Title's owners and, when that changes them, queues the Title's Jellyfin tags.
func (s *RequestService) own(ctx context.Context, title domain.TitleID, users []domain.UserID) error {
	added, err := s.requests.AddOwners(ctx, title, users)
	if err != nil || !added {
		return err
	}
	return s.jobs.Enqueue(ctx, TagTitle{Title: title})
}

// AdoptTitle gives a Title that entered Magpie without a request, from a library scan or a migration, to
// the admins.
func (s *RequestService) AdoptTitle(ctx context.Context, title domain.TitleID) error {
	admins, err := s.adminIDs(ctx)
	if err != nil {
		return err
	}
	return s.own(ctx, title, admins)
}

func (s *RequestService) adminIDs(ctx context.Context) ([]domain.UserID, error) {
	admins, err := s.users.Admins(ctx)
	ids := make([]domain.UserID, 0, len(admins))
	for _, admin := range admins {
		ids = append(ids, admin.ID)
	}
	return ids, err
}

// RemoveFromLibrary removes the Title from the user's library and deletes the user's requests for it, the
// pending ones too, so no later approval puts it back. When no other user has the Title, LastOwnerRemoved
// makes Catalog remove it and Library delete its files.
func (s *RequestService) RemoveFromLibrary(ctx context.Context, user domain.UserID, title domain.TitleID) error {
	tracked, err := s.catalog.Title(ctx, title)
	if errors.Is(err, apperr.ErrNotFound) {
		return ErrNotOwner
	}
	if err != nil {
		return err
	}
	return s.db.Write(ctx, func(ctx context.Context) error {
		removed, err := s.requests.RemoveOwner(ctx, title, user)
		if err != nil {
			return err
		}
		if !removed {
			return ErrNotOwner
		}
		deleted, err := s.requests.DeleteUserRequests(ctx, user, tracked)
		if err != nil {
			return err
		}
		for _, row := range deleted {
			if row.Status != domain.StatusPending {
				continue
			}
			if err := s.publish(ctx, events.RequestCancelled{Request: row.ID, User: user}); err != nil {
				return err
			}
		}
		left, err := s.requests.OwnersRow(ctx, title)
		if err != nil {
			return err
		}
		if len(left) == 0 {
			return s.publish(ctx, events.LastOwnerRemoved{Title: title, User: user})
		}
		return s.jobs.Enqueue(ctx, TagTitle{Title: title})
	})
}

// MyLibrary returns the Titles in the user's library.
func (s *RequestService) MyLibrary(ctx context.Context, user domain.UserID) ([]domain.TitleID, error) {
	return s.requests.OwnedTitles(ctx, user)
}

// TitleOwners returns the users who have the Title in their library, with their names.
func (s *RequestService) TitleOwners(ctx context.Context, title domain.TitleID) ([]Owner, error) {
	ids, err := s.requests.OwnersRow(ctx, title)
	if err != nil {
		return nil, err
	}
	names, err := s.names(ctx, ids)
	if err != nil {
		return nil, err
	}
	owners := make([]Owner, 0, len(ids))
	for _, id := range ids {
		owners = append(owners, Owner{ID: id, Name: names[id]})
	}
	return owners, nil
}

// TagTitle sets the Title's owner tags in Jellyfin. A Title that Catalog removed, or a Jellyfin connection
// that is not set up, needs nothing.
func (s *RequestService) TagTitle(ctx context.Context, job TagTitle) error {
	id := job.Title
	title, err := s.catalog.Title(ctx, id)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	owners, err := s.requests.OwnersRow(ctx, id)
	if err != nil {
		return err
	}
	files, err := s.library.FilesForTitle(ctx, id)
	if err != nil {
		return err
	}
	tags := clients.TitleTags{Kind: title.Kind, Tmdb: title.External.Tmdb, Owners: owners, Paths: make([]string, 0, len(files))}
	for _, f := range files {
		tags.Paths = append(tags.Paths, f.Path)
	}
	return ignoreJellyfinOff(s.jellyfin.TagTitle(ctx, tags))
}

// TagLibrary gives each Title without an owner to the admins, then sets the owner tags on every Jellyfin
// movie and series.
func (s *RequestService) TagLibrary(ctx context.Context) error {
	titles, err := s.catalog.Titles(ctx, domain.TitleFilter{})
	if err != nil {
		return err
	}
	admins, err := s.adminIDs(ctx)
	if err != nil {
		return err
	}
	var owners map[domain.TitleID][]domain.UserID
	err = s.db.Write(ctx, func(ctx context.Context) error {
		if owners, err = s.requests.OwnersByTitle(ctx); err != nil {
			return err
		}
		for _, t := range titles {
			if len(owners[t.ID]) > 0 {
				continue
			}
			owners[t.ID] = admins
			if _, err := s.requests.AddOwners(ctx, t.ID, admins); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	tags := make([]clients.TitleTags, 0, len(titles))
	for _, t := range titles {
		tags = append(tags, clients.TitleTags{Kind: t.Kind, Tmdb: t.External.Tmdb, Owners: owners[t.ID]})
	}
	return ignoreJellyfinOff(s.jellyfin.TagLibrary(ctx, tags))
}

func ignoreJellyfinOff(err error) error {
	if errors.Is(err, clients.ErrJellyfinOff) {
		return nil
	}
	return err
}
