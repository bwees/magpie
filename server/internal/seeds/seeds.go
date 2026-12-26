// Package seeds stores rows for tests, without the services that usually make them.
package seeds

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/repositories"
	"magpie/internal/settings"
	"magpie/internal/utils/decision"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

type store struct {
	t  testing.TB
	db *database.DB
}

func (s store) write(change func(ctx context.Context) error) {
	s.t.Helper()
	if err := s.db.Write(context.Background(), change); err != nil {
		s.t.Fatalf("seed: %v", err)
	}
}

type Users struct{ store }

func NewUsers(t testing.TB, d *database.DB) *Users { return &Users{store{t, d}} }

// Put adds or replaces a user.
func (s *Users) Put(u domain.User) {
	s.t.Helper()
	row := repositories.RowFromUser(u)
	row.CreatedAt = time.Now()
	s.write(func(ctx context.Context) error {
		_, err := database.Tables(ctx, s.db).Users.Upsert(ctx, &row, ant.OnConflict(&models.Users.ID))
		return err
	})
}

type Catalog struct {
	store
	repo *repositories.CatalogRepository
}

func NewCatalog(t testing.TB, d *database.DB) *Catalog {
	return &Catalog{store{t, d}, repositories.NewCatalogRepository(d)}
}

// PutTitle adds or replaces a title, and keeps its language override.
func (s *Catalog) PutTitle(title domain.Title) {
	s.t.Helper()
	aliases, err := repositories.EncodeAliases(title.Aliases)
	if err != nil {
		s.t.Fatal(err)
	}
	row := models.TitleRow{
		ID: string(title.ID), Kind: string(title.Kind), TmdbID: int64(title.External.Tmdb),
		TvdbID: title.External.Tvdb, ImdbID: title.External.Imdb, ExternalIDSource: repositories.ExternalIDSourceTMDB,
		Name: title.Name, OriginalName: title.OriginalName, Aliases: aliases, Year: title.Year,
		RuntimeMinutes: title.RuntimeMinutes, OriginalLanguage: string(title.OriginalLanguage), SeriesStatus: title.SeriesStatus,
		ProfileID: string(title.Profile), Monitored: title.Monitored, MonitorFutureSeasons: title.MonitorFutureSeasons,
		AllowUpgrades: title.AllowUpgrades, EpisodeGroupID: title.EpisodeGroupID, Origin: string(title.Origin),
		AddedAt: time.Now(), MetadataRefreshedAt: time.Now(),
		ReleaseTheatricalAt: title.Dates.Theatrical, ReleaseDigitalAt: title.Dates.Digital, ReleasePhysicalAt: title.Dates.Physical,
		Released: title.Released, ReleasedAt: title.ReleasedAt,
	}
	if title.RequestedBy != nil {
		user := string(*title.RequestedBy)
		row.RequestedBy = &user
	}
	s.write(func(ctx context.Context) error {
		old, err := s.repo.TitleRow(ctx, title.ID)
		if err != nil && !errors.Is(err, apperr.ErrNotFound) {
			return err
		}
		row.LanguagesOverride = old.LanguagesOverride
		return s.repo.SaveTitle(ctx, row)
	})
}

// RemoveTitle deletes a title. Its episodes and images go with it.
func (s *Catalog) RemoveTitle(id domain.TitleID) {
	s.t.Helper()
	s.write(func(ctx context.Context) error { return s.repo.DeleteTitle(ctx, id) })
}

// PutEpisode adds or replaces an episode.
func (s *Catalog) PutEpisode(e domain.Episode) {
	s.t.Helper()
	s.write(func(ctx context.Context) error {
		row := models.EpisodeRow{
			ID: string(e.ID), TitleID: string(e.Title),
			SeasonNumber: e.Season, EpisodeNumber: e.Number, AiredSeason: e.AiredSeason, AiredNumber: e.AiredNumber,
			Name: e.Name, AirDate: e.AirDate, RuntimeMinutes: e.RuntimeMinutes, Monitored: e.Monitored, Released: e.Released,
		}
		old, err := s.repo.EpisodeRow(ctx, e.Title, e.ID)
		if errors.Is(err, apperr.ErrNotFound) {
			old.TmdbEpisodeID, err = database.Tables(ctx, s.db).Episodes.Count(ctx)
			old.TmdbEpisodeID++
		}
		if err != nil {
			return err
		}
		row.TmdbEpisodeID = old.TmdbEpisodeID
		return s.repo.SaveEpisodes(ctx, []models.EpisodeRow{row})
	})
}

// PutImage adds or replaces a cached image.
func (s *Catalog) PutImage(title domain.TitleID, kind, path string) {
	s.t.Helper()
	row := models.ImageRow{TitleID: string(title), Kind: kind, TmdbPath: path, LocalPath: path, FetchedAt: time.Now()}
	s.write(func(ctx context.Context) error { return s.repo.SaveImage(ctx, row) })
}

func (s *Catalog) SetGlobalLanguages(languages []domain.WantedLanguage) {
	s.t.Helper()
	s.write(func(ctx context.Context) error { return s.repo.ReplaceGlobalLanguages(ctx, languages) })
}

// SetLanguageOverride sets the languages of a title. A nil list removes them.
func (s *Catalog) SetLanguageOverride(title domain.TitleID, languages []domain.WantedLanguage) {
	s.t.Helper()
	var override *string
	if languages != nil {
		encoded, err := json.Marshal(languages)
		if err != nil {
			s.t.Fatal(err)
		}
		text := string(encoded)
		override = &text
	}
	s.write(func(ctx context.Context) error {
		_, err := database.Tables(ctx, s.db).Titles.Where(ant.Eq(&models.Titles.ID, string(title))).Update(ctx, ant.Set(&models.Titles.LanguagesOverride, override))
		return err
	})
}

type Library struct {
	store
	repo *repositories.LibraryRepository
}

func NewLibrary(t testing.TB, d *database.DB) *Library {
	return &Library{store{t, d}, repositories.NewLibraryRepository(d)}
}

// Put adds or replaces a file, and adds its root folder if there is none.
func (s *Library) Put(file domain.MediaFile, etag string) {
	s.t.Helper()
	s.write(func(ctx context.Context) error {
		roots, err := s.repo.RootFolders(ctx)
		if err != nil {
			return err
		}
		root := file.RootFolder
		if i := slices.IndexFunc(roots, func(r domain.RootFolder) bool { return r.Path == root }); i >= 0 {
			root = roots[i].ID
		} else if err := s.repo.InsertRootFolder(ctx, domain.RootFolder{ID: root, Path: root}, file.ImportedAt); err != nil {
			return err
		}
		if _, err := s.repo.DeleteMediaFile(ctx, file.ID); err != nil {
			return err
		}
		return s.repo.InsertMediaFile(ctx, domain.StoredFile{MediaFile: file, RootFolderID: root, ETag: etag})
	})
}

func (s *Library) Remove(id domain.MediaFileID) {
	s.t.Helper()
	s.write(func(ctx context.Context) error {
		_, err := s.repo.DeleteMediaFile(ctx, id)
		return err
	})
}

type Requests struct {
	store
	repo *repositories.RequestRepository
}

func NewRequests(t testing.TB, d *database.DB) *Requests {
	return &Requests{store{t, d}, repositories.NewRequestRepository(d)}
}

// PutRequest adds a request with r.TotalItems episodes. The first r.AvailableItems of them are available.
func (s *Requests) PutRequest(r domain.Request) {
	s.t.Helper()
	items := make([]models.ItemRow, 0, r.TotalItems)
	for len(items) < r.TotalItems {
		episode := domain.NewID[domain.EpisodeID]()
		item := models.ItemRow{RequestID: r.ID, EpisodeID: &episode}
		if len(items) < r.AvailableItems {
			item.AvailableAt = &r.CreatedAt
		}
		items = append(items, item)
	}
	s.write(func(ctx context.Context) error {
		err := s.repo.Create(ctx, models.RequestRow{
			ID: r.ID, UserID: r.User, Kind: r.Kind, TmdbID: r.Tmdb, TitleID: r.Title, Scope: r.Scope, Seasons: ant.JSON[[]int]{V: r.Seasons},
			ProfileID: r.Profile, Status: r.Status, CreatedAt: r.CreatedAt,
		})
		if err != nil {
			return err
		}
		_, err = s.repo.AddItems(ctx, items)
		return err
	})
}

// PutIssue adds an issue with i.Comments replies of its reporter.
func (s *Requests) PutIssue(i domain.Issue) {
	s.t.Helper()
	s.write(func(ctx context.Context) error {
		err := s.repo.SaveIssue(ctx, models.IssueRow{
			ID: i.ID, UserID: i.User, TitleID: i.Title, EpisodeID: i.Episode, Kind: i.Kind, Text: i.Text, Status: i.Status, CreatedAt: i.CreatedAt,
		})
		for range i.Comments {
			if err == nil {
				err = s.repo.AddComment(ctx, models.CommentRow{ID: domain.NewID[domain.CommentID](), IssueID: i.ID, UserID: i.User, Body: i.Text, CreatedAt: i.CreatedAt})
			}
		}
		return err
	})
}

func (s *Requests) PutOwners(title domain.TitleID, users []domain.UserID) {
	s.t.Helper()
	s.write(func(ctx context.Context) error {
		if err := s.repo.ForgetOwners(ctx, title); err != nil {
			return err
		}
		_, err := s.repo.AddOwners(ctx, title, users)
		return err
	})
}

type Acquisition struct {
	store
	settings *settings.Store
	quality  *repositories.QualityRepository
	repo     *repositories.AcquisitionRepository
}

func NewAcquisition(t testing.TB, d *database.DB) *Acquisition {
	keys := settings.NewStore(d)
	return &Acquisition{store{t, d}, keys, repositories.NewQualityRepository(d, keys), repositories.NewAcquisitionRepository(d)}
}

// PutProfile adds or replaces a profile and the formats that it scores.
func (s *Acquisition) PutProfile(p domain.Profile) {
	s.t.Helper()
	s.write(func(ctx context.Context) error {
		for _, score := range p.FormatScores {
			if err := s.quality.SaveFormat(ctx, decision.CustomFormat{ID: score.Format, Name: score.Name}, time.Now()); err != nil {
				return err
			}
		}
		return s.quality.SaveProfile(ctx, p, time.Now())
	})
}

func (s *Acquisition) SetDefaultProfile(id domain.ProfileID) {
	s.t.Helper()
	s.write(func(ctx context.Context) error { return repositories.DefaultProfileKey.Set(ctx, s.settings, id) })
}

func (s *Acquisition) PutDownload(d domain.Download) {
	s.t.Helper()
	s.write(func(ctx context.Context) error {
		return s.repo.InsertDownload(ctx, domain.TrackedDownload{Download: d})
	})
}

func (s *Acquisition) PutBlocklistEntry(e domain.BlocklistEntry) {
	s.t.Helper()
	s.write(func(ctx context.Context) error {
		_, err := s.repo.AddToBlocklist(ctx, e)
		return err
	})
}
