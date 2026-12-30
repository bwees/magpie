# Identity

Who the user is and what they may do. Sign-in goes through Jellyfin, with one local admin account as a fallback.

- **Reads:** no other area.
- **Publishes:** `identity.UserCreated`, `identity.AccessChanged`.
- **Consumes:** nothing.
- **Read by:** Requests, Activity, and the sign-in of each request.
- **Decided in:** [ticket 15](../../../.scratch/v1-spec/issues/15-users-and-auth.md).

## Owns / Must not

| Owns | Must not |
|---|---|
| Users, roles, per-user permission toggles, default permissions for new users | Know about titles, requests or media |
| Sessions, the session cookie and API keys | Store Jellyfin access tokens beyond the login call |
| The single local admin account and its password | Grant admin from Jellyfin's `IsAdministrator` |
| Sign-in flows (Jellyfin password, Jellyfin Quick Connect, local admin) | Change the state of any other area |

## Data model

| Table | Key columns |
|---|---|
| `identity_users` | `id` (UserID), `username` (unique, case-insensitive), `display_name`, `role` (`ADMIN` \| `REQUESTER`), `jellyfin_user_id` (unique, nullable), `is_local_admin` (bool, at most one row true), `password_hash` (argon2id; local admin only), `auto_approve_movies`, `auto_approve_tv`, `view_others_requests`, `report_issues`, `manage_files`, `only_own_titles` (the user's own choice, default false), `disabled`, `created_at`, `last_login_at` |
| `identity_sessions` | `token_hash` (PK, SHA-256 of the cookie value), `user_id`, `started_at`, `used_at`, `user_agent` |
| `identity_api_keys` | `id`, `user_id` (the owner), `name`, `token_hash` (unique, SHA-256 of the key), `created_at` |
| `platform_settings` keys | `identity.defaults` → `Permissions` for new users; `identity.signIn` → `{AllowJellyfin}` (default true); `identity.setupProgress` → the steps of the first-run wizard |

## Events published

```go
// Published once when a user row is first created (setup, first Jellyfin sign-in).
type UserCreated struct {
    User   domain.UserID
    Role   Role
    Source string // "LOCAL" | "JELLYFIN"
}

// Not recorded. The role, the permissions or the disabled flag of the user changed, so their live
// connections close and start again with the new rights.
type AccessChanged struct {
    User domain.UserID
}
```

## Clients

```go
type JellyfinAuth interface {
    // AuthenticateByName calls POST /Users/AuthenticateByName.
    // ErrInvalidCredentials on 401, ErrIdentityJellyfinUnavailable on network/5xx.
    AuthenticateByName(ctx context.Context, username, password string) (JellyfinUser, error)
    // QuickConnectEnabled calls GET /QuickConnect/Enabled.
    QuickConnectEnabled(ctx context.Context) (bool, error)
    // QuickConnectInitiate calls POST /QuickConnect/Initiate. Code is 6 digits, valid 10 minutes.
    QuickConnectInitiate(ctx context.Context) (QuickConnect, error)
    // QuickConnectPoll calls GET /QuickConnect/Connect?secret=. ErrExpired once Jellyfin forgets the secret.
    QuickConnectPoll(ctx context.Context, secret string) (authenticated bool, err error)
    // AuthenticateWithQuickConnect calls POST /Users/AuthenticateWithQuickConnect.
    AuthenticateWithQuickConnect(ctx context.Context, secret string) (JellyfinUser, error)
}

type QuickConnect struct{ Code, Secret string; ExpiresAt time.Time }
type JellyfinUser struct{ ID, Name string; IsAdministrator, IsDisabled bool }

var ErrInvalidCredentials, ErrIdentityJellyfinUnavailable, ErrExpired error

// JellyfinFilter limits a Jellyfin user to the items tagged for their Magpie user (only my titles).
type JellyfinFilter interface {
    ShowOnlyOwnTitles(ctx context.Context, jellyfinUser string, user domain.UserID, on bool) error
}
```

- The client in `internal/clients/jellyfin` sends `Authorization: MediaBrowser Client="Magpie", Device=…, DeviceId=…, Version=…`. `DeviceId` is fixed, so Jellyfin keeps one device entry per user.
- Jellyfin answers `403` for a disabled account; the client returns that as `JellyfinUser{IsDisabled: true}`. A `404` on the Quick Connect poll or finish is `ErrExpired`. A missing Jellyfin URL is `ErrIdentityJellyfinUnavailable`.
- `QuickConnect.ExpiresAt` is timed from Magpie's clock (initiate time + 10 minutes), so clock skew can't expire a code early.
- The Jellyfin access token returned at login is discarded. Magpie talks to Jellyfin with the API key in the connection settings (`platform.connections.jellyfin`).

## HTTP surface

| Route | Who | Purpose |
|---|---|---|
| `POST /api/identity/setup/admin` | anyone, only while no admin exists | Create the local admin; returns a session |
| `POST /api/identity/login/local` | anyone | Local admin sign-in |
| `GET /api/identity/login/methods` | anyone | What the sign-in page offers: `{jellyfin, quickConnect, jellyfinReachable}` |
| `POST /api/identity/login/jellyfin` | anyone | Username/password via Jellyfin |
| `POST /api/identity/login/quick-connect` | anyone | Start Quick Connect; returns code + opaque handle |
| `GET /api/identity/login/quick-connect/{handle}` | anyone | Poll: `202 {status: PENDING}`; `200 {status: APPROVED, user}` plus the session cookie; `410` once expired |
| `POST /api/identity/logout` | signed in | Delete the session |
| `GET /api/identity/me` | signed in | Current user + permissions |
| `GET /api/identity/setup/progress` · `PUT …/steps/{step}` · `POST …/finish` | admin | The steps of the first-run wizard, each done or skipped; a connection step must pass a check of the saved values |
| `PUT /api/identity/me/preferences` | signed in | Save the user's own choices: `{onlyOwnTitles}`. Turning it on adds the user's owner tag to their Jellyfin account's `AllowedTags`; turning it off removes it. The Jellyfin call runs first, so a failure (`503 jellyfin_unavailable`) leaves the choice as it was. A user without a Jellyfin account (the local admin) changes only their notifications. |
| `GET /api/identity/users` | admin | List users |
| `PATCH /api/identity/users/{id}` | admin | Role, toggles, disabled |
| `GET/POST /api/identity/api-keys` · `DELETE …/{id}` | admin | List, create and delete API keys. Only the answer to `POST` has the text of the key. |
| `GET/PUT /api/identity/defaults` | admin | Default permissions for new users |
| `GET/PUT /api/identity/sign-in-settings` | admin | Allow Jellyfin sign-in (`{allowJellyfin}`) |
| `PUT /api/identity/local-admin/password` | local admin | Change password |
| `POST /api/identity/local-admin/merge` | local admin | Make the local admin and a Jellyfin user one user: `{jellyfinUser}` is the Magpie ID of that user |

## Behaviour

- **Setup:** while no admin exists, every `/api` route except `setup/admin`, the OpenAPI document and the agent routes returns `409 setup_required`. `/livez`, `/readyz` and static assets always answer. Setup creates the local admin (`is_local_admin`, `ADMIN`, password ≥ 12 characters, argon2id) and publishes `UserCreated{Source: LOCAL}`. A second setup returns `409 setup_complete`.
- **Access:** `middleware.SignIn` turns the API key or the session cookie into a `domain.Principal`. A route for signed-in users returns `401` without a valid session or for a disabled user. An admin route returns `403` to requesters.
- **Jellyfin sign-in:**
  1. Reject with `403 jellyfin_sign_in_off` when `identity.signIn.AllowJellyfin` is false.
  2. Authenticate with Jellyfin. A wrong password is `401 invalid_credentials` and counts towards the rate limit.
  3. Reject if `IsDisabled` (`403 jellyfin_user_disabled`).
  4. Look up the user by `jellyfin_user_id`. If there is none, create them as `REQUESTER` with `identity.defaults` permissions and publish `UserCreated{Source: JELLYFIN}`. The username is the Jellyfin name, or `<name>-<jellyfin id>` when a Magpie user already has that name. Users are never linked by name.
  5. If the Magpie user is `disabled`, reject with `403 user_disabled`.
  6. Update `display_name` and `last_login_at`, then issue a session.
- **Quick Connect:**
  - Start checks `QuickConnectEnabled` (`403 quick_connect_off` when Jellyfin has it off), then initiates.
  - The handle is a random token mapped in memory to Jellyfin's secret, which never reaches the browser. Pending handles are lost on restart, and at most 1000 are kept (`429` beyond that).
  - Polling an unknown or expired handle, or one Jellyfin forgot, returns `410 quick_connect_expired`. Once approved, the poll runs steps 3–6 above.
- **Account merge:**
  - The local admin selects an enabled Jellyfin user, and the two become one user. Both ways to sign in open it, and both keep their sessions. It is not possible to undo a merge.
  - The Jellyfin user's ID stays, because the tags and the policies in Jellyfin have it. This user gets the username, the password and the `ADMIN` role of the local admin, and also the local admin's titles, requests, issues, notices, notification URLs and API keys.
  - A different admin gets `403 not_local_admin`. A second merge returns `409 already_merged`.
- **Jellyfin `IsAdministrator` is ignored.** Only a Magpie admin can promote a user.
- **Jellyfin down:** Jellyfin sign-ins return `503 jellyfin_unavailable`. Local admin sign-in always works. Existing sessions keep working. `login/methods` reports `jellyfinReachable: false` so the page can point to the local admin.
- **Sessions:**
  - `gusset/session` has the rules: a random token in an HttpOnly, SameSite=Lax cookie; only its SHA-256 is stored.
  - A session ends after 90 days without use, and 400 days after its start. `MAGPIE_SESSION_IDLE` and `MAGPIE_SESSION_LONGEST` change this. `used_at` changes at most once an hour.
  - Logout deletes the row.
  - Disabling a user deletes all their sessions.
  - Changing the local admin password deletes the admin's other sessions.
  - The end of a session also closes its live connections.
  - Cookie `magpie_session`; `Secure` when the request is HTTPS, or when a proxy in `MAGPIE_TRUSTED_PROXIES` sends `X-Forwarded-Proto: https`.
- **API keys:**
  - The header `X-Api-Key` works on each route for signed-in users, and also on the live socket. With a key, the server ignores the session cookie.
  - A key acts as the admin who created it, with the rights that this user has now. The key of a disabled user returns `401`.
  - A key does not expire. When an admin deletes a key, it stops at once, and the live connections of its owner start again.
  - On the Seerr routes, the key of an admin can act for a different user: [Seerr API](../13-seerr-api.md#behaviour).
- **Roles:**
  - `ADMIN` can do everything; their toggles read as all true.
  - `REQUESTER` sees Discover/search, their own requests (or all requests when `ViewOthersRequests` is set), and issue reporting (when `ReportIssues` is set). With `ManageFiles` they also manage the media files of the titles whose requests they see: view and delete files, search and grab replacements (no override of rejected releases), remove those titles' downloads and fetch or remove subtitles. `providers.FileGate` enforces it.
  - Requesters have no access to settings, indexers, activity internals or other users' notification URLs.
- **Invariants** (checked in this order in the transaction of the change):
  - At least one enabled admin always exists. Demoting or disabling the last admin returns `409 last_admin`.
  - The local admin can't be demoted, disabled or deleted: any `PATCH` of it returns `409 local_admin_locked`.
  - Users can't change their own role or toggles: requesters get `403` from the admin check, admins `403 own_account`.
- **Defaults** (`identity.defaults`): `AutoApproveMovies=false`, `AutoApproveTV=false`, `ViewOthersRequests=false`, `ReportIssues=true`, `ManageFiles=false`.
- **No quotas in v1.**
- **Rate limit:** 10 failed sign-ins per IP per 10 minutes return `429 too_many_sign_ins`, even for correct credentials. Behind a reverse proxy, the server knows the IP of the client only if `MAGPIE_TRUSTED_PROXIES` has the proxy; else all clients share one. Failures are kept in memory.

## Test seeds

1. **Given** no admin exists, **when** `POST setup/admin`, **then** a local admin is created, a session cookie is set, `UserCreated{Source: LOCAL}` is published, and a second call returns `409`.
2. **Given** setup is incomplete, **when** any other `/api/*` route is called, **then** `409 setup_required`.
3. **Given** a new Jellyfin user with valid credentials, **when** they sign in, **then** a `REQUESTER` is created with `identity.defaults` permissions and exactly one `UserCreated{Source: JELLYFIN}` is published.
4. **Given** that user signs in again, **then** no new row or event is created and `last_login_at` updates.
5. **Given** a Jellyfin user with `IsAdministrator=true`, **when** they first sign in, **then** their role is `REQUESTER`.
6. **Given** Jellyfin does not answer, **when** a Jellyfin sign-in is attempted, **then** `503 jellyfin_unavailable`; local admin sign-in still succeeds.
7. **Given** Jellyfin reports `IsDisabled=true`, **then** sign-in returns `403` and no user is created.
8. **Given** a Quick Connect handle, **when** it's polled before approval, **then** `202 pending`; after approval, a session is issued; after expiry, `410`.
9. **Given** one admin, **when** they're demoted or disabled, **then** `409 last_admin` and nothing changes.
10. **Given** a requester, **when** they `PATCH` their own toggles, **then** `403`.
11. **Given** an admin user, **then** their permissions read as all true even if the stored toggles are false.
12. **Given** a query for known and unknown user IDs, **then** only known users return, in input order, with no error.
13. **Given** a user is disabled, **then** all their sessions are deleted and their next request returns `401`.
14. **Given** 10 failed sign-ins from one IP in 10 minutes, **then** the 11th returns `429`.
15. **Given** a session without use for 90 days, **then** it's rejected with `401`.
16. **Given** a disabled admin, **then** the list of the enabled admins, ordered by username, does not have them.
