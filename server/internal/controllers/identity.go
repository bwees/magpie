package controllers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/events"
	"magpie/internal/services"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/session"
	"github.com/bwees/gusset/web"
)

type IdentityController struct {
	service  *services.IdentityService
	setup    *services.SetupService
	sessions *session.Sessions[models.Session]
}

func NewIdentityController(s *services.IdentityService, setup *services.SetupService, sessions *session.Sessions[models.Session]) *IdentityController {
	return &IdentityController{service: s, setup: setup, sessions: sessions}
}

func (c *IdentityController) RegisterRoutes(r *web.Router) {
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
	r.Post("/identity/local-admin/merge", c.mergeLocalAdmin, web.Route{Access: signedIn, Status: http.StatusOK, ID: "mergeLocalAdmin", Summary: "Make the local admin and a Jellyfin user one user, with everything of both (local admin)"})

	r.Get("/identity/users", c.listUsers, web.Route{Access: admin, ID: "listUsers", Summary: "Every user ordered by username (admin)"})
	r.Patch("/identity/users/{id}", c.updateUser, web.Route{Access: admin, ID: "updateUser", Summary: "Change a user's role, permissions or disabled flag (admin)"})
	r.Get("/identity/api-keys", c.listAPIKeys, web.Route{Access: admin, ID: "listApiKeys", Summary: "Every API key ordered by name, without its text (admin)"})
	r.Post("/identity/api-keys", c.createAPIKey, web.Route{Access: admin, ID: "createApiKey", Summary: "Create an API key that acts as the signed-in admin; only this answer has its text (admin)"})
	r.Delete("/identity/api-keys/{id}", c.deleteAPIKey, web.Route{Access: admin, ID: "deleteApiKey", Summary: "Delete an API key, which stops working at once (admin)"})
	r.Get("/identity/defaults", c.defaults, web.Route{Access: admin, ID: "getUserDefaults", Summary: "Permissions new Jellyfin users start with (admin)"})
	r.Put("/identity/defaults", c.setDefaults, web.Route{Access: admin, ID: "setUserDefaults", Summary: "Set the permissions new Jellyfin users start with (admin)"})
	r.Get("/identity/sign-in-settings", c.signInSettings, web.Route{Access: admin, ID: "getSignInSettings", Summary: "Whether Jellyfin users may sign in (admin)"})
	r.Put("/identity/sign-in-settings", c.setSignInSettings, web.Route{Access: admin, ID: "setSignInSettings", Summary: "Allow or stop Jellyfin sign-in; the local admin always stays available (admin)"})
}

func (c *IdentityController) setupAdmin(ctx context.Context, in dtos.CredentialsRequest) (web.Response[dtos.MeResponse], error) {
	user, token, err := c.service.SetupAdmin(ctx, in.Username, in.Password, in.Client.UserAgent)
	return c.signedIn(ctx, user, token, err)
}

func (c *IdentityController) signInLocal(ctx context.Context, in dtos.CredentialsRequest) (web.Response[dtos.MeResponse], error) {
	user, token, err := c.service.SignInLocal(ctx, in.Client.Address, in.Username, in.Password, in.Client.UserAgent)
	return c.signedIn(ctx, user, token, err)
}

func (c *IdentityController) signInJellyfin(ctx context.Context, in dtos.CredentialsRequest) (web.Response[dtos.MeResponse], error) {
	user, token, err := c.service.SignInJellyfin(ctx, in.Client.Address, in.Username, in.Password, in.Client.UserAgent)
	return c.signedIn(ctx, user, token, err)
}

// signedIn answers a sign-in with the user and the cookie of the new session.
func (c *IdentityController) signedIn(ctx context.Context, user domain.User, token gusset.Secret, err error) (web.Response[dtos.MeResponse], error) {
	if err != nil {
		return web.Response[dtos.MeResponse]{}, err
	}
	me, err := c.meWithSetup(ctx, user)
	cookie := web.NewCookie(domain.SessionCookie, token.Reveal(), c.sessions.Longest())
	return web.Response[dtos.MeResponse]{Body: me, Cookies: []*http.Cookie{cookie}}, err
}

func (c *IdentityController) signInMethods(ctx context.Context, _ gusset.None) (dtos.SignInMethodsResponse, error) {
	methods, err := c.service.SignInMethods(ctx)
	return dtos.SignInMethodsResponse(methods), err
}

func (c *IdentityController) startQuickConnect(ctx context.Context, _ gusset.None) (dtos.QuickConnectStartResponse, error) {
	start, err := c.service.StartQuickConnect(ctx)
	return dtos.QuickConnectStartResponse(start), err
}

func (c *IdentityController) pollQuickConnect(ctx context.Context, in dtos.QuickConnectPollRequest) (web.Response[dtos.QuickConnectPollResponse], error) {
	user, token, err := c.service.PollQuickConnect(ctx, in.Handle, in.Client.UserAgent)
	if errors.Is(err, services.ErrQuickConnectPending) {
		return web.Response[dtos.QuickConnectPollResponse]{Status: http.StatusAccepted, Body: dtos.QuickConnectPollResponse{Status: domain.QuickConnectPending}}, nil
	}
	me, err := c.signedIn(ctx, user, token, err)
	return web.Response[dtos.QuickConnectPollResponse]{
		Body:    dtos.QuickConnectPollResponse{Status: domain.QuickConnectApproved, User: &me.Body},
		Cookies: me.Cookies,
	}, err
}

func (c *IdentityController) signOut(ctx context.Context, in dtos.SignOutRequest) (web.Response[dtos.SignedOutResponse], error) {
	return web.Response[dtos.SignedOutResponse]{
		Body:    dtos.SignedOutResponse{SignedOut: true},
		Cookies: []*http.Cookie{web.NewCookie(domain.SessionCookie, "", -time.Second)},
	}, c.service.SignOut(ctx, in.Token)
}

func (c *IdentityController) me(ctx context.Context, in dtos.MeRequest) (dtos.MeResponse, error) {
	user, err := c.service.Me(ctx, in.User)
	if err != nil {
		return dtos.MeResponse{}, err
	}
	return c.meWithSetup(ctx, user)
}

func (c *IdentityController) setPreferences(ctx context.Context, in dtos.PreferencesRequest) (dtos.MeResponse, error) {
	user, err := c.service.SetOnlyOwnTitles(ctx, in.User, in.OnlyOwnTitles)
	if err != nil {
		return dtos.MeResponse{}, err
	}
	return c.meWithSetup(ctx, user)
}

// meWithSetup adds whether an admin must still finish the first-run wizard.
func (c *IdentityController) meWithSetup(ctx context.Context, user domain.User) (dtos.MeResponse, error) {
	me := meResponse(user)
	if user.Role != domain.RoleAdmin {
		return me, nil
	}
	progress, err := c.setup.Progress(ctx)
	me.SetupInProgress = progress.Active
	return me, err
}

func (c *IdentityController) setupProgress(ctx context.Context, _ gusset.None) (dtos.SetupProgressResponse, error) {
	progress, err := c.setup.Progress(ctx)
	return setupProgressResponse(progress), err
}

func (c *IdentityController) setSetupStep(ctx context.Context, in dtos.SetupStepRequest) (dtos.SetupProgressResponse, error) {
	progress, err := c.setup.SetStep(ctx, in.Step, in.Outcome)
	return setupProgressResponse(progress), err
}

func (c *IdentityController) finishSetup(ctx context.Context, _ gusset.None) (dtos.SetupProgressResponse, error) {
	progress, err := c.setup.Finish(ctx)
	return setupProgressResponse(progress), err
}

func setupProgressResponse(progress services.SetupProgress) dtos.SetupProgressResponse {
	steps := make([]dtos.SetupStepResponse, 0, len(domain.SetupSteps))
	for _, spec := range domain.SetupSteps {
		steps = append(steps, dtos.SetupStepResponse{Step: spec.Step, Required: spec.Required, Outcome: progress.Outcome(spec.Step)})
	}
	return dtos.SetupProgressResponse{Active: progress.Active, Steps: steps}
}

func (c *IdentityController) changeLocalPassword(ctx context.Context, in dtos.ChangePasswordRequest) (dtos.PasswordChangedResponse, error) {
	err := c.service.ChangeLocalAdminPassword(ctx, in.User, in.Token, in.CurrentPassword, in.NewPassword)
	return dtos.PasswordChangedResponse{Changed: true}, err
}

func (c *IdentityController) mergeLocalAdmin(ctx context.Context, in dtos.MergeLocalAdminRequest) (dtos.MeResponse, error) {
	user, err := c.service.MergeLocalAdmin(ctx, in.User, in.JellyfinUser)
	if err != nil {
		return dtos.MeResponse{}, err
	}
	return c.meWithSetup(ctx, user)
}

func (c *IdentityController) listUsers(ctx context.Context, _ gusset.None) ([]dtos.UserResponse, error) {
	users, err := c.service.Users(ctx)
	responses := make([]dtos.UserResponse, 0, len(users))
	for _, u := range users {
		responses = append(responses, userResponse(u))
	}
	return responses, err
}

func (c *IdentityController) updateUser(ctx context.Context, in dtos.UpdateUserRequest) (dtos.UserResponse, error) {
	updated, err := c.service.UpdateUser(ctx, in.User, in.ID, in.UserChange)
	return userResponse(updated), err
}

func (c *IdentityController) listAPIKeys(ctx context.Context, _ gusset.None) ([]dtos.APIKeyResponse, error) {
	keys, err := c.service.APIKeys(ctx)
	responses := make([]dtos.APIKeyResponse, 0, len(keys))
	for _, key := range keys {
		responses = append(responses, dtos.APIKeyResponse(key))
	}
	return responses, err
}

func (c *IdentityController) createAPIKey(ctx context.Context, in dtos.CreateAPIKeyRequest) (dtos.CreatedAPIKeyResponse, error) {
	key, token, err := c.service.CreateAPIKey(ctx, in.User, in.Name)
	return dtos.CreatedAPIKeyResponse{APIKeyResponse: dtos.APIKeyResponse(key), Key: token.Reveal()}, err
}

func (c *IdentityController) deleteAPIKey(ctx context.Context, in dtos.APIKeyByID) (gusset.None, error) {
	return gusset.None{}, c.service.DeleteAPIKey(ctx, in.ID)
}

func (c *IdentityController) defaults(ctx context.Context, _ gusset.None) (domain.Permissions, error) {
	return c.service.Defaults(ctx)
}

func (c *IdentityController) setDefaults(ctx context.Context, in dtos.UserDefaultsRequest) (domain.Permissions, error) {
	return in.Permissions, c.service.SetDefaults(ctx, in.Permissions)
}

func (c *IdentityController) signInSettings(ctx context.Context, _ gusset.None) (services.SignInSettings, error) {
	return c.service.SignInSettings(ctx)
}

func (c *IdentityController) setSignInSettings(ctx context.Context, in services.SignInSettings) (services.SignInSettings, error) {
	return in, c.service.SetSignInSettings(ctx, in)
}

func userResponse(u domain.UserDetails) dtos.UserResponse {
	source := events.UserSourceJellyfin
	if u.LocalAdmin {
		source = events.UserSourceLocal
	}
	return dtos.UserResponse{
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

func meResponse(u domain.User) dtos.MeResponse {
	return dtos.MeResponse{
		ID:            u.ID,
		Username:      u.Username,
		DisplayName:   u.DisplayName,
		Role:          u.Role,
		Permissions:   u.Permissions,
		LocalAdmin:    u.LocalAdmin,
		Jellyfin:      u.JellyfinUserID != nil,
		OnlyOwnTitles: u.OnlyOwnTitles,
	}
}
