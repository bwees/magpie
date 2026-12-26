package dtos

import (
	"magpie/internal/domain"
)

type ListCutoffRequest struct {
	Title domain.TitleID `query:"title" required:"true" minLength:"1" doc:"Title ID"`
	User  domain.Principal
}

// CutoffStatusResponse says whether a library file is good enough yet.
type CutoffStatusResponse struct {
	File    domain.MediaFileID `json:"file"`
	Quality domain.Quality     `json:"quality"`
	CFScore int                `json:"cfScore"`
	// CutoffMet is quality at or above the profile's cutoff and CF score at or above its upgrade-until.
	CutoffMet bool `json:"cutoffMet"`
	// UpgradesAllowed is false once the file is transcoded or when its profile doesn't upgrade.
	UpgradesAllowed bool `json:"upgradesAllowed"`
}
