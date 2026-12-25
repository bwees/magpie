package library

import (
	"context"
	"net/http"
	"time"

	"magpie/internal/domain"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

type WatchResponse struct {
	// Started: a Jellyfin user finished or started one of the files.
	Started      bool       `json:"started"`
	LastPlayedAt *time.Time `json:"lastPlayedAt"`
	Plays        int        `json:"plays"`
	Viewers      int        `json:"viewers"`
}

// StorageGroupResponse is a movie, a season, or a series' totals.
type StorageGroupResponse struct {
	// Season is null for a movie or a series' totals.
	Season          *int                 `json:"season"`
	Files           []domain.MediaFileID `json:"files"`
	SizeBytes       int64                `json:"sizeBytes"`
	DurationSeconds int64                `json:"durationSeconds"`
	ImportedAt      time.Time            `json:"importedAt"`
	Episodes        int                  `json:"episodes"`
	EpisodesWatched int                  `json:"episodesWatched"`
	Monitored       bool                 `json:"monitored"`
	Watch           WatchResponse        `json:"watch"`
	// Reasons are NEVER_WATCHED, STALE, FINISHED_SEASON and LARGE; empty on a series' totals.
	Reasons []SuggestionReason `json:"reasons"`
	Kept    bool               `json:"kept"`
}

type StorageTitleResponse struct {
	Title  domain.TitleID       `json:"title"`
	Name   string               `json:"name"`
	Kind   domain.MediaKind     `json:"kind"`
	Year   int                  `json:"year"`
	Totals StorageGroupResponse `json:"totals"`
	// Seasons is empty for a movie.
	Seasons []StorageGroupResponse `json:"seasons"`
}

// StorageDiskResponse is one filesystem holding root folders.
type StorageDiskResponse struct {
	Paths       []string `json:"paths"`
	TotalBytes  int64    `json:"totalBytes"`
	FreeBytes   int64    `json:"freeBytes"`
	MagpieBytes int64    `json:"magpieBytes"`
	// Error says why the size is unknown.
	Error string `json:"error"`
}

type WatchSyncResponse struct {
	Running   bool       `json:"running"`
	StartedAt *time.Time `json:"startedAt"`
	SyncedAt  *time.Time `json:"syncedAt"`
	Error     string     `json:"error"`
	// PlayedPaths counts the videos Jellyfin reported started or played; MatchedPaths those that are Magpie files.
	PlayedPaths  int `json:"playedPaths"`
	MatchedPaths int `json:"matchedPaths"`
	// Trusted is false until a sync succeeded, or when no played video matched a Magpie file: then the
	// watch-based suggestions are off.
	Trusted bool `json:"trusted"`
}

type StorageThresholdsResponse struct {
	NeverWatchedDays   int     `json:"neverWatchedDays"`
	StaleDays          int     `json:"staleDays"`
	FinishedSeasonDays int     `json:"finishedSeasonDays"`
	LargeGBPerHour     float64 `json:"largeGbPerHour"`
}

// StorageThresholdsRequest tunes the suggestions; a zero turns its rule off.
type StorageThresholdsRequest struct {
	NeverWatchedDays   int     `json:"neverWatchedDays" minimum:"0"`
	StaleDays          int     `json:"staleDays" minimum:"0"`
	FinishedSeasonDays int     `json:"finishedSeasonDays" minimum:"0"`
	LargeGBPerHour     float64 `json:"largeGbPerHour" minimum:"0"`
}

type StorageResponse struct {
	Disks      []StorageDiskResponse     `json:"disks"`
	Titles     []StorageTitleResponse    `json:"titles"`
	Sync       WatchSyncResponse         `json:"sync"`
	Thresholds StorageThresholdsResponse `json:"thresholds"`
}

// StorageKeepRequest hides a movie, some seasons or a whole series from the suggestions, or shows them again.
type StorageKeepRequest struct {
	Scope domain.StorageScope `json:"scope"`
	Kept  bool                `json:"kept"`
}

type DeleteFilesRequest struct {
	Files []domain.MediaFileID `json:"files" minItems:"1"`
}

// StorageController serves the storage page.
type StorageController struct {
	library *Service
}

func NewStorageController(s *Service) *StorageController {
	return &StorageController{library: s}
}

func (c *StorageController) RegisterRoutes(r *web.Router) {
	admin := web.Needs(domain.PermissionAdmin)
	r.Get("/library/storage", c.overview, web.Route{Access: admin, ID: "getStorage", Summary: "Disk usage, every title's size and plays, and what to delete (admin)"})
	r.Post("/library/storage/sync", c.sync, web.Route{Access: admin, Status: http.StatusAccepted, ID: "syncWatchHistory", Summary: "Copy Jellyfin's play history now; nothing happens while a sync runs (admin)"})
	r.Put("/library/storage/keep", c.keep, web.Route{Access: admin, ID: "setStorageKeep", Summary: "Hide a movie, season or series from the suggestions, or show it again (admin)"})
	r.Post("/library/storage/delete", c.deleteFiles, web.Route{Access: admin, Timeout: deleteTimeout, ID: "deleteMediaFiles", Summary: "Delete media files from disk; stops at the first that fails (admin)"})
	r.Get("/library/storage/thresholds", c.thresholds, web.Route{Access: admin, ID: "getStorageThresholds", Summary: "The thresholds the storage suggestions use (admin)"})
	r.Put("/library/storage/thresholds", c.setThresholds, web.Route{Access: admin, ID: "setStorageThresholds", Summary: "Change the thresholds the storage suggestions use; a zero turns a rule off (admin)"})
}

func (c *StorageController) overview(ctx context.Context, _ gusset.None) (StorageResponse, error) {
	o, err := c.library.Storage(ctx)
	return storageResponse(o), err
}

func (c *StorageController) sync(ctx context.Context, _ gusset.None) (WatchSyncResponse, error) {
	state, err := c.library.StartWatchSync(ctx)
	return watchSyncResponse(state), err
}

func (c *StorageController) keep(ctx context.Context, in StorageKeepRequest) (gusset.None, error) {
	return gusset.None{}, c.library.SetKept(ctx, in.Scope, in.Kept)
}

func (c *StorageController) deleteFiles(ctx context.Context, in DeleteFilesRequest) (gusset.None, error) {
	return gusset.None{}, c.library.DeleteFiles(ctx, in.Files)
}

func (c *StorageController) thresholds(ctx context.Context, _ gusset.None) (StorageThresholdsResponse, error) {
	t, err := c.library.StorageThresholds(ctx)
	return StorageThresholdsResponse(t), err
}

func (c *StorageController) setThresholds(ctx context.Context, in StorageThresholdsRequest) (StorageThresholdsResponse, error) {
	t, err := c.library.SetStorageThresholds(ctx, StorageThresholds(in))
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
	return StorageGroupResponse{
		Season: g.Season, Files: g.Files, SizeBytes: g.Size, DurationSeconds: int64(g.Duration.Seconds()),
		ImportedAt: g.ImportedAt, Episodes: g.Episodes, EpisodesWatched: g.EpisodesWatched, Monitored: g.Monitored,
		Watch: WatchResponse{
			Started: g.Watch.Started, LastPlayedAt: g.Watch.LastPlayedAt, Plays: g.Watch.Plays, Viewers: g.Watch.Viewers,
		},
		Reasons: g.Reasons, Kept: g.Kept,
	}
}

func watchSyncResponse(w WatchSync) WatchSyncResponse {
	return WatchSyncResponse{
		Running: w.Running, StartedAt: w.StartedAt, SyncedAt: w.SyncedAt, Error: w.Error,
		PlayedPaths: w.PlayedPaths, MatchedPaths: w.MatchedPaths, Trusted: w.Trusted(),
	}
}
