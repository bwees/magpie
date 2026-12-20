# Requests

Handles users asking for Titles, admin approval, tracking each request until Jellyfin has it, and user-reported Issues.

- **Depends on (Readers):** `catalog.Reader`, `identity.Reader`, `acquisition.Reader` (`DefaultProfile` for new requests; `DownloadsForTitle` to find a download waiting for mapping before a REGRAB), `library.Reader` (`FilesForTitle` and `AvailableEpisodes`: the items already in the library when a user joins a Title, and the file paths for Jellyfin tags).
- **Publishes:** `RequestCreated`, `RequestApproved`, `RequestDeclined`, `RequestCancelled`, `RequestAvailable`, `IssueReported`, `IssueCommented`, `IssueActionRequested`, `IssueResolved`, `LastOwnerRemoved`.
- **Consumes:** `catalog.TitleAdded`, `catalog.MonitoringChanged`, `catalog.TitleAddFailed`, `catalog.WantedReleased`, `catalog.EpisodesAnnounced`, `catalog.TitleRemoved`, `library.ItemAvailable`, `library.FileImported`, `library.FileRenamed`, `library.FileTranscoded`, `subtitles.SubtitleAdded`.
- **Read by:** the platform live gateway (role filter) and Activity.

## Owns / Must not

| Owns | Must not |
|---|---|
| Requests, their scope, status and per-item availability | Add Titles or change monitoring itself (it publishes `RequestApproved`; Catalog acts) |
| Approval decisions and decline reasons | Choose releases, profiles' contents or files |
| Issues, Issue comments, Issue actions and resolution | Blocklist or re-run subtitles itself (it publishes `IssueActionRequested`) |
| Owners: the users who have each Title in their library, and the owner tags on the Title's Jellyfin items | Delete Titles or files itself (it publishes `LastOwnerRemoved`; Catalog acts) |
| | Store user permissions (it reads them from Identity) |

## Data model

| Table | Key columns |
|---|---|
| `requests_requests` | `id`, `userId`, `kind` (`MOVIE` \| `SERIES`), `tmdbId`, `titleId?`, `scope` (`MOVIE` \| `ALL_SEASONS` \| `SEASONS`), `seasons` (JSON int[]), `profileId`, `status`, `createdAt`, `decidedBy?`, `decidedAt?`, `declineReason?`, `failureReason?`, `availableAt?` |
| `requests_request_items` | `requestId`, `episodeId?` (null for a movie), `availableAt?` — one row per requested movie or released episode in scope, unique on `(requestId, episodeId)` |
| `issues` | `id`, `userId`, `titleId`, `episodeId?`, `kind` (`VIDEO` \| `AUDIO` \| `SUBTITLE` \| `OTHER`), `text`, `status` (`OPEN` \| `ACTION_PENDING` \| `RESOLVED`), `pendingAction?` (the action last asked for; kept after it resolves), `createdAt`, `resolvedAt?`, `resolvedBy?` (`ACTION` \| `TITLE_REMOVED` \| user ID) |
| `issue_comments` | `id`, `issueId`, `userId`, `body`, `createdAt` |
| `requests_owners` | `title_id`, `user_id` — primary key on both; one row per user who has the Title in their library |

## Query port

```go
package api // internal/requests/api

var ErrNotFound = errors.New("requests: not found")

type Status string // PENDING | APPROVED | PROCESSING | PARTIALLY_AVAILABLE | AVAILABLE | DECLINED | FAILED

type Request struct {
    ID       domain.RequestID
    User     domain.UserID
    Kind     domain.MediaKind
    Tmdb     domain.TmdbID
    Title    *domain.TitleID // set once Catalog has the Title
    Scope    string          // MOVIE | ALL_SEASONS | SEASONS
    Seasons  []int
    Profile  domain.ProfileID
    Status   Status
    CreatedAt time.Time
    AvailableItems, TotalItems int
}

type Issue struct {
    ID      domain.IssueID
    User    domain.UserID
    Title   domain.TitleID
    Episode *domain.EpisodeID
    Kind    string
    Text    string
    Status  string // OPEN | ACTION_PENDING | RESOLVED
    Comments int
    CreatedAt time.Time
}

type Reader interface {
    // Request returns one request. ErrNotFound if unknown.
    Request(ctx context.Context, id domain.RequestID) (Request, error)
    // RequestsForTitle returns all requests linked to a Title, newest first. Empty slice if none.
    RequestsForTitle(ctx context.Context, title domain.TitleID) ([]Request, error)
    // Requesters returns the distinct users with a non-declined request for the Title, in no particular
    // order. Empty slice if none. Activity uses it to route "available" notifications.
    Requesters(ctx context.Context, title domain.TitleID) ([]domain.UserID, error)
    // Owners returns the users who have the Title in their library. Empty slice if none. Activity uses it
    // for users who see only their own titles.
    Owners(ctx context.Context, title domain.TitleID) ([]domain.UserID, error)
    // OpenIssues returns OPEN and ACTION_PENDING issues, newest first. A nil title means all Titles.
    OpenIssues(ctx context.Context, title *domain.TitleID) ([]Issue, error)
    // Issue returns one issue. ErrNotFound if unknown.
    Issue(ctx context.Context, id domain.IssueID) (Issue, error)
}
```

## Events published

All durable.

```go
// RequestCreated: a request is waiting for approval. Not published for auto-approved requests.
type RequestCreated struct {
    Request domain.RequestID
    User    domain.UserID
    Kind    domain.MediaKind
    Tmdb    domain.TmdbID
    Scope   string
    Seasons []int
}

// RequestApproved: Catalog must make the scope tracked and monitored.
type RequestApproved struct {
    Request  domain.RequestID
    User     domain.UserID
    Kind     domain.MediaKind
    Tmdb     domain.TmdbID
    Scope    string // MOVIE | ALL_SEASONS | SEASONS
    Seasons  []int  // set for SEASONS
    Profile  domain.ProfileID
    Auto     bool   // approved by the user's auto-approve toggle or admin role
    ApprovedBy domain.UserID
}

type RequestDeclined struct {
    Request domain.RequestID
    User    domain.UserID
    Reason  string
}

// RequestCancelled: the requester withdrew their pending request, and its row is gone.
// Activity clears the request's attention item.
type RequestCancelled struct {
    Request domain.RequestID
    User    domain.UserID
}

// RequestAvailable: every item in scope is available. Published once per request.
type RequestAvailable struct {
    Request domain.RequestID
    User    domain.UserID
    Title   domain.TitleID
}

type IssueReported struct {
    Issue   domain.IssueID
    Title   domain.TitleID
    Episode *domain.EpisodeID
    Kind    string
    User    domain.UserID
}

// IssueCommented: someone replied on an Issue.
type IssueCommented struct {
    Issue  domain.IssueID
    Author domain.UserID
    Reporter domain.UserID
}

// IssueActionRequested: an admin chose a fix. Carries Title + Episode, not a MediaFile:
// Requests can't read Library. Acquisition and Subtitles resolve the file through library.Reader.
type IssueActionRequested struct {
    Issue   domain.IssueID
    Title   domain.TitleID
    Episode *domain.EpisodeID
    Action  string // REGRAB | RERUN_SUBTITLES
    // RemovedDownloads: downloads that waited for the user to map their import, which the admin removed
    // (Remove & blocklist) to make way for this REGRAB. Its search doesn't count them as queued, even before
    // Acquisition has dropped them. Empty otherwise.
    RemovedDownloads []domain.DownloadID
}

// LastOwnerRemoved: the last owner removed the Title from their library. Catalog removes the Title, and
// Library deletes its files.
type LastOwnerRemoved struct {
    Title domain.TitleID
    User  domain.UserID
}

// IssueResolved: the Issue was closed, by a completed action, by a person, or because its Title was removed.
type IssueResolved struct {
    Issue    domain.IssueID
    Reporter domain.UserID
    By       string // "ACTION" | "TITLE_REMOVED" | user ID
}
```

## Events and commands consumed

| Message | From | Reaction | Idempotency | Failure |
|---|---|---|---|---|
| `catalog.TitleAdded{RequestID}` | Catalog | Link `titleId`; status → `PROCESSING`; the request's user becomes an owner; build `request_items` from `catalog.Reader.Wanted` limited to the scope, the ones already in the library available at once. Without `RequestID`: every enabled admin becomes an owner | Event ID; item rows keyed by `(requestId, episodeId)` | Unknown `RequestID` → ignore |
| `catalog.MonitoringChanged{RequestID}` | Catalog | Same as `TitleAdded` for a Title that already existed | Same | Same |
| `catalog.MonitoringChanged` (no RequestID), `catalog.WantedReleased`, `catalog.EpisodesAnnounced` | Catalog | For non-terminal requests on that Title, add `request_items` for newly released episodes in scope | Keyed rows | — |
| `catalog.TitleAddFailed{RequestID}` | Catalog | Status → `FAILED` with the reason. Admin can retry. | Event ID | — |
| `catalog.TitleRemoved` | Catalog | The Title's owners are forgotten; requests on that Title stay as history (`titleId` kept); open Issues → `RESOLVED` + `IssueResolved{By: "TITLE_REMOVED"}` | Event ID | — |
| `library.ItemAvailable` | Library | Set `availableAt` on matching items, then recompute status: some → `PARTIALLY_AVAILABLE`, all → `AVAILABLE` + `RequestAvailable` (first time only) | Event ID; `availableAt` set once | — |
| `library.FileImported` (`Origin = DOWNLOAD`) | Library | Issues in `ACTION_PENDING` with `REGRAB` for that Title whose episode is in `Episodes` (an issue on the whole Title, or a movie, always matches) → `RESOLVED` + `IssueResolved{By: "ACTION"}` | Event ID; a resolved issue doesn't change | — |
| `subtitles.SubtitleAdded` | Subtitles | Issues in `ACTION_PENDING` with `RERUN_SUBTITLES` matched the same way by the payload's `Title` and `Episodes` → `RESOLVED` + `IssueResolved{By: "ACTION"}` | Event ID; a resolved issue doesn't change | — |
| `library.FileImported`, `library.FileRenamed`, `library.FileTranscoded` | Library | Queue `requests.tag-title` for the file's Title | Setting the same tags twice changes nothing | A Title or file that is gone needs nothing |

## External ports

```go
// JellyfinTags is implemented by internal/adapters/jellyfin.
type JellyfinTags interface {
    // TagTitle sets the owner tags on the Title's Jellyfin items. ErrNotInJellyfin while Jellyfin has no item.
    TagTitle(ctx context.Context, title TitleTags) error
    // TagLibrary sets the owner tags on every Jellyfin movie and series.
    TagLibrary(ctx context.Context, titles []TitleTags) error
}
type TitleTags struct { Kind domain.MediaKind; Tmdb domain.TmdbID; Owners []domain.UserID; Paths []string }
var ErrNotInJellyfin, ErrJellyfinOff error
```

## HTTP surface

Routes under `/api/requests`: requests at the root (`POST /api/requests`), issues under `/api/requests/issues`.

- `POST /api/requests` create `{kind, tmdbId, scope, seasons?}`. The profile is the default profile (`acquisition.Reader.DefaultProfile`; `1080p` on a fresh install). `409` problems: `already-requested` (the same user's open request covers it) with `instance` = `/api/requests/{existingId}`, or `already-monitored` (the Title is already in the user's library).
- `GET /api/requests/library` the IDs of the Titles in the caller's library: `{titleIds}`.
- `DELETE /api/requests/library/{titleId}` remove a Title from the caller's library (`204`); `404 not-in-library` when it isn't there.
- `GET /api/requests/titles/{titleId}/owners` the Title's owners with their names: `{owners}` (admin).
- `GET /api/requests` list, newest first: `{items, total, counts}`. Requesters see their own unless they have the "view others' requests" toggle (asking for another `userId` without it is `403`). Filters: `status` (repeatable), `userId`, `titleId`. `count=true` leaves `items` empty. `counts` has every status, counted over the visible requests ignoring `status`, for the status chips.
- `GET /api/requests/{id}` one request with item progress. Another user's request is `404` without the toggle.
- `POST /api/requests/{id}/approve` `{profileId?}` (admin). An unknown profile is `400`; a request that isn't `PENDING` is `409`.
- `POST /api/requests/{id}/decline` `{reason?}` (admin).
- `POST /api/requests/{id}/retry` re-publish `RequestApproved` for a `FAILED` request (admin).
- `DELETE /api/requests/{id}` cancel your own `PENDING` request (`204`), publishing `RequestCancelled`.
- `POST /api/requests/issues` `{titleId, episodeId?, kind, text}` (needs the "report issues" toggle, else `403`; admins always may). An unknown title, an episode of another title, an unknown kind or blank text is `400`.
- `GET /api/requests/issues` list, newest first: `{items, total}`. Visibility as for requests (own issues unless "view others' requests"). Filters: `status` (repeatable), `userId`, `titleId`, `count=true`. Each item carries the reporter's name, the title's name, the episode's season/number while Catalog knows them, the comment count, the last `action`, `resolvedAt` and `resolvedBy`.
- `GET /api/requests/issues/{id}`: `{issue, comments}`, comments oldest first. Another user's issue is `404` without the toggle.
- `POST /api/requests/issues/{id}/comments` `{body}` (reporter or admin; a visible issue someone else reported is `403`).
- `POST /api/requests/issues/{id}/actions` `{action: REGRAB | RERUN_SUBTITLES, waitingRemoved?}` (admin). An issue that isn't `OPEN` is `409 issue-status`. A REGRAB while a download for the issue's items waits for its import to be mapped (`IMPORT_PENDING_USER`) is `409 import-waiting`: `detail` names the release and `instance` is `/api/library/imports/{downloadId}`. With `waitingRemoved: true` (the admin removed it first) the downloads still waiting go in `RemovedDownloads`.
- `POST /api/requests/issues/{id}/resolve` (admin or reporter). A resolved issue is `409 issue-status`.

## Behaviour

**Scope** ([ticket 15](../../../.scratch/v1-spec/issues/15-users-and-auth.md))
- A request is for a movie, a whole series (`ALL_SEASONS`: every season plus future ones) or chosen seasons. Single-episode requests are not supported.
- No quotas. Approval is the only gate.

**Creation and approval**
- On `POST /requests`, Requests reads `identity.Reader` for the user's role and toggles:
  - Admin, or the toggle matching the kind (`autoApproveMovies` / `autoApproveTv`): approved at once, publishing `RequestApproved{Auto: true}`.
  - Otherwise status `PENDING` and `RequestCreated` is published (admins are notified).
- Duplicate guard: if a non-terminal request (not `DECLINED`/`FAILED`) of the same user already covers the same `(kind, tmdbId)` and every requested season, the API returns `409` with the existing request ID. A request whose Title was since removed from Catalog is history and covers nothing. Another user's request never blocks: each user asks for a Title for their own library.
- A request whose scope Catalog already monitors (`catalog.Reader.TitleByTmdb` + monitoring) is a user joining a Title that is already wanted. It is approved at once, as nothing new downloads, unless the Title is already in the user's library: then `409 already-monitored`.

**Owners** (owner decision: each user sees only their own titles; one copy of each file)
- An owner is a user who has the Title in their library. Owners come from:
  - a request that links to the Title (`TitleAdded{RequestID}`, `MonitoringChanged{RequestID}`): its user;
  - a Title that entered without a request (`TitleAdded` without `RequestID`: library scan, migration): every enabled admin.
- When a request links, items whose files Library already has (`library.Reader`) count as available at once. A user who joins a Title in the library gets `RequestAvailable` right away.
- `DELETE /api/requests/library/{titleId}` removes the Title from the caller's library and deletes their requests for it. When no owner is left, `LastOwnerRemoved` makes Catalog remove the Title, and Library deletes its files. The Storage page's `DELETE /api/catalog/titles/{id}` deletes a Title for everyone.
- `catalog.TitleRemoved` forgets the Title's owners.
- **Jellyfin tags:** each owner has the tag `magpie-user-<user ID, lower case>` on the Title's Jellyfin movie or series (episodes inherit the series' tags). A user who shows only their own titles (Identity) has their tag as their only allowed tag in Jellyfin, so Jellyfin shows them only the items tagged for them.
  - The `requests.tag-title` job sets a Title's tags after its owners change and after `FileImported`, `FileRenamed` or `FileTranscoded`: a movie file with a new name is a new Jellyfin item. It retries every minute, 10 times in all, while Jellyfin has no item for the Title yet, or no movie item at one of the Title's file paths.
  - The `requests.tag-library` job runs at start and daily. It gives each Title without an owner to the admins (this is how an upgraded server gets its owners), then sets the tags on every Jellyfin movie and series and removes owner tags from items that match no Title.
  - The adapter locks the item's `Tags` field, so a metadata refresh keeps the tags, even "Replace all metadata". Jellyfin 12 saves its own NFO by default and skips it on "Replace all metadata", so an NFO alone does not keep them.
  - A new file gets its tags before Jellyfin scans it: while Jellyfin has no item, the adapter writes them into the NFO Jellyfin reads first (`movie.nfo`, or the movie file's own `.nfo` when one exists; `tvshow.nfo` above a `Season` folder) and keeps the rest of the file. Jellyfin creates the item with the tags, so no write races its first metadata fetch. Magpie imports well within Jellyfin's scan delay (60 s by default). The next run of the job locks the tags.
  - Jellyfin finds items by TMDB ID (its `ProviderIds`); its `AnyProviderIdEquals` filter does nothing in 12.4, so the adapter lists every movie and series. A Jellyfin connection that is not set up needs no tags.
- Approving lets the admin override the profile.

**State machine**

```
PENDING ──approve──▶ APPROVED ──TitleAdded/MonitoringChanged──▶ PROCESSING
   │                     │                                          │
 decline           TitleAddFailed                         ItemAvailable (some)
   ▼                     ▼                                          ▼
DECLINED              FAILED ──retry──▶ APPROVED          PARTIALLY_AVAILABLE ──all items──▶ AVAILABLE
```

- `PENDING` can also end by the user cancelling (row deleted).
- **Available** ([ticket 18](../../../.scratch/v1-spec/issues/18-import-and-library.md)): an item counts as available once Library imports its file (`library.ItemAvailable`, published with `FileImported`). Magpie doesn't check Jellyfin.
- Items are the movie, or every released episode in scope. Episodes that release later are added as items.
- If a new item makes an `AVAILABLE` request incomplete, it moves back to `PARTIALLY_AVAILABLE`. `RequestAvailable` is never published twice for one request.

**Issues** ([ticket 15](../../../.scratch/v1-spec/issues/15-users-and-auth.md))
- An Issue has a kind (video, audio, subtitle, other), text, and a comment thread. Reporting needs the "report issues" toggle.
- Admin actions:
  - `REGRAB`: Acquisition blocklists the current file's release and searches again. This works even when the file has been transcoded (a manual override of "upgrades stop after transcode").
  - `RERUN_SUBTITLES`: Subtitles redoes subtitles for the file.
  - Either action sets `ACTION_PENDING` and publishes `IssueActionRequested`. The Issue resolves automatically when the matching `FileImported` or `SubtitleAdded` arrives, or manually.
- Only one action can be pending per Issue. A second action returns `409` until the first resolves. A resolved Issue takes no action.
- **REGRAB while a download waits for mapping** (owner decision, [ticket 27](../../../.scratch/v1-build/issues/27-issues-and-fix-actions.md)): a download in `IMPORT_PENDING_USER` holds the issue's items, so a REGRAB search would be rejected `ALREADY_QUEUED`. Requests checks `acquisition.Reader.DownloadsForTitle` (any waiting download of the title for a movie or a whole-title issue, else those covering the episode) and answers `409 import-waiting` naming it. The UI offers **View the release** (Activity → Imports, to map it) or **Remove it and continue**. That calls Library's Remove & blocklist for the waiting import (`DELETE /api/library/imports/{downloadId}` → `ImportRemoved`, Acquisition drops the download), then repeats the action with `waitingRemoved`. Acquisition blocklists the current file's release and runs the REGRAB search without counting the downloads in `RemovedDownloads` as queued, since its drop job may not have run yet.
- Comments and resolutions notify through Activity: an admin's reply notifies the reporter, the reporter's reply notifies admins, and `IssueResolved` notifies the reporter.

## Test seeds

1. **Given** a Requester without auto-approve, **when** they request a movie, **then** status is `PENDING`, `RequestCreated` is published, and `RequestApproved` is not.
2. **Given** a Requester with `autoApproveMovies`, **when** they request a movie, **then** status is `APPROVED` and `RequestApproved{Auto: true}` is published.
3. **Given** a Requester with `autoApproveMovies` only, **when** they request a series, **then** status is `PENDING`.
4. **Given** a `PENDING` request, **when** an admin approves with profile Q, **then** `RequestApproved{Profile: Q, ApprovedBy: admin}` is published.
5. **Given** a non-terminal request for TMDB 974576, **when** the same user requests the same movie, **then** the API returns `409` with the existing request ID; **when** another user requests it, **then** a new request is created.
6. **Given** `RequestApproved`, **when** `TitleAdded{RequestID}` arrives, **then** the request is `PROCESSING` with `titleId` set and one item per released episode in scope.
7. **Given** the same `TitleAdded` delivered twice, **then** item rows are not duplicated.
8. **Given** a `SEASONS [2]` request in `PROCESSING` with 10 items, **when** `ItemAvailable` arrives for 4 episodes of season 2 and 3 of season 1, **then** 4 items are available and status is `PARTIALLY_AVAILABLE`.
9. **Given** all items available except one, **when** `ItemAvailable` covers it, **then** status is `AVAILABLE` and `RequestAvailable` is published once; a redelivered event publishes nothing.
10. **Given** an `AVAILABLE` whole-series request, **when** `WantedReleased` adds a new episode, **then** status is `PARTIALLY_AVAILABLE`; **when** it becomes available, **then** status is `AVAILABLE` and no second `RequestAvailable` is published.
11. **Given** `TitleAddFailed{RequestID}`, **then** status is `FAILED`; **when** an admin retries, **then** `RequestApproved` is published again and status is `APPROVED`.
12. **Given** a user without the "view others' requests" toggle, **when** they list requests, **then** only their own are returned.
13. **Given** a user without the "report issues" toggle, **when** they `POST /issues`, **then** the API returns `403`.
14. **Given** an `OPEN` issue on episode E, **when** an admin requests `REGRAB`, **then** status is `ACTION_PENDING` and `IssueActionRequested{Episode: E, Action: REGRAB}` is published; a second action returns `409`.
15. **Given** an `ACTION_PENDING` `REGRAB` issue on episode E, **when** `library.FileImported` for E arrives, **then** the issue is `RESOLVED` and `IssueResolved{By: "ACTION"}` is published once.
16. **Given** a comment by an admin, **then** `IssueCommented{Reporter}` is published.
17. **Given** an `OPEN` issue on episode E and a download for E in `IMPORT_PENDING_USER`, **when** an admin requests `REGRAB`, **then** the API returns `409 import-waiting` naming the download and nothing is published; **when** the admin repeats it with `waitingRemoved`, **then** `IssueActionRequested{RemovedDownloads: [that download]}` is published.
18. **Given** a monitored movie whose file is in the library and owned by A, **when** B requests it, **then** B's request is approved at once, becomes `AVAILABLE` when it links, `RequestAvailable` goes to B, and B is an owner; **when** A requests it, **then** `409 already-monitored`.
19. **Given** a Title owned by A and B, **when** B removes it from their library, **then** B is no longer an owner, B's requests for it are gone, the Title's tags are queued again, and `LastOwnerRemoved` is not published; **when** A removes it too, **then** `LastOwnerRemoved{Title, A}` is published.
20. **Given** `TitleAdded{Origin: LIBRARY_SCAN}`, **then** every enabled admin owns the Title and its tags are queued.
21. **Given** Titles without an owner (a server upgraded from a release without owners), **when** the library tag job runs, **then** the admins own them and every Jellyfin movie and series gets its owner tags.
