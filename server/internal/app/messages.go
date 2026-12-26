package app

import (
	"slices"

	"magpie/internal/domain"
	"magpie/internal/events"
)

// Messages lists every event that the platform and the contexts publish: the event catalog in code.
func Messages() []domain.Message {
	return slices.Concat(
		events.Messages(),
		events.IdentityMessages(),
		events.CatalogMessages(),
		events.RequestMessages(),
		events.LibraryMessages(),
		events.AcquisitionMessages(),
		events.SubtitleMessages(),
		events.TranscodeMessages(),
		events.ActivityMessages(),
	)
}
