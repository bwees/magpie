// Package app lists every component of the server, so main and the flow tests start the same application.
package app

import (
	"magpie/internal/acquisition"
	acquisitionapi "magpie/internal/acquisition/api"
	"magpie/internal/activity"
	activityapi "magpie/internal/activity/api"
	"magpie/internal/adapters/arr"
	"magpie/internal/adapters/disk"
	"magpie/internal/adapters/ffprobe"
	"magpie/internal/adapters/jellyfin"
	"magpie/internal/adapters/opensubtitles"
	"magpie/internal/adapters/prowlarr"
	"magpie/internal/adapters/qbittorrent"
	"magpie/internal/adapters/shoutrrr"
	"magpie/internal/adapters/subsync"
	"magpie/internal/adapters/tmdb"
	"magpie/internal/adapters/trash"
	"magpie/internal/catalog"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/identity"
	"magpie/internal/library"
	libraryapi "magpie/internal/library/api"
	"magpie/internal/platform/access"
	"magpie/internal/platform/backup"
	"magpie/internal/platform/config"
	"magpie/internal/platform/connections"
	"magpie/internal/platform/db"
	"magpie/internal/platform/health"
	"magpie/internal/platform/live"
	"magpie/internal/platform/migrate"
	"magpie/internal/platform/restart"
	"magpie/internal/platform/settings"
	"magpie/internal/platform/site"
	"magpie/internal/requests"
	"magpie/internal/subtitles"
	"magpie/internal/transcode"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/river"
	"github.com/bwees/gusset/session"
	"github.com/bwees/gusset/web"
)

// Migrations are the tables of the platform and of every context.
func Migrations() []db.MigrationSet {
	return []db.MigrationSet{
		db.PlatformMigrations(), identity.Migrations(), catalog.Migrations(), requests.Migrations(), library.Migrations(),
		acquisition.Migrations(), subtitles.Migrations(), transcode.Migrations(), activity.Migrations(),
	}
}

// New returns the application. It sets restarts when a user asks for a restart.
func New(restarts *restart.Request) func(config.Config) gusset.App {
	return func(c config.Config) gusset.App {
		c.Web.Port = c.Port
		return gusset.App{Modules: []gusset.Module{
			platform(restarts), adapters, migrate.Module,
			identity.Module, catalog.Module, requests.Module, library.Module, acquisition.Module, subtitles.Module,
			transcode.Module, activity.Module,
			web.Module(c.Web), river.Module(river.SQLite), session.Module[identity.Session](c.Session),
		}}
	}
}

func platform(restarts *restart.Request) gusset.Module {
	return gusset.Module{Name: "magpie", Layers: gusset.Layers{
		"controller": {
			access.NewController, backup.NewController, connections.NewController, live.NewController, site.NewController,
		},
		"service": {
			access.NewFileGate, backup.NewService, connections.NewService, health.NewChecker,
			func(p *gusset.Process) *restart.Restarter { return restart.New(p, restarts) },
		},
		"database": {db.OpenWriter, Migrations, db.New, settings.NewStore},
	}}
}

var adapters = gusset.Module{Name: "adapters", Layers: gusset.Layers{"adapter": {
	arr.New, tmdb.New, trash.New, shoutrrr.New, opensubtitles.New, ffprobe.New,
	prowlarr.NewFromSettings, qbittorrent.NewFromSettings,
	jellyfin.NewAuth, jellyfin.NewLibrary, jellyfin.NewAccess,
	disk.NewFileSystem, disk.NewHasher, disk.NewSidecarFiles, disk.NewFileStat,
	func() *subsync.Syncer { return subsync.New(subsync.FFmpeg{}) },
	newMigrationTMDB,
	func() migrate.OSDisk { return migrate.OSDisk{} },
	func(c catalogapi.Importer, a acquisitionapi.Importer, l libraryapi.Importer, ac activityapi.Importer) migrate.Importers {
		return migrate.Importers{Catalog: c, Acquisition: a, Library: l, Activity: ac}
	},
	func() health.Probes {
		return health.Probes{
			tmdb.NewHealthProbe(), qbittorrent.NewHealthProbe(), prowlarr.NewHealthProbe(), jellyfin.NewHealthProbe(),
			opensubtitles.NewHealthProbe(),
		}
	},
}}}
