package domain

import (
	"time"
)

// UserChange holds the fields an admin changes; nil fields stay as they are.
type UserChange struct {
	Role               *Role `json:"role,omitzero"`
	AutoApproveMovies  *bool `json:"autoApproveMovies,omitzero"`
	AutoApproveTV      *bool `json:"autoApproveTv,omitzero"`
	ViewOthersRequests *bool `json:"viewOthersRequests,omitzero"`
	ReportIssues       *bool `json:"reportIssues,omitzero"`
	ManageFiles        *bool `json:"manageFiles,omitzero"`
	Disabled           *bool `json:"disabled,omitzero"`
}

// UserDetails is a user as the admin Users screen shows them.
type UserDetails struct {
	User
	CreatedAt   time.Time
	LastLoginAt *time.Time
}
