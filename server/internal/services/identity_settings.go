package services

import (
	"magpie/internal/domain"
	"magpie/internal/owner"
	"magpie/internal/settings"
)

// SignInSettings controls who may sign in. The local admin can always sign in.
type SignInSettings struct {
	AllowJellyfin bool `json:"allowJellyfin"`
}

var (
	defaultsKey       = settings.NewKey(owner.Identity, "defaults", domain.Permissions{ReportIssues: true})
	signInSettingsKey = settings.NewKey(owner.Identity, "signIn", SignInSettings{AllowJellyfin: true})
)
