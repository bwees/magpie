package controllers

import (
	"context"
	"net/http"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/services"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

// StorageController serves the storage page.
type StorageController struct {
	library *services.LibraryService
}

func NewStorageController(s *services.LibraryService) *StorageController {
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

func (c *StorageController) overview(ctx context.Context, _ gusset.None) (dtos.StorageResponse, error) {
	o, err := c.library.Storage(ctx)
	return storageResponse(o), err
}

func (c *StorageController) sync(ctx context.Context, _ gusset.None) (dtos.WatchSyncResponse, error) {
	state, err := c.library.StartWatchSync(ctx)
	return watchSyncResponse(state), err
}

func (c *StorageController) keep(ctx context.Context, in dtos.StorageKeepRequest) (gusset.None, error) {
	return gusset.None{}, c.library.SetKept(ctx, in.Scope, in.Kept)
}

func (c *StorageController) deleteFiles(ctx context.Context, in dtos.DeleteFilesRequest) (gusset.None, error) {
	return gusset.None{}, c.library.DeleteFiles(ctx, in.Files)
}

func (c *StorageController) thresholds(ctx context.Context, _ gusset.None) (dtos.StorageThresholdsResponse, error) {
	t, err := c.library.StorageThresholds(ctx)
	return dtos.StorageThresholdsResponse(t), err
}

func (c *StorageController) setThresholds(ctx context.Context, in dtos.StorageThresholdsRequest) (dtos.StorageThresholdsResponse, error) {
	t, err := c.library.SetStorageThresholds(ctx, services.StorageThresholds(in))
	return dtos.StorageThresholdsResponse(t), err
}

func storageResponse(o services.StorageOverview) dtos.StorageResponse {
	disks := make([]dtos.StorageDiskResponse, 0, len(o.Disks))
	for _, d := range o.Disks {
		disks = append(disks, dtos.StorageDiskResponse{
			Paths: d.Paths, TotalBytes: d.Usage.Total, FreeBytes: d.Usage.Free, MagpieBytes: d.Magpie, Error: d.Error,
		})
	}
	titles := make([]dtos.StorageTitleResponse, 0, len(o.Titles))
	for _, t := range o.Titles {
		seasons := make([]dtos.StorageGroupResponse, 0, len(t.Seasons))
		for _, g := range t.Seasons {
			seasons = append(seasons, storageGroupResponse(g))
		}
		titles = append(titles, dtos.StorageTitleResponse{
			Title: t.Title, Name: t.Name, Kind: t.Kind, Year: t.Year,
			Totals: storageGroupResponse(t.StorageGroup), Seasons: seasons,
		})
	}
	return dtos.StorageResponse{
		Disks: disks, Titles: titles, Sync: watchSyncResponse(o.Sync), Thresholds: dtos.StorageThresholdsResponse(o.Thresholds),
	}
}

func storageGroupResponse(g services.StorageGroup) dtos.StorageGroupResponse {
	return dtos.StorageGroupResponse{
		Season: g.Season, Files: g.Files, SizeBytes: g.Size, DurationSeconds: int64(g.Duration.Seconds()),
		ImportedAt: g.ImportedAt, Episodes: g.Episodes, EpisodesWatched: g.EpisodesWatched, Monitored: g.Monitored,
		Watch: dtos.WatchResponse{
			Started: g.Watch.Started, LastPlayedAt: g.Watch.LastPlayedAt, Plays: g.Watch.Plays, Viewers: g.Watch.Viewers,
		},
		Reasons: g.Reasons, Kept: g.Kept,
	}
}

func watchSyncResponse(w services.WatchSync) dtos.WatchSyncResponse {
	return dtos.WatchSyncResponse{
		Running: w.Running, StartedAt: w.StartedAt, SyncedAt: w.SyncedAt, Error: w.Error,
		PlayedPaths: w.PlayedPaths, MatchedPaths: w.MatchedPaths, Trusted: w.Trusted(),
	}
}
