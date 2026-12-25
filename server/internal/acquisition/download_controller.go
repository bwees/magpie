package acquisition

import (
	"context"
	"time"

	"magpie/internal/acquisition/api"
	"magpie/internal/domain"
	"magpie/internal/platform/access"
	"magpie/internal/platform/settings"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

type DownloadViewer struct{ User domain.Principal }

type RemoveDownloadRequest struct {
	ID domain.DownloadID `path:"id"`
	// DeleteData also deletes the downloaded data.
	DeleteData bool `query:"deleteData"`
	User       domain.Principal
}

type BlocklistEntryByID struct {
	ID string `path:"id"`
}

// DownloadResponse is one row of Activity → Downloads. The live fields hold the last poll.
type DownloadResponse struct {
	ID          domain.DownloadID  `json:"id"`
	Title       domain.TitleID     `json:"title"`
	TitleName   string             `json:"titleName"`
	Episodes    []domain.EpisodeID `json:"episodes"`
	ReleaseName string             `json:"releaseName"`
	Indexer     string             `json:"indexer"`
	InfoHash    string             `json:"infoHash"`
	Quality     domain.Quality     `json:"quality"`
	CFScore     int                `json:"cfScore"`
	State       api.DownloadState  `json:"state"`
	Progress    float64            `json:"progress"`
	SpeedBps    int64              `json:"speedBps"`
	UploadBps   int64              `json:"uploadBps"`
	ETASeconds  int64              `json:"etaSeconds"`
	Ratio       float64            `json:"ratio"`
	SizeBytes   int64              `json:"sizeBytes"`
	SeedingMode api.SeedingMode    `json:"seedingMode"`
	Trigger     api.SearchTrigger  `json:"trigger"`
	Override    bool               `json:"override"`
	GrabbedAt   time.Time          `json:"grabbedAt"`
	CompletedAt *time.Time         `json:"completedAt,omitzero"`
	Search      *domain.SearchID   `json:"search,omitzero"`
}

type BlocklistEntryResponse struct {
	ID          string              `json:"id"`
	Title       domain.TitleID      `json:"title"`
	TitleName   string              `json:"titleName"`
	InfoHash    string              `json:"infoHash"`
	ReleaseName string              `json:"releaseName"`
	Indexer     string              `json:"indexer"`
	Reason      api.BlocklistReason `json:"reason"`
	At          time.Time           `json:"at"`
	// ExpiresAt is null for a permanent entry.
	ExpiresAt *time.Time `json:"expiresAt,omitzero"`
}

type DownloadOptionsResponse struct {
	BlockedFilesEnabled    bool     `json:"blockedFilesEnabled"`
	BlockedPatterns        []string `json:"blockedPatterns"`
	MetadataTimeoutMinutes int      `json:"metadataTimeoutMinutes"`
	StalledLimitMinutes    int      `json:"stalledLimitMinutes"`
	// SeedingMode is the global "after download" mode: SEED_UNTIL_GOALS or DONT_SEED.
	SeedingMode api.SeedingMode `json:"seedingMode"`
	// SeedRatio and SeedDays are the global seeding goal, whichever comes first.
	SeedRatio float64 `json:"seedRatio"`
	SeedDays  int     `json:"seedDays"`
}

type DownloadOptionsRequest struct {
	BlockedFilesEnabled    bool            `json:"blockedFilesEnabled"`
	BlockedPatterns        []string        `json:"blockedPatterns"`
	MetadataTimeoutMinutes int             `json:"metadataTimeoutMinutes"`
	StalledLimitMinutes    int             `json:"stalledLimitMinutes"`
	SeedingMode            api.SeedingMode `json:"seedingMode"`
	SeedRatio              float64         `json:"seedRatio"`
	SeedDays               int             `json:"seedDays"`
}

// DownloadController serves Activity → Downloads and Blocklist, and Settings → Downloads.
type DownloadController struct {
	downloads *DownloadService
	gate      *access.FileGate
}

func NewDownloadController(d *DownloadService, g *access.FileGate) *DownloadController {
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

func (c *DownloadController) list(ctx context.Context, in DownloadViewer) ([]DownloadResponse, error) {
	views, err := c.downloads.Downloads(ctx)
	if err != nil {
		return nil, err
	}
	views, err = access.Filter(ctx, c.gate, in.User, views, func(v DownloadView) domain.TitleID { return v.Title })
	out := make([]DownloadResponse, 0, len(views))
	for _, v := range views {
		out = append(out, downloadResponse(v))
	}
	return out, err
}

func (c *DownloadController) remove(ctx context.Context, in RemoveDownloadRequest) (gusset.None, error) {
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

func (c *DownloadController) blocklist(ctx context.Context, _ gusset.None) ([]BlocklistEntryResponse, error) {
	views, err := c.downloads.Blocklist(ctx)
	out := make([]BlocklistEntryResponse, 0, len(views))
	for _, v := range views {
		out = append(out, blocklistResponse(v))
	}
	return out, err
}

func (c *DownloadController) unblock(ctx context.Context, in BlocklistEntryByID) (gusset.None, error) {
	_, err := c.downloads.Unblock(ctx, in.ID)
	return gusset.None{}, err
}

func (c *DownloadController) options(ctx context.Context, _ gusset.None) (DownloadOptionsResponse, error) {
	o, err := c.downloads.Options(ctx)
	if err != nil {
		return DownloadOptionsResponse{}, err
	}
	seeding, err := c.downloads.SeedingOptions(ctx)
	return downloadOptionsResponse(o, seeding), err
}

func (c *DownloadController) setOptions(ctx context.Context, in DownloadOptionsRequest) (DownloadOptionsResponse, error) {
	o, seeding, err := c.downloads.SetDownloadSettings(ctx, DownloadOptions{
		BlockedFilesEnabled: in.BlockedFilesEnabled,
		BlockedPatterns:     in.BlockedPatterns,
		MetadataTimeout:     settings.Duration(time.Duration(in.MetadataTimeoutMinutes) * time.Minute),
		StalledLimit:        settings.Duration(time.Duration(in.StalledLimitMinutes) * time.Minute),
	}, SeedingOptions{Mode: in.SeedingMode, Goal: SeedingGoal{Ratio: in.SeedRatio, Days: in.SeedDays}})
	return downloadOptionsResponse(o, seeding), err
}

func downloadResponse(v DownloadView) DownloadResponse {
	r := DownloadResponse{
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

func blocklistResponse(v BlocklistView) BlocklistEntryResponse {
	return BlocklistEntryResponse{
		ID: v.ID, Title: v.Title, TitleName: v.TitleName, InfoHash: v.InfoHash, ReleaseName: v.ReleaseName,
		Indexer: v.Indexer, Reason: v.Reason, At: v.At, ExpiresAt: v.ExpiresAt,
	}
}

func downloadOptionsResponse(o DownloadOptions, seeding SeedingOptions) DownloadOptionsResponse {
	return DownloadOptionsResponse{
		BlockedFilesEnabled:    o.BlockedFilesEnabled,
		BlockedPatterns:        o.BlockedPatterns,
		MetadataTimeoutMinutes: int(o.MetadataTimeout.Std() / time.Minute),
		StalledLimitMinutes:    int(o.StalledLimit.Std() / time.Minute),
		SeedingMode:            seeding.Mode,
		SeedRatio:              seeding.Goal.Ratio,
		SeedDays:               seeding.Goal.Days,
	}
}
