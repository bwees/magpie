package dtos

import (
	"magpie/internal/domain"
)

// WatchedSearch is an interactive search that the page shows.
type WatchedSearch struct {
	Search domain.SearchID `json:"search"`
	Title  domain.TitleID  `json:"title"`
}

type Watch struct {
	Searches []WatchedSearch `json:"searches,omitzero" maxItems:"10"`
	User     domain.Principal
}
