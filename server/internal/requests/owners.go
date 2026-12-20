package requests

import (
	"context"
	"errors"
	"time"

	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	"magpie/internal/platform/jobs"
	"magpie/internal/requests/api"

	"github.com/mikestefanello/backlite"
	"go.uber.org/fx"
	"gorm.io/gorm"
)

const (
	tagTitleQueueName   = "requests.tag-title"
	tagLibraryQueueName = "requests.tag-library"

	// Jellyfin finds a new file some minutes after Library reports it, so tagging a Title retries that long.
	tagTitleAttempts = 10
	tagTitleBackoff  = time.Minute

	tagLibraryAttempts = 3
	tagLibraryBackoff  = 5 * time.Minute
	tagLibraryInterval = 24 * time.Hour
)

var ErrNotOwner = errors.New("requests: the title is not in your library")

// Owner is a user who has a Title in their library.
type Owner struct {
	ID   domain.UserID
	Name string
}

type tagTitleTask struct {
	Title domain.TitleID `json:"title"`
}

func (tagTitleTask) Config() backlite.QueueConfig {
	return backlite.QueueConfig{Name: tagTitleQueueName, MaxAttempts: tagTitleAttempts, Backoff: tagTitleBackoff}
}

type tagLibraryTask struct{}

func (tagLibraryTask) Config() backlite.QueueConfig {
	return backlite.QueueConfig{Name: tagLibraryQueueName, MaxAttempts: tagLibraryAttempts, Backoff: tagLibraryBackoff}
}

func newTagTitleQueue(s *Service) backlite.Queue {
	return backlite.NewQueue(func(ctx context.Context, t tagTitleTask) error { return s.TagTitle(ctx, t.Title) })
}

func newTagLibraryQueue(s *Service) backlite.Queue {
	return backlite.NewQueue(func(ctx context.Context, _ tagLibraryTask) error { return s.TagLibrary(ctx) })
}

func newTagLibraryPeriodic() jobs.Periodic {
	return jobs.Periodic{
		Name:     tagLibraryQueueName,
		Schedule: func(context.Context) (jobs.Schedule, error) { return jobs.Every(tagLibraryInterval), nil },
		Task:     func() backlite.Task { return tagLibraryTask{} },
	}
}

// tagLibraryOnStart gives the Titles of an upgraded server their owners and tags at once.
func tagLibraryOnStart(lc fx.Lifecycle, q jobs.Enqueuer) {
	lc.Append(fx.StartHook(func(ctx context.Context) error { return q.Enqueue(ctx, tagLibraryTask{}) }))
}

// own adds the users to the Title's owners and, when that changes them, queues the Title's Jellyfin tags.
func (s *Service) own(tx *gorm.DB, title domain.TitleID, users []domain.UserID) error {
	added, err := s.repo.addOwners(tx, title, users)
	if err != nil || !added {
		return err
	}
	return s.jobs.EnqueueTx(tx, tagTitleTask{Title: title})
}

// AdoptTitle gives a Title that entered Magpie without a request, from a library scan or a migration, to
// the admins.
func (s *Service) AdoptTitle(ctx context.Context, tx *gorm.DB, title domain.TitleID) error {
	admins, err := s.adminIDs(ctx)
	if err != nil {
		return err
	}
	return s.own(tx, title, admins)
}

func (s *Service) adminIDs(ctx context.Context) ([]domain.UserID, error) {
	admins, err := s.identity.Admins(ctx)
	ids := make([]domain.UserID, 0, len(admins))
	for _, admin := range admins {
		ids = append(ids, admin.ID)
	}
	return ids, err
}

// RemoveFromLibrary removes the Title from the user's library and deletes the user's requests for it, the
// pending ones too, so no later approval puts it back. When no other user has the Title, LastOwnerRemoved
// makes Catalog remove it and Library delete its files.
func (s *Service) RemoveFromLibrary(ctx context.Context, user domain.UserID, title domain.TitleID) error {
	tracked, err := s.catalog.Title(ctx, title)
	if errors.Is(err, catalogapi.ErrNotFound) {
		return ErrNotOwner
	}
	if err != nil {
		return err
	}
	return s.db.Write(ctx, func(tx *gorm.DB) error {
		removed, err := s.repo.removeOwner(tx, title, user)
		if err != nil {
			return err
		}
		if !removed {
			return ErrNotOwner
		}
		deleted, err := s.repo.deleteUserRequests(tx, user, tracked)
		if err != nil {
			return err
		}
		for _, row := range deleted {
			if row.Status != api.StatusPending {
				continue
			}
			if err := s.publish(tx, api.RequestCancelled{Request: row.ID, User: user}); err != nil {
				return err
			}
		}
		left, err := s.repo.owners(tx, title)
		if err != nil {
			return err
		}
		if len(left) == 0 {
			return s.publish(tx, api.LastOwnerRemoved{Title: title, User: user})
		}
		return s.jobs.EnqueueTx(tx, tagTitleTask{Title: title})
	})
}

// MyLibrary returns the Titles in the user's library.
func (s *Service) MyLibrary(ctx context.Context, user domain.UserID) ([]domain.TitleID, error) {
	return s.repo.ownedTitles(s.db.Read(ctx), user)
}

// TitleOwners returns the users who have the Title in their library, with their names.
func (s *Service) TitleOwners(ctx context.Context, title domain.TitleID) ([]Owner, error) {
	ids, err := s.repo.owners(s.db.Read(ctx), title)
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
func (s *Service) TagTitle(ctx context.Context, id domain.TitleID) error {
	title, err := s.catalog.Title(ctx, id)
	if errors.Is(err, catalogapi.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	owners, err := s.repo.owners(s.db.Read(ctx), id)
	if err != nil {
		return err
	}
	files, err := s.library.FilesForTitle(ctx, id)
	if err != nil {
		return err
	}
	tags := TitleTags{Kind: title.Kind, Tmdb: title.External.Tmdb, Owners: owners, Paths: make([]string, 0, len(files))}
	for _, f := range files {
		tags.Paths = append(tags.Paths, f.Path)
	}
	return ignoreJellyfinOff(s.jellyfin.TagTitle(ctx, tags))
}

// TagLibrary gives each Title without an owner to the admins, then sets the owner tags on every Jellyfin
// movie and series.
func (s *Service) TagLibrary(ctx context.Context) error {
	titles, err := s.catalog.Titles(ctx, catalogapi.TitleFilter{})
	if err != nil {
		return err
	}
	admins, err := s.adminIDs(ctx)
	if err != nil {
		return err
	}
	var owners map[domain.TitleID][]domain.UserID
	err = s.db.Write(ctx, func(tx *gorm.DB) error {
		if owners, err = s.repo.ownersByTitle(tx); err != nil {
			return err
		}
		for _, t := range titles {
			if len(owners[t.ID]) > 0 {
				continue
			}
			owners[t.ID] = admins
			if _, err := s.repo.addOwners(tx, t.ID, admins); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	tags := make([]TitleTags, 0, len(titles))
	for _, t := range titles {
		tags = append(tags, TitleTags{Kind: t.Kind, Tmdb: t.External.Tmdb, Owners: owners[t.ID]})
	}
	return ignoreJellyfinOff(s.jellyfin.TagLibrary(ctx, tags))
}

func ignoreJellyfinOff(err error) error {
	if errors.Is(err, ErrJellyfinOff) {
		return nil
	}
	return err
}
