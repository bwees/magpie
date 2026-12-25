// Package seeds stores rows for tests, without the services that usually make them.
package seeds

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/repositories"
	"magpie/internal/settings"
	"magpie/internal/utils/decision"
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

func (s store) save(row any) {
	s.t.Helper()
	s.write(func(ctx context.Context) error { return s.db.Conn(ctx).Save(row).Error })
}

type Users struct{ store }

func NewUsers(t testing.TB, d *database.DB) *Users { return &Users{store{t, d}} }

// Put adds or replaces a user.
func (s *Users) Put(u domain.User) {
	s.t.Helper()
	row := repositories.RowFromUser(u)
	s.save(&row)
}

type Catalog struct{ store }

func NewCatalog(t testing.TB, d *database.DB) *Catalog { return &Catalog{store{t, d}} }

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
		var old []models.TitleRow
		if err := s.db.Conn(ctx).Where("id = ?", row.ID).Find(&old).Error; err != nil {
			return err
		}
		if len(old) > 0 {
			row.LanguagesOverride = old[0].LanguagesOverride
		}
		return s.db.Conn(ctx).Save(&row).Error
	})
}

// RemoveTitle deletes a title with its episodes and images.
func (s *Catalog) RemoveTitle(id domain.TitleID) {
	s.t.Helper()
	s.write(func(ctx context.Context) error {
		for _, row := range []any{&models.EpisodeRow{}, &models.ImageRow{}} {
			if err := s.db.Conn(ctx).Where("title_id = ?", id).Delete(row).Error; err != nil {
				return err
			}
		}
		return s.db.Conn(ctx).Where("id = ?", id).Delete(&models.TitleRow{}).Error
	})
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
		var old []models.EpisodeRow
		if err := s.db.Conn(ctx).Where("id = ?", row.ID).Find(&old).Error; err != nil {
			return err
		}
		if len(old) > 0 {
			row.TmdbEpisodeID = old[0].TmdbEpisodeID
			return s.db.Conn(ctx).Save(&row).Error
		}
		var episodes int64
		if err := s.db.Conn(ctx).Model(&models.EpisodeRow{}).Count(&episodes).Error; err != nil {
			return err
		}
		row.TmdbEpisodeID = episodes + 1
		return s.db.Conn(ctx).Create(&row).Error
	})
}

// PutImage adds or replaces a cached image.
func (s *Catalog) PutImage(title domain.TitleID, kind, path string) {
	s.t.Helper()
	s.save(&models.ImageRow{TitleID: string(title), Kind: kind, TmdbPath: path, LocalPath: path, FetchedAt: time.Now()})
}

func (s *Catalog) SetGlobalLanguages(languages []domain.WantedLanguage) {
	s.t.Helper()
	s.write(func(ctx context.Context) error {
		if err := s.db.Conn(ctx).Where("1 = 1").Delete(&models.LanguageRow{}).Error; err != nil {
			return err
		}
		for position, l := range languages {
			row := models.LanguageRow{Position: position, Language: string(l.Language), Forced: l.Forced, HearingImpaired: l.HearingImpaired}
			if err := s.db.Conn(ctx).Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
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
		return s.db.Conn(ctx).Model(&models.TitleRow{}).Where("id = ?", title).Update("languages_override", override).Error
	})
}

type Library struct{ store }

func NewLibrary(t testing.TB, d *database.DB) *Library { return &Library{store{t, d}} }

// Put adds or replaces a file, and adds its root folder if there is none.
func (s *Library) Put(file domain.MediaFile, etag string) {
	s.t.Helper()
	s.write(func(ctx context.Context) error {
		var roots []models.RootFolderRow
		if err := s.db.Conn(ctx).Where("path = ?", file.RootFolder).Find(&roots).Error; err != nil {
			return err
		}
		root := file.RootFolder
		if len(roots) > 0 {
			root = roots[0].ID
		} else if err := repositories.InsertRootFolder(s.db.Conn(ctx), domain.RootFolder{ID: root, Path: root}, file.ImportedAt); err != nil {
			return err
		}
		if err := s.remove(ctx, file.ID); err != nil {
			return err
		}
		return repositories.InsertMediaFile(s.db.Conn(ctx), domain.StoredFile{MediaFile: file, RootFolderID: root, ETag: etag})
	})
}

func (s *Library) Remove(id domain.MediaFileID) {
	s.t.Helper()
	s.write(func(ctx context.Context) error { return s.remove(ctx, id) })
}

func (s *Library) remove(ctx context.Context, id domain.MediaFileID) error {
	if err := s.db.Conn(ctx).Where("media_file_id = ?", id).Delete(&models.MediaFileEpisodeRow{}).Error; err != nil {
		return err
	}
	return s.db.Conn(ctx).Where("id = ?", id).Delete(&models.MediaFileRow{}).Error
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
			ID: r.ID, UserID: r.User, Kind: r.Kind, TmdbID: r.Tmdb, TitleID: r.Title, Scope: r.Scope, Seasons: r.Seasons,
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
		if err := s.db.Conn(ctx).Where("title_id = ?", title).Delete(&models.OwnerRow{}).Error; err != nil {
			return err
		}
		_, err := s.repo.AddOwners(ctx, title, users)
		return err
	})
}

type Acquisition struct {
	store
	settings *settings.Store
}

func NewAcquisition(t testing.TB, d *database.DB) *Acquisition {
	return &Acquisition{store{t, d}, settings.NewStore(d)}
}

// PutProfile adds or replaces a profile and the formats that it scores.
func (s *Acquisition) PutProfile(p domain.Profile) {
	s.t.Helper()
	s.write(func(ctx context.Context) error {
		for _, score := range p.FormatScores {
			if err := repositories.SaveFormat(s.db.Conn(ctx), decision.CustomFormat{ID: score.Format, Name: score.Name}, time.Now()); err != nil {
				return err
			}
		}
		return repositories.SaveProfile(s.db.Conn(ctx), p, time.Now())
	})
}

func (s *Acquisition) SetDefaultProfile(id domain.ProfileID) {
	s.t.Helper()
	s.write(func(ctx context.Context) error { return repositories.DefaultProfileKey.Set(ctx, s.settings, id) })
}

func (s *Acquisition) PutDownload(d domain.Download) {
	s.t.Helper()
	s.write(func(ctx context.Context) error {
		return repositories.InsertDownload(s.db.Conn(ctx), domain.TrackedDownload{Download: d})
	})
}

func (s *Acquisition) PutBlocklistEntry(e domain.BlocklistEntry) {
	s.t.Helper()
	s.write(func(ctx context.Context) error {
		_, err := repositories.InsertBlocklistEntry(s.db.Conn(ctx), e)
		return err
	})
}
