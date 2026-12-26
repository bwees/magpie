# Requests

Handles users asking for Titles, admin approval, tracking each request until Jellyfin has it, and user-reported Issues.

- **Reads:** Catalog; Identity; Acquisition (the default profile for new requests, and the downloads that wait for mapping before a REGRAB); Library (the items already in the library when a user joins a Title, and the file paths for Jellyfin tags).
- **Publishes:** `RequestCreated`, `RequestApproved`, `RequestDeclined`, `RequestCancelled`, `RequestLinked`, `RequestAvailable`, `IssueReported`, `IssueCommented`, `IssueActionRequested`, `IssueResolved`, `LastOwnerRemoved`.
- **Consumes:** `catalog.TitleAdded`, `catalog.MonitoringChanged`, `catalog.TitleAddFailed`, `catalog.WantedReleased`, `catalog.EpisodesAnnounced`, `catalog.TitleRemoved`, `library.ItemAvailable`, `library.FileImported`, `library.FileRenamed`, `library.FileTranscoded`, `subtitles.SubtitleAdded`.
- **Read by:** Activity, the live events (the titles that a user requested), and the check of who may manage a title's files.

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
| `requests_requests` | `id`, `user_id`, `kind` (`MOVIE` \| `SERIES`), `tmdb_id`, `title_id?`, `scope` (`MOVIE` \| `ALL_SEASONS` \| `SEASONS`), `seasons` (JSON int[]), `profile_id`, `status` (`PENDING` \| `APPROVED` \| `PROCESSING` \| `PARTIALLY_AVAILABLE` \| `AVAILABLE` \| `DECLINED` \| `FAILED`), `created_at`, `decided_by?`, `decided_at?`, `decline_reason?`, `failure_reason?`, `available_at?` |
| `requests_request_items` | `request_id`, `episode_id?` (null for a movie), `available_at?` — one row per requested movie or released episode in scope, unique on `(request_id, episode_id)` |
| `issues` | `id`, `user_id`, `title_id`, `episode_id?`, `kind` (`VIDEO` \| `AUDIO` \| `SUBTITLE` \| `OTHER`), `text`, `status` (`OPEN` \| `ACTION_PENDING` \| `RESOLVED`), `pending_action?` (the action last asked for; kept after it resolves), `created_at`, `resolved_at?`, `resolved_by?` (`ACTION` \| `TITLE_REMOVED` \| user ID) |
| `issue_comments` | `id`, `issue_id`, `user_id`, `body`, `created_at` |
| `requests_owners` | `title_id`, `user_id` — primary key on both; one row per user who has the Title in their library |

A user is a requester of a Title when they have a request for it that is not declined. Activity and the live events use this list.

## Events published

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

// RequestLinked: the Title of an approved request is known, so its requester now sees the events of the
// Title. Not recorded.
type RequestLinked struct {
    Request domain.RequestID
    User    domain.UserID
    Title   domain.TitleID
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
// Acquisition and Subtitles find the file.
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

## Events consumed

| Message | Reaction |
|---|---|
| `catalog.TitleAdded{RequestID}` | Link `title_id`; status → `PROCESSING`; the request's user becomes an owner; build the request items from the wanted episodes of the Title in the scope, the ones already in the library available at once. Without `RequestID`: every enabled admin becomes an owner. An unknown `RequestID` changes nothing |
| `catalog.MonitoringChanged{RequestID}` | Same as `TitleAdded` for a Title that already existed |
| `catalog.MonitoringChanged` (no RequestID), `catalog.WantedReleased`, `catalog.EpisodesAnnounced` | For non-terminal requests on that Title, add items for newly released episodes in scope |
| `catalog.TitleAddFailed{RequestID}` | Status → `FAILED` with the reason. Admin can retry. |
| `catalog.TitleRemoved` | The Title's owners are forgotten; requests on that Title stay as history (`title_id` kept); open Issues → `RESOLVED` + `IssueResolved{By: "TITLE_REMOVED"}` |
| `library.ItemAvailable` | Set `available_at` on matching items, then recompute status: some → `PARTIALLY_AVAILABLE`, all → `AVAILABLE` + `RequestAvailable` (first time only) |
| `library.FileImported` (`Origin = DOWNLOAD`) | Issues in `ACTION_PENDING` with `REGRAB` for that Title whose episode is in `Episodes` (an issue on the whole Title, or a movie, always matches) → `RESOLVED` + `IssueResolved{By: "ACTION"}` |
| `subtitles.SubtitleAdded` | Issues in `ACTION_PENDING` with `RERUN_SUBTITLES` matched the same way by the payload's `Title` and `Episodes` → `RESOLVED` + `IssueResolved{By: "ACTION"}` |
| `library.FileImported`, `library.FileRenamed`, `library.FileTranscoded` | Queue the job `TagTitle` for the file's Title. A Title or file that is gone needs nothing |

## Clients

```go
// JellyfinTags is implemented by internal/clients/jellyfin.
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

- `POST /api/requests` create `{kind, tmdbId, scope, seasons?}`. The profile is the default profile (`1080p` on a fresh install). `409 already_requested` when the same user's open request covers it, or `409 already_monitored` (the Title is already in the user's library).
- `GET /api/requests/library` the IDs of the Titles in the caller's library: `{titleIds}`.
- `DELETE /api/requests/library/{titleId}` remove a Title from the caller's library (`204`); `404 not_in_library` when it isn't there.
- `GET /api/requests/titles/{titleId}/owners` the Title's owners with their names: `{owners}` (admin).
- `GET /api/requests` list, newest first: `{items, total, counts}`. Requesters see their own unless they have the "view others' requests" toggle (asking for another `userId` without it is `403`). Filters: `status` (repeatable), `userId`, `titleId`. `count=true` leaves `items` empty. `counts` has every status, counted over the visible requests ignoring `status`, for the status chips.
- `GET /api/requests/{id}` one request with item progress. Another user's request is `404` without the toggle.
- `POST /api/requests/{id}/approve` `{profileId?}` (admin). An unknown profile is `422 unknown_profile`; a request that isn't `PENDING` is `409`.
- `POST /api/requests/{id}/decline` `{reason?}` (admin).
- `POST /api/requests/{id}/retry` re-publish `RequestApproved` for a `FAILED` request (admin).
- `DELETE /api/requests/{id}` cancel your own `PENDING` request (`204`), publishing `RequestCancelled`.
- `POST /api/requests/issues` `{titleId, episodeId?, kind, text}` (needs the "report issues" toggle, else `403`; admins always may). An unknown title, an episode of another title, an unknown kind or blank text is `422`.
- `GET /api/requests/issues` list, newest first: `{items, total}`. Visibility as for requests (own issues unless "view others' requests"). Filters: `status` (repeatable), `userId`, `titleId`, `count=true`. Each item carries the reporter's name, the title's name, the episode's season/number while Catalog knows them, the comment count, the last `action`, `resolvedAt` and `resolvedBy`.
- `GET /api/requests/issues/{id}`: `{issue, comments}`, comments oldest first. Another user's issue is `404` without the toggle.
- `POST /api/requests/issues/{id}/comments` `{body}` (reporter or admin; a visible issue someone else reported is `403`).
- `POST /api/requests/issues/{id}/actions` `{action: REGRAB | RERUN_SUBTITLES, waitingRemoved?}` (admin). An issue that isn't `OPEN` is `409 issue_status`. A REGRAB while a download for the issue's items waits for its import to be mapped (`IMPORT_PENDING_USER`) is `409 import_waiting`, and `detail` names the release. With `waitingRemoved: true` (the admin removed it first) the downloads still waiting go in `RemovedDownloads`.
- `POST /api/requests/issues/{id}/resolve` (admin or reporter). A resolved issue is `409 issue_status`.

## Behaviour

**Scope** ([ticket 15](../../../.scratch/v1-spec/issues/15-users-and-auth.md))
- A request is for a movie, a whole series (`ALL_SEASONS`: every season plus future ones) or chosen seasons. Single-episode requests are not supported.
- No quotas. Approval is the only gate.

**Creation and approval**
- On `POST /requests`, Requests reads the user's role and toggles:
  - Admin, or the toggle matching the kind (`autoApproveMovies` / `autoApproveTv`): approved at once, publishing `RequestApproved{Auto: true}`.
  - Otherwise status `PENDING` and `RequestCreated` is published (admins are notified).
- Duplicate guard: if a non-terminal request (not `DECLINED`/`FAILED`) of the same user already covers the same `(kind, tmdbId)` and every requested season, the API returns `409 already_requested`. A request whose Title was since removed from Catalog is history and covers nothing. Another user's request never blocks: each user asks for a Title for their own library.
- A request whose scope Catalog already monitors is a user joining a Title that is already wanted. It is approved at once, as nothing new downloads, unless the Title is already in the user's library: then `409 already_monitored`.

**Owners** (owner decision: each user sees only their own titles; one copy of each file)
- An owner is a user who has the Title in their library. Owners come from:
  - a request that links to the Title (`TitleAdded{RequestID}`, `MonitoringChanged{RequestID}`): its user;
  - a Title that entered without a request (`TitleAdded` without `RequestID`: library scan, migration): every enabled admin.
- When a request links, items whose files Library already has count as available at once. A user who joins a Title in the library gets `RequestAvailable` right away.
- `DELETE /api/requests/library/{titleId}` removes the Title from the caller's library and deletes their requests for it. When no owner is left, `LastOwnerRemoved` makes Catalog remove the Title, and Library deletes its files. The Storage page's `DELETE /api/catalog/titles/{id}` deletes a Title for everyone.
- `catalog.TitleRemoved` forgets the Title's owners.
- **Jellyfin tags:** each owner has the tag `magpie-user-<user ID, lower case>` on the Title's Jellyfin movie or series (episodes inherit the series' tags). A user who shows only their own titles (Identity) has their tag as their only allowed tag in Jellyfin, so Jellyfin shows them only the items tagged for them.
  - The `TagTitle` job sets a Title's tags after its owners change and after `FileImported`, `FileRenamed` or `FileTranscoded`: a movie file with a new name is a new Jellyfin item. It has 7 attempts with a longer wait each time, about 40 minutes in all, while Jellyfin has no item for the Title yet, or no movie item at one of the Title's file paths.
  - The schedule `TagLibrary` runs at start and daily. It gives each Title without an owner to the admins (this is how an upgraded server gets its owners), then sets the tags on every Jellyfin movie and series and removes owner tags from items that match no Title.
  - The client locks the item's `Tags` field, so a metadata refresh keeps the tags, even "Replace all metadata". Jellyfin 12 saves its own NFO by default and skips it on "Replace all metadata", so an NFO alone does not keep them.
  - A new file gets its tags before Jellyfin scans it: while Jellyfin has no item, the client writes them into the NFO Jellyfin reads first (`movie.nfo`, or the movie file's own `.nfo` when one exists; `tvshow.nfo` above a `Season` folder) and keeps the rest of the file. Jellyfin creates the item with the tags, so no write races its first metadata fetch. Magpie imports well within Jellyfin's scan delay (60 s by default). The next run of the job locks the tags.
  - Jellyfin finds items by TMDB ID (its `ProviderIds`); its `AnyProviderIdEquals` filter does nothing in 12.4, so the client lists every movie and series. A Jellyfin connection that is not set up needs no tags.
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
- **REGRAB while a download waits for mapping** (owner decision, [ticket 27](../../../.scratch/v1-build/issues/27-issues-and-fix-actions.md)): a download in `IMPORT_PENDING_USER` holds the issue's items, so a REGRAB search would be rejected `ALREADY_QUEUED`. Requests checks the title's downloads (any waiting download for a movie or a whole-title issue, else those covering the episode) and answers `409 import_waiting` naming it. The UI offers **View the release** (Activity → Imports, to map it) or **Remove it and continue**. That calls Library's Remove & blocklist for the waiting import (`DELETE /api/library/imports/{downloadId}` → `ImportRemoved`, Acquisition drops the download), then repeats the action with `waitingRemoved`. Acquisition blocklists the current file's release and runs the REGRAB search without counting the downloads in `RemovedDownloads` as queued, since its drop job may not have run yet.
- Comments and resolutions notify through Activity: an admin's reply notifies the reporter, the reporter's reply notifies admins, and `IssueResolved` notifies the reporter.

## Test seeds

1. **Given** a Requester without auto-approve, **when** they request a movie, **then** status is `PENDING`, `RequestCreated` is published, and `RequestApproved` is not.
2. **Given** a Requester with `autoApproveMovies`, **when** they request a movie, **then** status is `APPROVED` and `RequestApproved{Auto: true}` is published.
3. **Given** a Requester with `autoApproveMovies` only, **when** they request a series, **then** status is `PENDING`.
4. **Given** a `PENDING` request, **when** an admin approves with profile Q, **then** `RequestApproved{Profile: Q, ApprovedBy: admin}` is published.
5. **Given** a non-terminal request for TMDB 974576, **when** the same user requests the same movie, **then** the API returns `409 already_requested`; **when** another user requests it, **then** a new request is created.
6. **Given** `RequestApproved`, **when** `TitleAdded{RequestID}` arrives, **then** the request is `PROCESSING` with `title_id` set and one item per released episode in scope.
7. **Given** a request that is linked already, **when** it is linked again, **then** item rows are not duplicated.
8. **Given** a `SEASONS [2]` request in `PROCESSING` with 10 items, **when** `ItemAvailable` arrives for 4 episodes of season 2 and 3 of season 1, **then** 4 items are available and status is `PARTIALLY_AVAILABLE`.
9. **Given** all items available except one, **when** `ItemAvailable` covers it, **then** status is `AVAILABLE` and `RequestAvailable` is published once; a second `ItemAvailable` for the same item publishes nothing.
10. **Given** an `AVAILABLE` whole-series request, **when** `WantedReleased` adds a new episode, **then** status is `PARTIALLY_AVAILABLE`; **when** it becomes available, **then** status is `AVAILABLE` and no second `RequestAvailable` is published.
11. **Given** `TitleAddFailed{RequestID}`, **then** status is `FAILED`; **when** an admin retries, **then** `RequestApproved` is published again and status is `APPROVED`.
12. **Given** a user without the "view others' requests" toggle, **when** they list requests, **then** only their own are returned.
13. **Given** a user without the "report issues" toggle, **when** they `POST /issues`, **then** the API returns `403`.
14. **Given** an `OPEN` issue on episode E, **when** an admin requests `REGRAB`, **then** status is `ACTION_PENDING` and `IssueActionRequested{Episode: E, Action: REGRAB}` is published; a second action returns `409`.
15. **Given** an `ACTION_PENDING` `REGRAB` issue on episode E, **when** `library.FileImported` for E arrives, **then** the issue is `RESOLVED` and `IssueResolved{By: "ACTION"}` is published once.
16. **Given** a comment by an admin, **then** `IssueCommented{Reporter}` is published.
17. **Given** an `OPEN` issue on episode E and a download for E in `IMPORT_PENDING_USER`, **when** an admin requests `REGRAB`, **then** the API returns `409 import_waiting` naming the download and nothing is published; **when** the admin repeats it with `waitingRemoved`, **then** `IssueActionRequested{RemovedDownloads: [that download]}` is published.
18. **Given** a monitored movie whose file is in the library and owned by A, **when** B requests it, **then** B's request is approved at once, becomes `AVAILABLE` when it links, `RequestAvailable` goes to B, and B is an owner; **when** A requests it, **then** `409 already_monitored`.
19. **Given** a Title owned by A and B, **when** B removes it from their library, **then** B is no longer an owner, B's requests for it are gone, the Title's tags are queued again, and `LastOwnerRemoved` is not published; **when** A removes it too, **then** `LastOwnerRemoved{Title, A}` is published.
20. **Given** `TitleAdded{Origin: LIBRARY_SCAN}`, **then** every enabled admin owns the Title and its tags are queued.
21. **Given** Titles without an owner (a server upgraded from a release without owners), **when** the library tag job runs, **then** the admins own them and every Jellyfin movie and series gets its owner tags.
