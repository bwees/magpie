package library

import (
	"errors"
	"net/http"
	"time"

	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	"magpie/internal/platform/httpserver"
	"magpie/internal/platform/problem"

	"github.com/go-fuego/fuego"
)

const TypeInvalidStorageThresholds problem.Type = "urn:magpie:problem:invalid-storage-thresholds"

type WatchResponse struct {
	// Started: a Jellyfin user finished or started one of the files.
	Started      bool       `json:"started" validate:"required"`
	LastPlayedAt *time.Time `json:"lastPlayedAt"`
	Plays        int        `json:"plays" validate:"required"`
	Viewers      int        `json:"viewers" validate:"required"`
}

// StorageGroupResponse is a movie, a season, or a series' totals.
type StorageGroupResponse struct {
	// Season is null for a movie or a series' totals.
	Season          *int                 `json:"season"`
	Files           []domain.MediaFileID `json:"files" validate:"required"`
	SizeBytes       int64                `json:"sizeBytes" validate:"required"`
	DurationSeconds int64                `json:"durationSeconds" validate:"required"`
	ImportedAt      time.Time            `json:"importedAt" validate:"required"`
	Episodes        int                  `json:"episodes" validate:"required"`
	EpisodesWatched int                  `json:"episodesWatched" validate:"required"`
	Monitored       bool                 `json:"monitored" validate:"required"`
	Watch           WatchResponse        `json:"watch" validate:"required"`
	// Reasons are NEVER_WATCHED, STALE, FINISHED_SEASON and LARGE; empty on a series' totals.
	Reasons []SuggestionReason `json:"reasons" validate:"required"`
	Kept    bool               `json:"kept" validate:"required"`
}

type StorageTitleResponse struct {
	Title  domain.TitleID       `json:"title" validate:"required"`
	Name   string               `json:"name" validate:"required"`
	Kind   domain.MediaKind     `json:"kind" validate:"required"`
	Year   int                  `json:"year" validate:"required"`
	Totals StorageGroupResponse `json:"totals" validate:"required"`
	// Seasons is empty for a movie.
	Seasons []StorageGroupResponse `json:"seasons" validate:"required"`
}

// StorageDiskResponse is one filesystem holding root folders.
type StorageDiskResponse struct {
	Paths       []string `json:"paths" validate:"required"`
	TotalBytes  int64    `json:"totalBytes" validate:"required"`
	FreeBytes   int64    `json:"freeBytes" validate:"required"`
	MagpieBytes int64    `json:"magpieBytes" validate:"required"`
	// Error says why the size is unknown.
	Error string `json:"error" validate:"required"`
}

type WatchSyncResponse struct {
	Running   bool       `json:"running" validate:"required"`
	StartedAt *time.Time `json:"startedAt"`
	SyncedAt  *time.Time `json:"syncedAt"`
	Error     string     `json:"error" validate:"required"`
	// PlayedPaths counts the videos Jellyfin reported started or played; MatchedPaths those that are Magpie files.
	PlayedPaths  int `json:"playedPaths" validate:"required"`
	MatchedPaths int `json:"matchedPaths" validate:"required"`
	// Trusted is false until a sync succeeded, or when no played video matched a Magpie file: then the
	// watch-based suggestions are off.
	Trusted bool `json:"trusted" validate:"required"`
}

type StorageThresholdsResponse struct {
	NeverWatchedDays   int     `json:"neverWatchedDays" validate:"required"`
	StaleDays          int     `json:"staleDays" validate:"required"`
	FinishedSeasonDays int     `json:"finishedSeasonDays" validate:"required"`
	LargeGBPerHour     float64 `json:"largeGbPerHour" validate:"required"`
}

// StorageThresholdsRequest tunes the suggestions; a zero turns its rule off.
type StorageThresholdsRequest struct {
	NeverWatchedDays   int     `json:"neverWatchedDays"`
	StaleDays          int     `json:"staleDays"`
	FinishedSeasonDays int     `json:"finishedSeasonDays"`
	LargeGBPerHour     float64 `json:"largeGbPerHour"`
}

type StorageResponse struct {
	Disks      []StorageDiskResponse     `json:"disks" validate:"required"`
	Titles     []StorageTitleResponse    `json:"titles" validate:"required"`
	Sync       WatchSyncResponse         `json:"sync" validate:"required"`
	Thresholds StorageThresholdsResponse `json:"thresholds" validate:"required"`
}

// StorageKeepRequest hides a movie, some seasons or a whole series from the suggestions, or shows them again.
type StorageKeepRequest struct {
	Scope domain.StorageScope `json:"scope" validate:"required"`
	Kept  bool                `json:"kept"`
}

type DeleteFilesRequest struct {
	Files []domain.MediaFileID `json:"files" validate:"required,min=1"`
}

// StorageController serves the storage page.
type StorageController struct {
	library *Service
}

func NewStorageController(s *Service) *StorageController {
	return &StorageController{library: s}
}

func (c *StorageController) Register(s *fuego.Server) {
	tags := fuego.OptionTags(tagLibrary)
	fuego.Get(s, "/library/storage", c.overview, tags,
		fuego.OptionOperationID("getStorage"),
		fuego.OptionSummary("Disk usage, every title's size and plays, and what to delete (admin)"))
	fuego.Post(s, "/library/storage/sync", c.sync, tags,
		fuego.OptionOperationID("syncWatchHistory"),
		fuego.OptionSummary("Copy Jellyfin's play history now; nothing happens while a sync runs (admin)"),
		fuego.OptionDefaultStatusCode(http.StatusAccepted))
	fuego.Put(s, "/library/storage/keep", c.keep, tags,
		fuego.OptionOperationID("setStorageKeep"),
		fuego.OptionSummary("Hide a movie, season or series from the suggestions, or show it again (admin)"),
		fuego.OptionDefaultStatusCode(http.StatusNoContent))
	fuego.Post(s, "/library/storage/delete", c.deleteFiles, tags,
		fuego.OptionOperationID("deleteMediaFiles"),
		fuego.OptionSummary("Delete media files from disk; stops at the first that fails (admin)"),
		fuego.OptionDefaultStatusCode(http.StatusNoContent))
	fuego.Get(s, "/library/storage/thresholds", c.thresholds, tags,
		fuego.OptionOperationID("getStorageThresholds"),
		fuego.OptionSummary("The thresholds the storage suggestions use (admin)"))
	fuego.Put(s, "/library/storage/thresholds", c.setThresholds, tags,
		fuego.OptionOperationID("setStorageThresholds"),
		fuego.OptionSummary("Change the thresholds the storage suggestions use; a zero turns a rule off (admin)"))
}

func (c *StorageController) overview(ctx fuego.ContextNoBody) (StorageResponse, error) {
	if err := httpserver.RequireAdmin(ctx.Context()); err != nil {
		return StorageResponse{}, err
	}
	o, err := c.library.Storage(ctx.Context())
	if err != nil {
		return StorageResponse{}, err
	}
	return storageResponse(o), nil
}

func (c *StorageController) sync(ctx fuego.ContextNoBody) (WatchSyncResponse, error) {
	if err := httpserver.RequireAdmin(ctx.Context()); err != nil {
		return WatchSyncResponse{}, err
	}
	state, err := c.library.StartWatchSync(ctx.Context())
	return watchSyncResponse(state), err
}

func (c *StorageController) keep(ctx fuego.ContextWithBody[StorageKeepRequest]) (any, error) {
	if err := httpserver.RequireAdmin(ctx.Context()); err != nil {
		return nil, err
	}
	body, err := ctx.Body()
	if err != nil {
		return nil, err
	}
	return nil, scopeProblem(c.library.SetKept(ctx.Context(), body.Scope, body.Kept))
}

func scopeProblem(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidScope):
		return problem.New(problem.TypeInvalidScope, http.StatusBadRequest, err.Error())
	case errors.Is(err, catalogapi.ErrNotFound):
		return problem.New(problem.TypeNotFound, http.StatusNotFound, "No such title")
	}
	return err
}

func (c *StorageController) deleteFiles(ctx fuego.ContextWithBody[DeleteFilesRequest]) (any, error) {
	if err := httpserver.RequireAdmin(ctx.Context()); err != nil {
		return nil, err
	}
	body, err := ctx.Body()
	if err != nil {
		return nil, err
	}
	return nil, libraryProblem(c.library.DeleteFiles(ctx.Context(), body.Files))
}

func (c *StorageController) thresholds(ctx fuego.ContextNoBody) (StorageThresholdsResponse, error) {
	if err := httpserver.RequireAdmin(ctx.Context()); err != nil {
		return StorageThresholdsResponse{}, err
	}
	t, err := c.library.StorageThresholds(ctx.Context())
	return StorageThresholdsResponse(t), err
}

func (c *StorageController) setThresholds(ctx fuego.ContextWithBody[StorageThresholdsRequest]) (StorageThresholdsResponse, error) {
	if err := httpserver.RequireAdmin(ctx.Context()); err != nil {
		return StorageThresholdsResponse{}, err
	}
	body, err := ctx.Body()
	if err != nil {
		return StorageThresholdsResponse{}, err
	}
	if body.NeverWatchedDays < 0 || body.StaleDays < 0 || body.FinishedSeasonDays < 0 || body.LargeGBPerHour < 0 {
		return StorageThresholdsResponse{}, problem.New(TypeInvalidStorageThresholds, http.StatusBadRequest, "Thresholds can't be negative")
	}
	t, err := c.library.SetStorageThresholds(ctx.Context(), StorageThresholds(body))
	return StorageThresholdsResponse(t), err
}

func storageResponse(o StorageOverview) StorageResponse {
	disks := make([]StorageDiskResponse, 0, len(o.Disks))
	for _, d := range o.Disks {
		disks = append(disks, StorageDiskResponse{
			Paths: d.Paths, TotalBytes: d.Usage.Total, FreeBytes: d.Usage.Free, MagpieBytes: d.Magpie, Error: d.Error,
		})
	}
	titles := make([]StorageTitleResponse, 0, len(o.Titles))
	for _, t := range o.Titles {
		seasons := make([]StorageGroupResponse, 0, len(t.Seasons))
		for _, g := range t.Seasons {
			seasons = append(seasons, storageGroupResponse(g))
		}
		titles = append(titles, StorageTitleResponse{
			Title: t.Title, Name: t.Name, Kind: t.Kind, Year: t.Year,
			Totals: storageGroupResponse(t.StorageGroup), Seasons: seasons,
		})
	}
	return StorageResponse{
		Disks: disks, Titles: titles, Sync: watchSyncResponse(o.Sync), Thresholds: StorageThresholdsResponse(o.Thresholds),
	}
}

func storageGroupResponse(g StorageGroup) StorageGroupResponse {
	reasons := g.Reasons
	if reasons == nil {
		reasons = []SuggestionReason{}
	}
	return StorageGroupResponse{
		Season: g.Season, Files: g.Files, SizeBytes: g.Size, DurationSeconds: int64(g.Duration.Seconds()),
		ImportedAt: g.ImportedAt, Episodes: g.Episodes, EpisodesWatched: g.EpisodesWatched, Monitored: g.Monitored,
		Watch: WatchResponse{
			Started: g.Watch.Started, LastPlayedAt: g.Watch.LastPlayedAt, Plays: g.Watch.Plays, Viewers: g.Watch.Viewers,
		},
		Reasons: reasons, Kept: g.Kept,
	}
}

func watchSyncResponse(w WatchSync) WatchSyncResponse {
	return WatchSyncResponse{
		Running: w.Running, StartedAt: w.StartedAt, SyncedAt: w.SyncedAt, Error: w.Error,
		PlayedPaths: w.PlayedPaths, MatchedPaths: w.MatchedPaths, Trusted: w.Trusted(),
	}
}
