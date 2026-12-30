package dtos

import (
	"time"

	"magpie/internal/domain"

	"github.com/bwees/gusset/web"
)

type CredentialsRequest struct {
	Username string `json:"username" minLength:"1"`
	Password string `json:"password" minLength:"1"`
	Client   web.Client
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"currentPassword" minLength:"1"`
	NewPassword     string `json:"newPassword" minLength:"1"`
	Token           string `cookie:"magpie_session"`
	User            domain.Principal
}

type MergeLocalAdminRequest struct {
	JellyfinUser domain.UserID `json:"jellyfinUser" doc:"Magpie ID of the Jellyfin user"`
	User         domain.Principal
}

type SignOutRequest struct {
	Token string `cookie:"magpie_session"`
}

type MeRequest struct{ User domain.Principal }

type MeResponse struct {
	ID          domain.UserID      `json:"id"`
	Username    string             `json:"username"`
	DisplayName string             `json:"displayName"`
	Role        domain.Role        `json:"role"`
	Permissions domain.Permissions `json:"permissions"`
	LocalAdmin  bool               `json:"localAdmin"`
	// Jellyfin is true when the user has a Jellyfin account.
	Jellyfin bool `json:"jellyfin"`
	// OnlyOwnTitles is true when the user sees only the titles in their library, in Jellyfin and in their
	// notifications.
	OnlyOwnTitles bool `json:"onlyOwnTitles"`
	// SetupInProgress is true for an admin while the first-run wizard is not finished.
	SetupInProgress bool `json:"setupInProgress"`
}

type PreferencesRequest struct {
	OnlyOwnTitles bool `json:"onlyOwnTitles"`
	User          domain.Principal
}

type SignedOutResponse struct {
	SignedOut bool `json:"signedOut"`
}

type PasswordChangedResponse struct {
	Changed bool `json:"changed"`
}

type SignInMethodsResponse struct {
	Jellyfin          bool `json:"jellyfin"`
	QuickConnect      bool `json:"quickConnect"`
	JellyfinReachable bool `json:"jellyfinReachable"`
}

type QuickConnectStartResponse struct {
	Code      string    `json:"code"`
	Handle    string    `json:"handle"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type QuickConnectPollRequest struct {
	Handle string `path:"handle" doc:"Handle from startQuickConnect"`
	Client web.Client
}

// QuickConnectPollResponse carries the user once Status is APPROVED.
type QuickConnectPollResponse struct {
	Status domain.QuickConnectStatus `json:"status"`
	User   *MeResponse               `json:"user,omitzero"`
}

type UserResponse struct {
	ID          domain.UserID      `json:"id"`
	Username    string             `json:"username"`
	DisplayName string             `json:"displayName"`
	Role        domain.Role        `json:"role"`
	Permissions domain.Permissions `json:"permissions"`
	Source      string             `json:"source"`
	LocalAdmin  bool               `json:"localAdmin"`
	Disabled    bool               `json:"disabled"`
	CreatedAt   time.Time          `json:"createdAt"`
	LastLoginAt *time.Time         `json:"lastLoginAt,omitzero"`
}

type APIKeyResponse struct {
	ID        domain.APIKeyID `json:"id"`
	Name      string          `json:"name"`
	Owner     string          `json:"owner"`
	CreatedAt time.Time       `json:"createdAt"`
}

type CreateAPIKeyRequest struct {
	Name string `json:"name" minLength:"1" maxLength:"100"`
	User domain.Principal
}

// CreatedAPIKeyResponse is the only answer that has the text of the key.
type CreatedAPIKeyResponse struct {
	APIKeyResponse
	Key string `json:"key"`
}

type APIKeyByID struct {
	ID domain.APIKeyID `path:"id"`
}

// UpdateUserRequest changes only the fields that are set.
type UpdateUserRequest struct {
	ID domain.UserID `path:"id" doc:"User ID"`
	domain.UserChange
	User domain.Principal
}

type UserDefaultsRequest struct{ domain.Permissions }

// SetupStepResponse is one wizard step with its outcome.
type SetupStepResponse struct {
	Step     domain.SetupStep   `json:"step"`
	Required bool               `json:"required"`
	Outcome  domain.StepOutcome `json:"outcome"`
}

// SetupProgressResponse is the wizard state. Active is true until the admin finishes the wizard.
type SetupProgressResponse struct {
	Active bool                `json:"active"`
	Steps  []SetupStepResponse `json:"steps"`
}

type SetupStepRequest struct {
	Step domain.SetupStep `path:"step" doc:"Wizard step, for example TMDB"`
	// Outcome is DONE or SKIPPED.
	Outcome domain.StepOutcome `json:"outcome"`
}
