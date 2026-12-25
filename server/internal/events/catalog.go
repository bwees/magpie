package events

import (
	"magpie/internal/domain"
)

const (
	TypeTitleAdded          = "catalog.TitleAdded"
	TypeTitleAddFailed      = "catalog.TitleAddFailed"
	TypeMonitoringChanged   = "catalog.MonitoringChanged"
	TypeProfileChanged      = "catalog.ProfileChanged"
	TypeScanFolderMatched   = "catalog.ScanFolderMatched"
	TypeLanguagesChanged    = "catalog.LanguagesChanged"
	TypeEpisodesAnnounced   = "catalog.EpisodesAnnounced"
	TypeWantedReleased      = "catalog.WantedReleased"
	TypeEpisodesUnreleased  = "catalog.EpisodesUnreleased"
	TypeEpisodeGroupChanged = "catalog.EpisodeGroupChanged"
	TypeTitleRemoved        = "catalog.TitleRemoved"
)

// TitleAddFailed.Reason values.
const (
	TitleAddFailedTmdbNotFound     = "TMDB_NOT_FOUND"
	TitleAddFailedTmdbUnauthorized = "TMDB_UNAUTHORIZED"
	TitleAddFailedTmdbUnavailable  = "TMDB_UNAVAILABLE"
)

// TitleAdded: a new Title was created and its metadata stored.
type TitleAdded struct {
	Title       domain.TitleID     `json:"title"`
	Kind        domain.MediaKind   `json:"kind"`
	External    domain.ExternalIDs `json:"external"`
	Profile     domain.ProfileID   `json:"profile"`
	Monitored   []domain.EpisodeID `json:"monitored"` // empty for movies
	Released    bool               `json:"released"`
	RequestedBy *domain.UserID     `json:"requestedBy"`
	RequestID   *domain.RequestID  `json:"requestId"`  // correlation for Requests; nil unless Origin = REQUEST
	Origin      domain.Origin      `json:"origin"`     // REQUEST | MANUAL | LIBRARY_SCAN | MIGRATION
	ScanFolder  string             `json:"scanFolder"` // set when Origin = LIBRARY_SCAN: the folder Library reported
}

func (TitleAdded) Type() string { return TypeTitleAdded }

func (TitleAdded) Recorded() bool { return true }

// TitleAddFailed: a RequestApproved could not create the Title.
type TitleAddFailed struct {
	Tmdb      domain.TmdbID     `json:"tmdb"`
	Kind      domain.MediaKind  `json:"kind"`
	RequestID *domain.RequestID `json:"requestId"`
	Reason    string            `json:"reason"` // TitleAddFailedTmdb*
}

func (TitleAddFailed) Type() string { return TypeTitleAddFailed }

func (TitleAddFailed) Recorded() bool { return true }

// MonitoringChanged: episodes or the movie were (un)monitored.
type MonitoringChanged struct {
	Title     domain.TitleID     `json:"title"`
	Added     []domain.EpisodeID `json:"added"`
	Removed   []domain.EpisodeID `json:"removed"`
	Movie     *bool              `json:"movie"`     // set for movies
	RequestID *domain.RequestID  `json:"requestId"` // set when caused by a request
}

func (MonitoringChanged) Type() string { return TypeMonitoringChanged }

func (MonitoringChanged) Recorded() bool { return true }

// ProfileChanged: the Title's quality profile assignment changed.
type ProfileChanged struct {
	Title domain.TitleID   `json:"title"`
	From  domain.ProfileID `json:"from"`
	To    domain.ProfileID `json:"to"`
}

func (ProfileChanged) Type() string { return TypeProfileChanged }

func (ProfileChanged) Recorded() bool { return true }

// ScanFolderMatched: a folder reported by library.FolderFound now belongs to a Title
// (auto-matched or confirmed in the review queue). Library links the files.
type ScanFolderMatched struct {
	Folder string         `json:"folder"`
	Title  domain.TitleID `json:"title"`
}

func (ScanFolderMatched) Type() string { return TypeScanFolderMatched }

func (ScanFolderMatched) Recorded() bool { return true }

// LanguagesChanged: the global wanted-language list or a Title's override changed.
type LanguagesChanged struct {
	Title     *domain.TitleID         `json:"title"`     // nil = global list changed
	Languages []domain.WantedLanguage `json:"languages"` // new effective list (for Title) or new global list
}

func (LanguagesChanged) Type() string { return TypeLanguagesChanged }

func (LanguagesChanged) Recorded() bool { return true }

// EpisodesAnnounced: a metadata refresh found new episodes for a series.
type EpisodesAnnounced struct {
	Title    domain.TitleID      `json:"title"`
	Episodes []domain.EpisodeRef `json:"episodes"`
}

func (EpisodesAnnounced) Type() string { return TypeEpisodesAnnounced }

func (EpisodesAnnounced) Recorded() bool { return true }

// WantedReleased: monitored items crossed their release point.
type WantedReleased struct {
	Title    domain.TitleID     `json:"title"`
	Episodes []domain.EpisodeID `json:"episodes"` // empty for a movie
}

func (WantedReleased) Type() string { return TypeWantedReleased }

func (WantedReleased) Recorded() bool { return true }

// EpisodesUnreleased: a refresh moved released episodes' air dates into the future.
type EpisodesUnreleased struct {
	Title    domain.TitleID     `json:"title"`
	Episodes []domain.EpisodeID `json:"episodes"`
}

func (EpisodesUnreleased) Type() string { return TypeEpisodesUnreleased }

func (EpisodesUnreleased) Recorded() bool { return true }

// EpisodeGroupChanged: the numbering of a series changed.
type EpisodeGroupChanged struct {
	Title   domain.TitleID `json:"title"`
	GroupID string         `json:"groupId"` // "" = aired order
	Moves   []EpisodeMove  `json:"moves"`
}

type EpisodeMove struct {
	Episode    domain.EpisodeID `json:"episode"`
	FromSeason int              `json:"fromSeason"`
	FromNo     int              `json:"fromNo"`
	ToSeason   int              `json:"toSeason"`
	ToNo       int              `json:"toNo"`
}

func (EpisodeGroupChanged) Type() string { return TypeEpisodeGroupChanged }

func (EpisodeGroupChanged) Recorded() bool { return true }

// TitleRemoved: the Title was deleted from Magpie.
type TitleRemoved struct {
	Title       domain.TitleID `json:"title"`
	DeleteFiles bool           `json:"deleteFiles"`
}

func (TitleRemoved) Type() string { return TypeTitleRemoved }

func (TitleRemoved) Recorded() bool { return true }

// CatalogMessages lists every event and command this package declares, for the history and the live events.
func CatalogMessages() []domain.Message {
	return []domain.Message{
		TitleAdded{},
		TitleAddFailed{},
		MonitoringChanged{},
		ProfileChanged{},
		ScanFolderMatched{},
		LanguagesChanged{},
		EpisodesAnnounced{},
		WantedReleased{},
		EpisodesUnreleased{},
		EpisodeGroupChanged{},
		TitleRemoved{},
	}
}
