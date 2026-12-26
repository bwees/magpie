package controllers

import (
	"context"
	"time"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/providers"
	"magpie/internal/services"
	"magpie/internal/settings"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

// DownloadController serves Activity → Downloads and Blocklist, and Settings → Downloads.
type DownloadController struct {
	downloads *services.DownloadService
	gate      *providers.FileGate
}

func NewDownloadController(d *services.DownloadService, g *providers.FileGate) *DownloadController {
	return &DownloadController{downloads: d, gate: g}
}

func (c *DownloadController) RegisterRoutes(r *web.Router) {
	admin, manager := web.Needs(domain.PermissionAdmin), web.Needs(domain.PermissionManageFiles)
	r.Get("/acquisition/downloads", c.list, web.Route{Access: manager, ID: "listDownloads", Summary: "Downloads still in qBittorrent with their last polled progress, newest first; file managers see their titles' only"})
	r.Delete("/acquisition/downloads/{id}", c.remove, web.Route{Access: manager, ID: "removeDownload", Summary: "Remove a download from qBittorrent, with its data when deleteData is set (file managers)"})
	r.Get("/acquisition/blocklist", c.blocklist, web.Route{Access: admin, ID: "listBlocklist", Summary: "Every blocklist entry, newest first, expired temporary ones included (admin)"})
	r.Delete("/acquisition/blocklist/{id}", c.unblock, web.Route{Access: admin, ID: "removeBlocklistEntry", Summary: "Remove a blocklist entry so its release can be grabbed again (admin)"})
	r.Get("/acquisition/download-options", c.options, web.Route{Access: admin, ID: "getDownloadOptions", Summary: "Blocked-file check, blocked patterns, metadata timeout and stalled limit (admin)"})
	r.Put("/acquisition/download-options", c.setOptions, web.Route{Access: admin, ID: "setDownloadOptions", Summary: "Change the blocked-file check and download timeouts (admin)"})
}

func (c *DownloadController) list(ctx context.Context, in dtos.DownloadViewer) ([]dtos.DownloadResponse, error) {
	views, err := c.downloads.Downloads(ctx)
	if err != nil {
		return nil, err
	}
	views, err = providers.Filter(ctx, c.gate, in.User, views, func(v services.DownloadView) domain.TitleID { return v.Title })
	out := make([]dtos.DownloadResponse, 0, len(views))
	for _, v := range views {
		out = append(out, downloadResponse(v))
	}
	return out, err
}

func (c *DownloadController) remove(ctx context.Context, in dtos.RemoveDownloadRequest) (gusset.None, error) {
	title, err := c.downloads.DownloadTitle(ctx, in.ID)
	if err != nil {
		return gusset.None{}, err
	}
	if err := c.gate.Require(ctx, in.User, title); err != nil {
		return gusset.None{}, err
	}
	_, err = c.downloads.Remove(ctx, in.ID, in.DeleteData)
	return gusset.None{}, err
}

func (c *DownloadController) blocklist(ctx context.Context, _ gusset.None) ([]dtos.BlocklistEntryResponse, error) {
	views, err := c.downloads.Blocklist(ctx)
	out := make([]dtos.BlocklistEntryResponse, 0, len(views))
	for _, v := range views {
		out = append(out, blocklistResponse(v))
	}
	return out, err
}

func (c *DownloadController) unblock(ctx context.Context, in dtos.BlocklistEntryByID) (gusset.None, error) {
	_, err := c.downloads.Unblock(ctx, in.ID)
	return gusset.None{}, err
}

func (c *DownloadController) options(ctx context.Context, _ gusset.None) (dtos.DownloadOptionsResponse, error) {
	o, err := c.downloads.Options(ctx)
	if err != nil {
		return dtos.DownloadOptionsResponse{}, err
	}
	seeding, err := c.downloads.SeedingOptions(ctx)
	return downloadOptionsResponse(o, seeding), err
}

func (c *DownloadController) setOptions(ctx context.Context, in dtos.DownloadOptionsRequest) (dtos.DownloadOptionsResponse, error) {
	o, seeding, err := c.downloads.SetDownloadSettings(ctx, services.DownloadOptions{
		BlockedFilesEnabled: in.BlockedFilesEnabled,
		BlockedPatterns:     in.BlockedPatterns,
		MetadataTimeout:     settings.Duration(time.Duration(in.MetadataTimeoutMinutes) * time.Minute),
		StalledLimit:        settings.Duration(time.Duration(in.StalledLimitMinutes) * time.Minute),
	}, services.SeedingOptions{Mode: in.SeedingMode, Goal: services.SeedingGoal{Ratio: in.SeedRatio, Days: in.SeedDays}})
	return downloadOptionsResponse(o, seeding), err
}

func downloadResponse(v services.DownloadView) dtos.DownloadResponse {
	r := dtos.DownloadResponse{
		ID: v.ID, Title: v.Title, TitleName: v.TitleName, Episodes: v.Episodes, ReleaseName: v.ReleaseName,
		Indexer: v.Indexer, InfoHash: v.InfoHash, Quality: v.Quality, CFScore: v.CFScore, State: v.State,
		Progress: v.Progress, SizeBytes: v.SizeBytes, SeedingMode: v.SeedingMode, Trigger: v.Trigger,
		Override: v.Override, GrabbedAt: v.GrabbedAt, CompletedAt: v.CompletedAt, Search: v.Search,
	}
	if v.Live != nil {
		r.State, r.Progress, r.SpeedBps, r.UploadBps, r.Ratio = v.Live.State, v.Live.Progress, v.Live.SpeedBps, v.Live.UploadBps, v.Live.Ratio
		r.ETASeconds = int64(v.Live.ETA.Std() / time.Second)
	}
	return r
}

func blocklistResponse(v services.BlocklistView) dtos.BlocklistEntryResponse {
	return dtos.BlocklistEntryResponse{
		ID: v.ID, Title: v.Title, TitleName: v.TitleName, InfoHash: v.InfoHash, ReleaseName: v.ReleaseName,
		Indexer: v.Indexer, Reason: v.Reason, At: v.At, ExpiresAt: v.ExpiresAt,
	}
}

func downloadOptionsResponse(o services.DownloadOptions, seeding services.SeedingOptions) dtos.DownloadOptionsResponse {
	return dtos.DownloadOptionsResponse{
		BlockedFilesEnabled:    o.BlockedFilesEnabled,
		BlockedPatterns:        o.BlockedPatterns,
		MetadataTimeoutMinutes: int(o.MetadataTimeout.Std() / time.Minute),
		StalledLimitMinutes:    int(o.StalledLimit.Std() / time.Minute),
		SeedingMode:            seeding.Mode,
		SeedRatio:              seeding.Goal.Ratio,
		SeedDays:               seeding.Goal.Days,
	}
}
