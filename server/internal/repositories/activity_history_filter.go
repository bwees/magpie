package repositories

import (
	"magpie/internal/events"
)

// hiddenHistoryTypes never show in the history: they repeat what another row already says.
var hiddenHistoryTypes = []string{events.TypeDownloadRemoved}
