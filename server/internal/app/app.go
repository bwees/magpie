// Package app composes Magpie from its layers, so main and the flow tests start the same application.
package app

import (
	"magpie/internal/clients/arr"
	"magpie/internal/clients/disk"
	"magpie/internal/clients/ffprobe"
	"magpie/internal/clients/jellyfin"
	"magpie/internal/clients/opensubtitles"
	"magpie/internal/clients/prowlarr"
	"magpie/internal/clients/qbittorrent"
	"magpie/internal/clients/shoutrrr"
	"magpie/internal/clients/subsync"
	"magpie/internal/clients/tmdb"
	"magpie/internal/clients/trash"
	"magpie/internal/config"
	"magpie/internal/controllers"
	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/middleware"
	"magpie/internal/providers"
	"magpie/internal/repositories"
	"magpie/internal/restart"
	"magpie/internal/services"
	"magpie/internal/settings"
	"magpie/internal/workflows"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/river"
	"github.com/bwees/gusset/session"
	"github.com/bwees/gusset/web"
)

const (
	Controller gusset.Layer = "controller"
	Middleware gusset.Layer = "middleware"
	Workflow   gusset.Layer = "workflow"
	Service    gusset.Layer = "service"
	Provider   gusset.Layer = "provider"
	Repository gusset.Layer = "repository"
	Client     gusset.Layer = "client"
	Database   gusset.Layer = "database"
)

// rules says which layers a layer can use. Only a workflow uses more than one service.
var rules = gusset.Rules{
	Controller: {Workflow, Service, Provider},
	Middleware: {Service, Provider},
	Workflow:   {Workflow, Service, Provider, Repository, Client, Database},
	Service:    {Provider, Repository, Client, Database},
	Provider:   {Provider, Repository, Client, Database},
	Repository: {Repository, Client, Database},
	Client:     {Client, Database},
	Database:   {Database},
}

// Logic is everything between the transport and the outside systems.
var Logic = gusset.Module{Name: "logic", Layers: gusset.Layers{
	Workflow: {workflows.NewImporters, workflows.NewArrImportWorkflow, workflows.NewTranscodeLoop},
	Service: {
		services.NewActivityService,
		services.NewAgentService,
		services.NewBackupService,
		services.NewCatalogService,
		services.NewConnectionService,
		services.NewCutoffService,
		services.NewDownloadService,
		services.NewIdentityService,
		services.NewIndexerService,
		services.NewLibraryService,
		services.NewQualityImportService,
		services.NewQualityService,
		services.NewRequestService,
		services.NewSearchService,
		services.NewSeerrService,
		services.NewSetupService,
		services.NewSubtitleService,
		services.NewTranscodeService,
		services.NewTrashSyncService,
	},
	Provider: {
		services.NewBase,
		providers.NewAgentHub,
		providers.NewFileGate,
		providers.NewHealthChecker,
		providers.NewLifetime,
		providers.NewLiveProgress,
		providers.NewSearchQueue,
		providers.NewSearchRegistry,
		providers.NewTransferGate,
		providers.NewWake,
		func() services.Timings { return services.DefaultTimings },
	},
}}

// Storage is the database and its repositories.
var Storage = gusset.Module{Name: "storage", Layers: gusset.Layers{
	Repository: {
		repositories.NewAcquisitionRepository,
		repositories.NewActivityRepository,
		repositories.NewAgentRepository,
		repositories.NewArrImportRepository,
		repositories.NewCatalogRepository,
		repositories.NewImageCache,
		repositories.NewLibraryRepository,
		repositories.NewQualityRepository,
		repositories.NewRequestRepository,
		repositories.NewSessionRepository,
		repositories.NewSubtitleRepository,
		repositories.NewTranscodeRepository,
		repositories.NewUserRepository,
	},
	Database: {database.OpenWriter, database.New, settings.NewStore},
}}

var transport = gusset.Module{Name: "transport", Layers: gusset.Layers{
	Middleware: {middleware.NewSignIn, middleware.NewSetupGate},
	Controller: {
		controllers.NewAccessController,
		controllers.NewActivityController,
		controllers.NewAgentSocketController,
		controllers.NewAutomaticSearchController,
		controllers.NewBackupController,
		controllers.NewCatalogController,
		controllers.NewConnectionController,
		controllers.NewCutoffController,
		controllers.NewDownloadController,
		controllers.NewIdentityController,
		controllers.NewIndexerController,
		controllers.NewLibraryController,
		controllers.NewLiveController,
		controllers.NewArrImportController,
		controllers.NewQualityController,
		controllers.NewRequestController,
		controllers.NewScanController,
		controllers.NewScanReviewController,
		controllers.NewSearchController,
		controllers.NewSeerrController,
		controllers.NewSiteController,
		controllers.NewStorageController,
		controllers.NewSubtitleController,
		controllers.NewTranscodeController,
		controllers.NewTransferController,
	},
}}

var outside = gusset.Module{Name: "clients", Layers: gusset.Layers{Client: {
	arr.New,
	disk.NewFileStat, disk.NewFileSystem, disk.NewHasher, disk.NewSidecarFiles, disk.NewArrImportDisk,
	ffprobe.New,
	jellyfin.NewAccess, jellyfin.NewAuth, jellyfin.NewLibrary,
	opensubtitles.New,
	prowlarr.NewFromSettings,
	qbittorrent.NewFromSettings,
	shoutrrr.New,
	func() *subsync.Syncer { return subsync.New(subsync.FFmpeg{}) },
	tmdb.New, tmdb.NewArrImport,
	trash.New,
	func() providers.Probes {
		return providers.Probes{
			tmdb.NewHealthProbe(), qbittorrent.NewHealthProbe(), prowlarr.NewHealthProbe(), jellyfin.NewHealthProbe(),
			opensubtitles.NewHealthProbe(),
		}
	},
}}}

// New returns the application. It sets restarts when a user asks for a restart.
func New(restarts *restart.Request) func(config.Config) gusset.App {
	return func(c config.Config) gusset.App {
		c.Web.Port = c.Port
		return gusset.App{
			Modules: []gusset.Module{
				{Name: "magpie", Layers: gusset.Layers{Provider: {
					func(p *gusset.Process) *restart.Restarter { return restart.New(p, restarts) },
				}}},
				web.Module(c.Web), river.Module(river.SQLite), session.Module[models.Session](c.Session),
				outside, Storage, Logic, transport,
			},
			Rules: rules,
		}
	}
}
