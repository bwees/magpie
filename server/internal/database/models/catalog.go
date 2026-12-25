package models

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"magpie/internal/domain"
)

type ImportSourceRow struct {
	SourceKey domain.SourceKey `gorm:"primaryKey"`
	Kind      domain.ImportSourceKind
	TargetID  string
}

func (ImportSourceRow) TableName() string { return "catalog_import_sources" }

func (row EpisodeRow) Number() domain.EpisodeNumber {
	return domain.EpisodeNumber{Season: row.SeasonNumber, Number: row.EpisodeNumber}
}

type TitleRow struct {
	ID               string `gorm:"primaryKey"`
	Kind             string
	TmdbID           int64
	TvdbID           *string
	ImdbID           *string
	ExternalIDSource string
	Name             string
	OriginalName     string
	Aliases          string
	// ImportedAliases are a migration's extra names as JSON; "" when there are none.
	ImportedAliases      string
	Year                 int
	Overview             string
	OriginalLanguage     string
	RuntimeMinutes       int
	SeriesStatus         string
	ProfileID            string
	Monitored            bool
	MonitorFutureSeasons bool
	AllowUpgrades        bool
	EpisodeGroupID       string
	LanguagesOverride    *string
	Origin               string
	RequestedBy          *string
	RequestID            *string
	AddedAt              time.Time
	MetadataRefreshedAt  time.Time
	ReleaseTheatricalAt  *time.Time
	ReleaseDigitalAt     *time.Time
	ReleasePhysicalAt    *time.Time
	Released             bool
	ReleasedAt           *time.Time
}

func (TitleRow) TableName() string { return "catalog_titles" }

type SeasonRow struct {
	ID        string `gorm:"primaryKey"`
	TitleID   string
	Number    int
	Monitored bool
}

func (SeasonRow) TableName() string { return "catalog_seasons" }

type EpisodeRow struct {
	ID             string `gorm:"primaryKey"`
	TitleID        string
	TmdbEpisodeID  int64
	SeasonNumber   int
	EpisodeNumber  int
	AiredSeason    int
	AiredNumber    int
	Name           string
	AirDate        *time.Time
	RuntimeMinutes int
	Monitored      bool
	Released       bool
	ReleasedAt     *time.Time
}

func (EpisodeRow) TableName() string { return "catalog_episodes" }

type ImageRow struct {
	TitleID   string `gorm:"primaryKey"`
	Kind      string `gorm:"primaryKey"`
	TmdbPath  string
	LocalPath string
	FetchedAt time.Time
}

func (ImageRow) TableName() string { return "catalog_images" }

type LanguageRow struct {
	Position        int `gorm:"primaryKey;autoIncrement:false"`
	Language        string
	Forced          bool
	HearingImpaired bool
}

func (LanguageRow) TableName() string { return "catalog_languages" }

// OverrideLanguages is nil when the Title uses the global list.
func (row TitleRow) OverrideLanguages() ([]domain.WantedLanguage, error) {
	if row.LanguagesOverride == nil {
		return nil, nil
	}
	override := []domain.WantedLanguage{}
	if err := json.Unmarshal([]byte(*row.LanguagesOverride), &override); err != nil {
		return nil, fmt.Errorf("title %s languages override: %w", row.ID, err)
	}
	return override, nil
}

func (row TitleRow) ToAPI() (domain.Title, error) {
	var aliases []string
	if err := json.Unmarshal([]byte(row.Aliases), &aliases); err != nil {
		return domain.Title{}, fmt.Errorf("title %s aliases: %w", row.ID, err)
	}
	if row.ImportedAliases != "" {
		var imported []string
		if err := json.Unmarshal([]byte(row.ImportedAliases), &imported); err != nil {
			return domain.Title{}, fmt.Errorf("title %s imported aliases: %w", row.ID, err)
		}
		for _, alias := range imported {
			if !slices.ContainsFunc(aliases, func(a string) bool { return strings.EqualFold(a, alias) }) {
				aliases = append(aliases, alias)
			}
		}
	}
	t := domain.Title{
		ID:                   domain.TitleID(row.ID),
		Kind:                 domain.MediaKind(row.Kind),
		External:             domain.ExternalIDs{Tmdb: domain.TmdbID(row.TmdbID), Tvdb: row.TvdbID, Imdb: row.ImdbID},
		Name:                 row.Name,
		OriginalName:         row.OriginalName,
		Aliases:              aliases,
		Year:                 row.Year,
		RuntimeMinutes:       row.RuntimeMinutes,
		OriginalLanguage:     domain.Language(row.OriginalLanguage),
		SeriesStatus:         row.SeriesStatus,
		Profile:              domain.ProfileID(row.ProfileID),
		Monitored:            row.Monitored,
		MonitorFutureSeasons: row.MonitorFutureSeasons,
		AllowUpgrades:        row.AllowUpgrades,
		EpisodeGroupID:       row.EpisodeGroupID,
		Dates:                row.ReleaseDates(),
		Released:             row.Released,
		ReleasedAt:           domain.UTC(row.ReleasedAt),
		Origin:               domain.Origin(row.Origin),
	}
	if row.RequestedBy != nil {
		user := domain.UserID(*row.RequestedBy)
		t.RequestedBy = &user
	}
	return t, nil
}

func (row TitleRow) ReleaseDates() domain.ReleaseDates {
	return domain.ReleaseDates{
		Theatrical: domain.UTC(row.ReleaseTheatricalAt),
		Digital:    domain.UTC(row.ReleaseDigitalAt),
		Physical:   domain.UTC(row.ReleasePhysicalAt),
	}
}

func (row EpisodeRow) ToAPI() domain.Episode {
	return domain.Episode{
		ID:             domain.EpisodeID(row.ID),
		Title:          domain.TitleID(row.TitleID),
		Season:         row.SeasonNumber,
		Number:         row.EpisodeNumber,
		AiredSeason:    row.AiredSeason,
		AiredNumber:    row.AiredNumber,
		Name:           row.Name,
		AirDate:        domain.UTC(row.AirDate),
		RuntimeMinutes: row.RuntimeMinutes,
		Monitored:      row.Monitored,
		Released:       row.Released,
	}
}

type ScanReviewRow struct {
	ID          string `gorm:"primaryKey"`
	FolderPath  string
	Kind        domain.MediaKind
	ParsedTitle string
	ParsedYear  *int
	TmdbHint    *domain.TmdbID
	Candidates  string
	State       domain.ScanReviewState
	TitleID     *domain.TitleID
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (ScanReviewRow) TableName() string { return "catalog_scan_review" }

func (row ScanReviewRow) Review() (domain.ScanReview, error) {
	var candidates []domain.ScanCandidate
	if err := json.Unmarshal([]byte(row.Candidates), &candidates); err != nil {
		return domain.ScanReview{}, fmt.Errorf("decoding candidates of scan review %s: %w", row.ID, err)
	}
	return domain.ScanReview{
		ID: row.ID, Folder: row.FolderPath, Kind: row.Kind, ParsedTitle: row.ParsedTitle, ParsedYear: row.ParsedYear,
		TmdbHint: row.TmdbHint, Candidates: candidates, State: row.State, Title: row.TitleID, CreatedAt: row.CreatedAt.UTC(),
	}, nil
}
