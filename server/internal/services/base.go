// Package services has the rules of Magpie. Controllers call services, and services call repositories.
// A service never calls a different service: it publishes an event, or it reads the repository.
package services

import (
	"magpie/internal/database"
	"magpie/internal/repositories"
	"magpie/internal/settings"

	"github.com/bwees/gusset"
)

// Base has what every service can use. A service embeds it, and takes only what is not in it.
type Base struct {
	db       *database.DB
	events   *gusset.Events
	jobs     *gusset.Jobs
	clock    *gusset.Clock
	settings *settings.Store

	acquisition *repositories.AcquisitionRepository
	activity    *repositories.ActivityRepository
	agents      *repositories.AgentRepository
	catalog     *repositories.CatalogRepository
	devices     *repositories.SessionRepository
	images      *repositories.ImageCache
	library     *repositories.LibraryRepository
	quality     *repositories.QualityRepository
	requests    *repositories.RequestRepository
	subtitles   *repositories.SubtitleRepository
	transcodes  *repositories.TranscodeRepository
	users       *repositories.UserRepository
}

func NewBase(
	db *database.DB, events *gusset.Events, jobs *gusset.Jobs, clock *gusset.Clock, store *settings.Store,
	acquisition *repositories.AcquisitionRepository, activity *repositories.ActivityRepository, agents *repositories.AgentRepository,
	catalog *repositories.CatalogRepository, devices *repositories.SessionRepository, images *repositories.ImageCache,
	library *repositories.LibraryRepository, quality *repositories.QualityRepository, requests *repositories.RequestRepository,
	subtitles *repositories.SubtitleRepository, transcodes *repositories.TranscodeRepository, users *repositories.UserRepository,
) *Base {
	return &Base{
		db: db, events: events, jobs: jobs, clock: clock, settings: store,
		acquisition: acquisition, activity: activity, agents: agents, catalog: catalog, devices: devices, images: images,
		library: library, quality: quality, requests: requests, subtitles: subtitles, transcodes: transcodes, users: users,
	}
}
