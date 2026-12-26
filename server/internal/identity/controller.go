package identity

import (
	"context"
	"errors"
	"net/http"
	"time"

	"magpie/internal/domain"
	"magpie/internal/identity/api"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/session"
	"github.com/bwees/gusset/web"
)

// QuickConnectStatus is the state of a Quick Connect sign-in as the browser polls it.
type QuickConnectStatus string

const (
	QuickConnectPending  QuickConnectStatus = "PENDING"
	QuickConnectApproved QuickConnectStatus = "APPROVED"
)

func (QuickConnectStatus) Values() []QuickConnectStatus {
	return []QuickConnectStatus{QuickConnectPending, QuickConnectApproved}
}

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

type SignOutRequest struct {
	Token string `cookie:"magpie_session"`
}

type MeRequest struct{ User domain.Principal }

type MeResponse struct {
	ID          domain.UserID      `json:"id"`
	Username    string             `json:"username"`
	DisplayName string             `json:"displayName"`
	Role        api.Role           `json:"role"`
	Permissions domain.Permissions `json:"permissions"`
	LocalAdmin  bool               `json:"localAdmin"`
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
	Status QuickConnectStatus `json:"status"`
	User   *MeResponse        `json:"user,omitzero"`
}

type UserResponse struct {
	ID          domain.UserID      `json:"id"`
	Username    string             `json:"username"`
	DisplayName string             `json:"displayName"`
	Role        api.Role           `json:"role"`
	Permissions domain.Permissions `json:"permissions"`
	Source      string             `json:"source"`
	LocalAdmin  bool               `json:"localAdmin"`
	Disabled    bool               `json:"disabled"`
	CreatedAt   time.Time          `json:"createdAt"`
	LastLoginAt *time.Time         `json:"lastLoginAt,omitzero"`
}

// UpdateUserRequest changes only the fields that are set.
type UpdateUserRequest struct {
	ID domain.UserID `path:"id" doc:"User ID"`
	UserChange
	User domain.Principal
}

type UserDefaultsRequest struct{ api.Permissions }

// SetupStepResponse is one wizard step with its outcome.
type SetupStepResponse struct {
	Step     SetupStep   `json:"step"`
	Required bool        `json:"required"`
	Outcome  StepOutcome `json:"outcome"`
}

// SetupProgressResponse is the wizard state. Active is true until the admin finishes the wizard.
type SetupProgressResponse struct {
	Active bool                `json:"active"`
	Steps  []SetupStepResponse `json:"steps"`
}

type SetupStepRequest struct {
	Step SetupStep `path:"step" doc:"Wizard step, for example TMDB"`
	// Outcome is DONE or SKIPPED.
	Outcome StepOutcome `json:"outcome"`
}

type Controller struct {
	service  *Service
	setup    *SetupService
	sessions *session.Sessions[Session]
}

func NewController(s *Service, setup *SetupService, sessions *session.Sessions[Session]) *Controller {
	return &Controller{service: s, setup: setup, sessions: sessions}
}

func (c *Controller) RegisterRoutes(r *web.Router) {
	public, signedIn, admin := web.Public(), web.SignedIn(), web.Needs(domain.PermissionAdmin)
	r.Post("/identity/setup/admin", c.setupAdmin, web.Route{Access: public, Status: http.StatusOK, ID: "setupAdmin", Summary: "Create the local admin while no admin exists, and sign them in"})
	r.Get("/identity/setup/progress", c.setupProgress, web.Route{Access: admin, ID: "getSetupProgress", Summary: "The first-run wizard steps and what the admin did with each (admin)"})
	r.Put("/identity/setup/progress/steps/{step}", c.setSetupStep, web.Route{Access: admin, ID: "setSetupStep", Summary: "Mark a wizard step done or skipped; a connection step must pass a check of the saved values (admin)"})
	r.Post("/identity/setup/progress/finish", c.finishSetup, web.Route{Access: admin, Status: http.StatusOK, ID: "finishSetup", Summary: "End the first-run wizard once every required step is done (admin)"})

	r.Post("/identity/login/local", c.signInLocal, web.Route{Access: public, Status: http.StatusOK, ID: "signInLocal", Summary: "Sign in as the local admin"})
	r.Get("/identity/login/methods", c.signInMethods, web.Route{Access: public, ID: "getSignInMethods", Summary: "What the sign-in page offers besides the local admin"})
	r.Post("/identity/login/jellyfin", c.signInJellyfin, web.Route{Access: public, Status: http.StatusOK, ID: "signInJellyfin", Summary: "Sign in with a Jellyfin username and password"})
	r.Post("/identity/login/quick-connect", c.startQuickConnect, web.Route{Access: public, Status: http.StatusOK, ID: "startQuickConnect", Summary: "Start a Jellyfin Quick Connect sign-in; returns the code to approve and a handle to poll"})
	r.Get("/identity/login/quick-connect/{handle}", c.pollQuickConnect, web.Route{Access: public, Also: []int{http.StatusAccepted}, ID: "pollQuickConnect", Summary: "Poll a Quick Connect sign-in: 202 while pending, a session once approved, 410 once expired"})
	r.Post("/identity/logout", c.signOut, web.Route{Access: signedIn, Status: http.StatusOK, ID: "signOut", Summary: "Delete the current session"})

	r.Get("/identity/me", c.me, web.Route{Access: signedIn, ID: "getMe", Summary: "The signed-in user and their permissions"})
	r.Put("/identity/me/preferences", c.setPreferences, web.Route{Access: signedIn, ID: "setMyPreferences", Summary: "Save the signed-in user's choices; onlyOwnTitles also changes their Jellyfin account"})
	r.Put("/identity/local-admin/password", c.changeLocalPassword, web.Route{Access: signedIn, ID: "changeLocalAdminPassword", Summary: "Change the local admin's password (local admin)"})

	r.Get("/identity/users", c.listUsers, web.Route{Access: admin, ID: "listUsers", Summary: "Every user ordered by username (admin)"})
	r.Patch("/identity/users/{id}", c.updateUser, web.Route{Access: admin, ID: "updateUser", Summary: "Change a user's role, permissions or disabled flag (admin)"})
	r.Get("/identity/defaults", c.defaults, web.Route{Access: admin, ID: "getUserDefaults", Summary: "Permissions new Jellyfin users start with (admin)"})
	r.Put("/identity/defaults", c.setDefaults, web.Route{Access: admin, ID: "setUserDefaults", Summary: "Set the permissions new Jellyfin users start with (admin)"})
	r.Get("/identity/sign-in-settings", c.signInSettings, web.Route{Access: admin, ID: "getSignInSettings", Summary: "Whether Jellyfin users may sign in (admin)"})
	r.Put("/identity/sign-in-settings", c.setSignInSettings, web.Route{Access: admin, ID: "setSignInSettings", Summary: "Allow or stop Jellyfin sign-in; the local admin always stays available (admin)"})
}

func (c *Controller) setupAdmin(ctx context.Context, in CredentialsRequest) (web.Response[MeResponse], error) {
	user, token, err := c.service.SetupAdmin(ctx, in.Username, in.Password, in.Client.UserAgent)
	return c.signedIn(ctx, user, token, err)
}

func (c *Controller) signInLocal(ctx context.Context, in CredentialsRequest) (web.Response[MeResponse], error) {
	user, token, err := c.service.SignInLocal(ctx, in.Client.Address, in.Username, in.Password, in.Client.UserAgent)
	return c.signedIn(ctx, user, token, err)
}

func (c *Controller) signInJellyfin(ctx context.Context, in CredentialsRequest) (web.Response[MeResponse], error) {
	user, token, err := c.service.SignInJellyfin(ctx, in.Client.Address, in.Username, in.Password, in.Client.UserAgent)
	return c.signedIn(ctx, user, token, err)
}

// signedIn answers a sign-in with the user and the cookie of the new session.
func (c *Controller) signedIn(ctx context.Context, user api.User, token gusset.Secret, err error) (web.Response[MeResponse], error) {
	if err != nil {
		return web.Response[MeResponse]{}, err
	}
	me, err := c.meWithSetup(ctx, user)
	cookie := web.NewCookie(SessionCookie, token.Reveal(), c.sessions.Longest())
	return web.Response[MeResponse]{Body: me, Cookies: []*http.Cookie{cookie}}, err
}

func (c *Controller) signInMethods(ctx context.Context, _ gusset.None) (SignInMethodsResponse, error) {
	methods, err := c.service.SignInMethods(ctx)
	return SignInMethodsResponse(methods), err
}

func (c *Controller) startQuickConnect(ctx context.Context, _ gusset.None) (QuickConnectStartResponse, error) {
	start, err := c.service.StartQuickConnect(ctx)
	return QuickConnectStartResponse(start), err
}

func (c *Controller) pollQuickConnect(ctx context.Context, in QuickConnectPollRequest) (web.Response[QuickConnectPollResponse], error) {
	user, token, err := c.service.PollQuickConnect(ctx, in.Handle, in.Client.UserAgent)
	if errors.Is(err, ErrQuickConnectPending) {
		return web.Response[QuickConnectPollResponse]{Status: http.StatusAccepted, Body: QuickConnectPollResponse{Status: QuickConnectPending}}, nil
	}
	me, err := c.signedIn(ctx, user, token, err)
	return web.Response[QuickConnectPollResponse]{
		Body:    QuickConnectPollResponse{Status: QuickConnectApproved, User: &me.Body},
		Cookies: me.Cookies,
	}, err
}

func (c *Controller) signOut(ctx context.Context, in SignOutRequest) (web.Response[SignedOutResponse], error) {
	return web.Response[SignedOutResponse]{
		Body:    SignedOutResponse{SignedOut: true},
		Cookies: []*http.Cookie{web.NewCookie(SessionCookie, "", -time.Second)},
	}, c.service.SignOut(ctx, in.Token)
}

func (c *Controller) me(ctx context.Context, in MeRequest) (MeResponse, error) {
	user, err := c.service.Me(ctx, in.User)
	if err != nil {
		return MeResponse{}, err
	}
	return c.meWithSetup(ctx, user)
}

func (c *Controller) setPreferences(ctx context.Context, in PreferencesRequest) (MeResponse, error) {
	user, err := c.service.SetOnlyOwnTitles(ctx, in.User, in.OnlyOwnTitles)
	if err != nil {
		return MeResponse{}, err
	}
	return c.meWithSetup(ctx, user)
}

// meWithSetup adds whether an admin must still finish the first-run wizard.
func (c *Controller) meWithSetup(ctx context.Context, user api.User) (MeResponse, error) {
	me := meResponse(user)
	if user.Role != api.RoleAdmin {
		return me, nil
	}
	progress, err := c.setup.Progress(ctx)
	me.SetupInProgress = progress.Active
	return me, err
}

func (c *Controller) setupProgress(ctx context.Context, _ gusset.None) (SetupProgressResponse, error) {
	progress, err := c.setup.Progress(ctx)
	return setupProgressResponse(progress), err
}

func (c *Controller) setSetupStep(ctx context.Context, in SetupStepRequest) (SetupProgressResponse, error) {
	progress, err := c.setup.SetStep(ctx, in.Step, in.Outcome)
	return setupProgressResponse(progress), err
}

func (c *Controller) finishSetup(ctx context.Context, _ gusset.None) (SetupProgressResponse, error) {
	progress, err := c.setup.Finish(ctx)
	return setupProgressResponse(progress), err
}

func setupProgressResponse(progress SetupProgress) SetupProgressResponse {
	steps := make([]SetupStepResponse, 0, len(SetupSteps))
	for _, spec := range SetupSteps {
		steps = append(steps, SetupStepResponse{Step: spec.Step, Required: spec.Required, Outcome: progress.Outcome(spec.Step)})
	}
	return SetupProgressResponse{Active: progress.Active, Steps: steps}
}

func (c *Controller) changeLocalPassword(ctx context.Context, in ChangePasswordRequest) (PasswordChangedResponse, error) {
	err := c.service.ChangeLocalAdminPassword(ctx, in.User, in.Token, in.CurrentPassword, in.NewPassword)
	return PasswordChangedResponse{Changed: true}, err
}

func (c *Controller) listUsers(ctx context.Context, _ gusset.None) ([]UserResponse, error) {
	users, err := c.service.Users(ctx)
	responses := make([]UserResponse, 0, len(users))
	for _, u := range users {
		responses = append(responses, userResponse(u))
	}
	return responses, err
}

func (c *Controller) updateUser(ctx context.Context, in UpdateUserRequest) (UserResponse, error) {
	updated, err := c.service.UpdateUser(ctx, in.User, in.ID, in.UserChange)
	return userResponse(updated), err
}

func (c *Controller) defaults(ctx context.Context, _ gusset.None) (domain.Permissions, error) {
	return c.service.Defaults(ctx)
}

func (c *Controller) setDefaults(ctx context.Context, in UserDefaultsRequest) (domain.Permissions, error) {
	return in.Permissions, c.service.SetDefaults(ctx, in.Permissions)
}

func (c *Controller) signInSettings(ctx context.Context, _ gusset.None) (SignInSettings, error) {
	return c.service.SignInSettings(ctx)
}

func (c *Controller) setSignInSettings(ctx context.Context, in SignInSettings) (SignInSettings, error) {
	return in, c.service.SetSignInSettings(ctx, in)
}

func userResponse(u UserDetails) UserResponse {
	source := api.UserSourceJellyfin
	if u.LocalAdmin {
		source = api.UserSourceLocal
	}
	return UserResponse{
		ID:          u.ID,
		Username:    u.Username,
		DisplayName: u.DisplayName,
		Role:        u.Role,
		Permissions: u.Permissions,
		Source:      source,
		LocalAdmin:  u.LocalAdmin,
		Disabled:    u.Disabled,
		CreatedAt:   u.CreatedAt,
		LastLoginAt: u.LastLoginAt,
	}
}

func meResponse(u api.User) MeResponse {
	return MeResponse{
		ID:            u.ID,
		Username:      u.Username,
		DisplayName:   u.DisplayName,
		Role:          u.Role,
		Permissions:   u.Permissions,
		LocalAdmin:    u.LocalAdmin,
		OnlyOwnTitles: u.OnlyOwnTitles,
	}
}
