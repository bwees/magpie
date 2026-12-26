package domain

// Message is an event that a context publishes.
type Message interface {
	// Type is "<context>.<Name>", e.g. "catalog.TitleAdded". The history and the live events use this name.
	Type() string
	// Recorded messages go to the history. The others only say that something moves, such as a progress.
	Recorded() bool
}

// Personal messages reach only their recipient on the live endpoint, whatever the viewer's role.
type Personal interface {
	Recipient() UserID
}

// SourceKey identifies a record in the app a migration reads from, e.g. "sonarr:12" or "radarr:40".
// Importers are idempotent on it.
type SourceKey string
