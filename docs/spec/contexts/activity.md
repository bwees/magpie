# Activity

What happened, and telling the right people. Activity records every recorded event onto title timelines and the global history, keeps the per-movie/episode pipeline status the UI shows, and delivers notifications in-app and to each user's external URLs.

- **Reads:** Catalog, Identity, Requests and Transcode (agent names); the downloads of Acquisition and the jobs of Transcode for the pipeline repair.
- **Publishes:** `activity.NotificationCreated`, `activity.AttentionChanged`, `activity.ProjectionUpdated`. None of them is recorded.
- **Consumes:** every recorded event in the [event catalog](../00-context-map.md#event-catalog), including `platform.ServiceHealthChanged`.
- **Import from Sonarr/Radarr:** `ImportTimeline` puts the grab and import history onto timelines.
- **Decided in:**
  - [ticket 25](../../../.scratch/v1-spec/issues/25-notifications-activity.md), including the shoutrrr amendment.
  - [ticket 23](../../../.scratch/v1-spec/issues/23-module-boundaries.md): the pipeline status projection.
  - [ticket 17](../../../.scratch/v1-spec/issues/17-pipeline-ia.md): the timeline and "Needs you" UI.

## Owns / Must not

| Owns | Must not |
|---|---|
| Title timelines, global history, pipeline-status projection | Change the state of any other area |
| The attention list ("Needs you" and the Home badge) | Act on attention items (actions call the owner's HTTP API) |
| In-app notifications and read state | Decide *whether* something failed; it only reports events |
| Each user's notification URLs and their event subscriptions | Send notifications for events the user's role may not see |
| | Store progress ticks |

## Data model

| Table | Key columns |
|---|---|
| `activity_timeline` | `id`, `event_id` (unique), `title_id`, `episode_ids` JSON, `type`, `severity` (`INFO` \| `WARN` \| `ERROR`), `text`, `detail`, `at` |
| `activity_history` | `id`, `event_id` (unique), `type`, `severity`, `title_id` (nullable), `title_name` (the name when recorded, kept after removal), `episode_ids` JSON, `summary`, `detail`, `at` |
| `activity_pipeline` | PK (`title_id`, `episode_id`; `episode_id` = `""` for movies), `season`, `number` (sort order, from Catalog and `EpisodeGroupChanged`), facet columns `wanted`, `search`, `download`, `download_id`, `file`, `media_file_id`, `jellyfin`, `note` (the latest event's own detail), `stage`, `failed`, `detail`, `subs_chip` JSON, `steps` JSON (download, import, subtitles and transcode), `last_event_id` (the latest event that changed the row), `updated_at` |
| `activity_attention` | `id`, `kind` (`REQUEST_PENDING` \| `ISSUE_OPEN` \| `PIPELINE_FAILED` \| `AGENT_OFFLINE` \| `SERVICE_DOWN` \| `TRANSCODE_FAILED`), `ref` (request/issue/title/media file/agent/service ID), `title_id?`, `text`, `action` (`APPROVE` \| `REGRAB` \| `SEARCH_AGAIN` \| `RETRY` \| `VIEW_AGENT` \| `OPEN_TITLE` \| `OPEN_SETTINGS`; the UI picks the label and the owner's endpoint), `opened_at`, `opened_event_id`, `cleared_at?`, `cleared_event_id?`; unique open (`kind`, `ref`) |
| `activity_refs` | PK (`kind` `MEDIA_FILE` \| `DOWNLOAD` \| `SEARCH`, `ref`), `title_id`, `episode_ids` JSON. Written first, from `FileImported`, `ReleaseGrabbed`/`DownloadCompleted` and `SearchStarted`, so events carrying only a file, download or search ID find their title |
| `activity_removed_titles` | `title_id` PK, `removed_at`. Events arriving after `catalog.TitleRemoved` (e.g. `FileDeleted{TITLE_REMOVED}`) add nothing to that title's timeline or pipeline |
| `activity_notifications` | `id`, `user_id`, `event_id`, `kind`, `title`, `body`, `link`, `created_at`, `read_at`; unique (`user_id`, `event_id`, `kind`) |
| `activity_notification_urls` | `id`, `user_id`, `label`, `url` (secret; never returned unmasked), `kinds` JSON, `created_at`, `last_sent_at`, `last_error` |

An event gets its ID (a ULID) when Activity records it. The rows of one event share it as `event_id`.

A page of entries is newest first: `before` selects older entries, and `limit` is 50 by default and at most 200.

## Events published

```go
// One per recipient per notification. It implements domain.Personal with Recipient() = User, so only that
// user gets it live, and no admin.
type NotificationCreated struct {
    Notification string // ID
    User         domain.UserID
    Kind         string
    Title, Link  string
}

// An attention item opened or cleared. Only admins get it live.
type AttentionChanged struct {
    Item   string // attention item ID
    Kind   string
    Ref    string
    Open   bool   // false = cleared
    Count  int    // open items after this change (Home badge)
}

// A projection changed; views showing it refetch.
type ProjectionUpdated struct {
    Projection string          // TIMELINE | HISTORY | PIPELINE
    Title      *domain.TitleID // nil for HISTORY
}
```

## Events consumed

One handler gets every event before the handlers of the other areas, in the transaction of the publisher. For a recorded event, it runs the steps below in order. An error in a step undoes the complete change of the publisher. Each changed projection publishes `ProjectionUpdated`.

| Step | Reaction |
|---|---|
| `timeline` | Events about a title (directly, or through `activity_refs`) write one `activity_timeline` row with rendered text. `catalog.TitleRemoved` deletes that title's timeline. An event without a text of its own shows its type. |
| `history` | Every recorded event writes one `activity_history` row, with the title's name from Catalog. |
| `pipeline` | Updates facets for the affected movie/episode rows, then recomputes `stage` and the chips (tables below). `catalog.TitleRemoved` deletes the title's rows. Opens and clears `PIPELINE_FAILED` items, since only it knows when a row's `failed` changes. |
| `attention` | Opens and clears the other `activity_attention` items (table below) and publishes `AttentionChanged` for each change. |
| `notify` | Maps the event to notification kinds and recipients (table below), writes in-app rows, publishes `NotificationCreated`, and queues one `SendNotification` job per matching external URL. |

### Pipeline facets

| Event | Facet change (for the payload's title/episodes) |
|---|---|
| `catalog.TitleAdded`, `MonitoringChanged` (+) | Create rows: `wanted=true`, everything else empty |
| `catalog.MonitoringChanged` (−) | `wanted=false` (row kept, shown as unmonitored) |
| `acquisition.SearchStarted` | `search=RUNNING` |
| `acquisition.SearchCompleted` | `Outcome = NOTHING_ACCEPTED` → `search=NOTHING_ACCEPTED`; `GRABBED`, `PENDING_DELAY`, `RELEASES_FOUND` or `NO_RELEASES` → `search` cleared (detail "Waiting for a better release" when pending, "No releases found" when none came back) |
| `acquisition.ReleaseRejected` | Rows downloading its `Download`: `download=` cleared, detail "Rejected: <reason>". Other searching or downloading rows: detail only; search stays `RUNNING` |
| `acquisition.ReleaseGrabbed` | `download=ACTIVE` |
| `acquisition.DownloadFailed` | `download=FAILED` on the rows still on that download (a fallback grab keeps its rows) |
| `acquisition.DownloadRemoved` | `download=` none on the rows still on that download |
| `acquisition.DownloadCompleted` | `download=DONE` |
| `library.FileImported` | `file=PRESENT`, `jellyfin=false`, `subtitles=PENDING`, `download=` cleared |
| `library.ImportFailed` | `download=FAILED`, detail = reason |
| `subtitles.CoverageSettled` | `subtitles=SETTLED` with satisfied/missing languages |
| `transcode.JobQueued` (transcode kind) | `transcode=QUEUED` |
| `transcode.JobStarted` (transcode kind) | `transcode=RUNNING`, job ID stored |
| `transcode.TranscodeSkipped` | `transcode=SKIPPED` with reason |
| `transcode.JobFailed` (transcode kind, `Final`) | `transcode=FAILED` |
| `transcode.JobFailed` (transcode kind, not `Final`) | `transcode=QUEUED`: the job waits for its next attempt, whose `JobStarted` sets `RUNNING` again |
| `transcode.JobCancelled` | `transcode` step cleared |
| `library.FileTranscoded` | `transcode=DONE`, saved % from sizes |
| `library.ItemAvailable` | `jellyfin=true` |
| `library.FileDeleted` | `REMOVED` / `TITLE_REMOVED` / `ROOT_FOLDER_REMOVED`: `file=NONE`, transcode/subtitles/jellyfin cleared. `UPGRADED`: no change, because the row already reflects the replacing file from its `FileImported`. |

Which rows an event changes:
- Events with episodes change those episodes' rows; events with a title and no episodes change every row of the title (a movie has one).
- `SearchCompleted` and `DownloadFailed` use the episodes their `SearchStarted` / `ReleaseGrabbed` named; `ImportFailed` finds its title through the download.
- File events (`CoverageSettled`, `Job…`, `TranscodeSkipped`, `FileTranscoded`, `FileDeleted`) change the rows whose `media_file_id` is that file, so events for a replaced file change nothing.
- `ReleaseRejected` with a `Download` changes the rows whose current download is that ID; rows the fallback covers are moved by that `ReleaseGrabbed`. Its detail then goes on the title's other rows that are searching or downloading. Without a `Download` (rejected before the grab, or stored before the field existed), only the detail changes.
- `FileImported` also stores `media_file_id` and clears the transcode step: the new file isn't eligible yet.
- The detail is the latest event's note ("Rejected: …", "No accepted release", a failure reason) unless a stage rule names one.

### Stage derivation

Main stages: Requested → Searching → Downloading → Importing → Available, where Available means the file is in the library. Evaluated top to bottom; the first match wins.

1. `download=ACTIVE` → `DOWNLOADING` (detail "Upgrade" when `file=PRESENT`).
2. `file=NONE` and `download=DONE` → `IMPORTING`.
3. `file=NONE` and `download=FAILED` → `DOWNLOADING`, `failed=true`.
4. `file=NONE` and `search=RUNNING` → `SEARCHING`.
5. `file=NONE` and `search=NOTHING_ACCEPTED` → `SEARCHING`, `failed=true`.
6. `file=NONE` → `REQUESTED`.
7. `jellyfin=false` → `IMPORTING`, detail "Waiting for Jellyfin". Library publishes `ItemAvailable` with every `FileImported`, so this only lasts until that event is handled.
8. Otherwise → `AVAILABLE`.

### Chips

Shown beside the bar; they never change the main stage.

| Chip | Facet | Text |
|---|---|---|
| Subs | `subtitles=PENDING` | "Subs …" |
| | `subtitles=SETTLED`, none missing | "Subs ✓ en, es" |
| | `subtitles=SETTLED`, some missing | "Subs ✓ en · es missing" |

The transcode state is not a chip. It is the `transcode` step in `Steps`. The live % of a running job comes from `JobProgressed` and is never stored.

### Attention items

| Opens on | Clears on | Kind |
|---|---|---|
| `requests.RequestCreated` | `RequestApproved` / `RequestDeclined` for that request | `REQUEST_PENDING` |
| `requests.IssueReported` | `requests.IssueResolved` | `ISSUE_OPEN` |
| pipeline row becomes `failed=true` | row no longer failed | `PIPELINE_FAILED` (one per title) |
| `transcode.JobFailed{Final}` (transcode kind) | a later `JobQueued` or `FileTranscoded` for the file | `TRANSCODE_FAILED` (ref = media file) |
| `transcode.AgentOffline` | `transcode.AgentOnline` | `AGENT_OFFLINE` |
| `platform.ServiceHealthChanged{Healthy: false}` | same with `Healthy: true` | `SERVICE_DOWN` |

An admin can also dismiss every open item with `POST /api/activity/attention/clear`. A dismissed item gets `cleared_at` and no `cleared_event_id`, and Activity publishes `AttentionChanged{Open: false}` for it. Its clearing event then changes nothing, and its next opening event opens a new item.

### Notification kinds and recipients

| Kind | From event | Recipients | Role scope |
|---|---|---|---|
| `REQUEST_PENDING` | `requests.RequestCreated` (only published when not auto-approved) | Admins | Admin |
| `REQUEST_APPROVED` | `requests.RequestApproved` | Request's user | Requester |
| `REQUEST_DECLINED` | `requests.RequestDeclined` | Request's user | Requester |
| `REQUEST_AVAILABLE` | `requests.RequestAvailable` | Request's user | Requester |
| `ISSUE_REPORTED` | `requests.IssueReported` | Admins | Admin |
| `ISSUE_REPLY` / `ISSUE_RESOLVED` | `requests.IssueCommented` / `IssueResolved` | Reporter (and admins for replies by the reporter) | Requester |
| `IMPORT_FAILED` | `library.ImportFailed` | Admins | Admin |
| `DOWNLOAD_FAILED` | `acquisition.DownloadFailed` | Admins | Admin |
| `TRANSCODE_FAILED` | `transcode.JobFailed` (transcode kind, `Final = true`) | Admins | Admin |
| `SERVICE_UNREACHABLE` | `platform.ServiceHealthChanged{Healthy: false}` | Admins | Admin |
| `AGENT_OFFLINE` | `transcode.AgentOffline` | Admins | Admin |
| `GRABBED` | `acquisition.ReleaseGrabbed` | Opt-in only | Admin |
| `IMPORTED` | `library.FileImported` | Opt-in only | Admin |
| `TRANSCODED` | `library.FileTranscoded` | Opt-in only | Admin |
| `BLOCKED_FILE_REJECTED` | `acquisition.ReleaseRejected` with `blockedFile` | Opt-in only | Admin |

- **In-app:** created for every recipient of the non-opt-in kinds. Opt-in kinds go only to URLs that subscribe to them, never in-app.
- **Admin scope for requester kinds:** admins may subscribe their URLs to requester-scoped kinds for *any* user.
- **Requester limits:** requesters may subscribe only to requester-scoped kinds for their own requests. Saving any other kind returns `422`; at send time it's also skipped.
- **Issue links:** issue notifications link to the issue's thread, `/requests?issue={id}`.
- **Request lookups:** recipients and titles come from Requests (request → user) and Catalog (title name for message text).
- **Recipients:** "Admins" means the enabled admins; a disabled user gets nothing, in-app or by URL. Failures that carry only a download or file ID find their title through `activity_refs`.
- **Only my titles:** a user with `OnlyOwnTitles` gets a notice about a title (the failures, `GRABBED`, `IMPORTED`, `TRANSCODED`, `BLOCKED_FILE_REJECTED`) only when the title is in their library (they are an owner), in-app and by URL. Request, issue and system notices are not filtered: an admin still approves requests and answers issues.
- **Links:** in-app links are app paths: the title (`/titles/{id}`) when known, else `/requests`, `/settings/connections` (service unreachable), `/activity/agents` (agent offline) or `/activity`. External messages carry the same path joined to `MAGPIE_BASE_URL`, or no link when it is unset.
- **Sending:** one `SendNotification` job per subscribed URL, queued in the transaction of the event. The job names the URL by ID, so the secret stays out of the queue. At send time it is dropped if the URL was deleted, no longer subscribes to the kind, or its owner may no longer hold the kind (demoted or disabled).
  - `ErrNotificationUnavailable`: stored in `last_error` and tried again, 5 times in all, with a longer wait each time.
  - `ErrRejected` or an invalid URL: not retried; `last_error` is stored at once.
  - A delivery sets `last_sent_at` and clears `last_error`.

## Clients

```go
type NotificationSender interface {
    // Validate parses a shoutrrr URL (discord://, telegram://, ntfy://, pushover://, smtp://, …).
    // ErrInvalidURL for unknown schemes or malformed tokens. No network call.
    Validate(url string) error
    // Send delivers one message. Returns ErrRejected (4xx from the service) or
    // ErrNotificationUnavailable (network/5xx).
    Send(ctx context.Context, url string, m NotificationMessage) error
}

type NotificationMessage struct{ Title, Body, Link string }
```

Implemented in `internal/clients/shoutrrr` with the nicholas-fedor fork of shoutrrr (MIT).

- **Schemes:** `discord`, `gotify`, `ntfy`, `pushover`, `slack`, `smtp`, `telegram`. These parse without a network call; other shoutrrr services (matrix signs in on parse, for one) are `ErrInvalidURL`.
- **Errors:** the client reads the service's last HTTP exchange, because some services (telegram) swallow failed responses. A 4xx other than 408/429 is `ErrRejected`; every other failure (network, 5xx, 408, 429, SMTP) is `ErrNotificationUnavailable`.

## HTTP surface

| Route | Who | Purpose |
|---|---|---|
| `GET /api/activity/timeline?title=&before=&limit=` | signed in (requesters: own requested titles, without details such as release names) | Title timeline |
| `GET /api/activity/pipeline?title=` | same | Pipeline rows (stage + chips) for one title |
| `GET /api/activity/pipeline?titles=…&titles=…` | signed in (requesters: own titles; at most 500 titles) | Summary stage per title (library grids) |
| `GET /api/activity/pipeline?requests=…&requests=…` | signed in (requesters: own requests; at most 500 requests) | Summary stage per request, over the seasons of the request |
| `GET /api/activity/pipeline?active=true` | signed in (requesters: own titles) | Rows currently searching, downloading, importing or transcoding ("Live now"), at most 200 |
| `GET /api/activity/pipeline?recent=true` | signed in (requesters: own titles, found among the latest 500) | Summary row of the 24 titles whose pipeline changed most recently, newest first (Home "Recently active"; Catalog can't sort by activity) |
| `GET /api/activity/history?severity=&before=&limit=` | admin | Global feed |
| `GET /api/activity/attention` | admin | Open attention items ("Needs you") |
| `POST /api/activity/attention/clear` | admin | Dismiss every open attention item (`204`) |
| `GET /api/activity/notifications?unread=&before=&limit=` | signed in | Own in-app notifications, newest first, plus `unreadCount` |
| `POST /api/activity/notifications/{id}/read`, `POST …/read-all` | signed in | Mark read (`204`; someone else's notification is `404`) |
| `GET /api/activity/notification-kinds` | signed in | Kinds the caller's role may subscribe to: `kind`, `label`, `scope` (`REQUESTER` \| `ADMIN`), `optIn` |
| `GET/POST /api/activity/notification-urls` | signed in | Own URLs (masked) / add `{label, url, kinds}` |
| `PATCH/DELETE /api/activity/notification-urls/{id}` | owner | Edit `{label?, kinds?}` (null or left out = unchanged), delete |
| `POST /api/activity/notification-urls/{id}/test` | owner | Send a test message now: `204`, `422 notification_rejected` when the service refuses it, `503 notification_unavailable` when it can't be reached |

- Pipeline takes exactly one of `title`, `titles`, `requests`, `active=true` or `recent=true`; anything else is `422`. A title a requester may not see is `404`.
- `before` is an RFC 3339 time; `limit` is 50 by default and at most 200.
- Requesters may see a title that they requested, or any requested title with `ViewOthersRequests`.

## Behaviour

- **Retention:**
  - Timeline rows live as long as their title and are deleted on `catalog.TitleRemoved`.
  - History rows older than 90 days, and in-app notifications older than 90 days, are pruned daily.
- **Severity:** `*Failed`, `ReleaseRejected`, `AgentOffline`, `SearchCompleted` with nothing accepted → `WARN` or `ERROR`. The rest are `INFO`.
  - `ERROR`: `DownloadFailed`, `ImportFailed`, `TitleAddFailed`, final `JobFailed`, `ServiceHealthChanged{Healthy: false}`.
  - `WARN`: `ReleaseRejected`, `TranscodeSwapRejected`, `AgentOffline`, `SearchCompleted{NOTHING_ACCEPTED}`, non-final `JobFailed`.
- **Pipeline repair:** once per boot, the job `RepairPipeline` checks the rows still waiting on a download or a running transcode against their owners. Earlier releases left such rows behind, because `ReleaseRejected` carried no download and a non-final `JobFailed` changed nothing.
  - `download=ACTIVE` whose download isn't in Acquisition's active downloads → `download=` cleared.
  - `transcode=RUNNING` whose job is `QUEUED` or `OFFERED` → `QUEUED`; cancelled or unknown → step cleared. Other states keep the step.
  - The repair is one transaction, so no event changes a row in between. Changed titles get their `PIPELINE_FAILED` item opened or cleared and a `ProjectionUpdated`.
- **"Needs you"** (home screen) is the attention list Activity owns (table above). The UI reads `GET /api/activity/attention`, updates it from `AttentionChanged`, and calls the owner's API for each action (approve → Requests, search again → Acquisition, view agent → Transcode).
- **Limits:** at most 10 notification URLs per user. A URL is validated on save; invalid → `422`. The 11th URL, and a kind the caller's role may not hold, are also `422`, each with its own code (`invalid_notification_url`, `notification_url_limit`, `notification_kind_not_allowed`).
- **Labels:** trimmed, at most 60 characters; a blank label becomes the service name (`Ntfy`). Kinds are deduped and stored in the table's order.
- **Secrets:** URLs are never returned in full. Responses show scheme and host plus `…`, and only the owner can edit them. Another user's URL is `404`.
- **Settings owned:** `activity.historyRetentionDays` (90), `activity.notificationRetentionDays` (90).

## Test seeds

1. **Given** `catalog.TitleAdded` for a movie, **then** one pipeline row exists at `REQUESTED` and one timeline row is written.
2. **Given** one recorded event, **then** exactly one timeline row, one history row and one pipeline update exist.
3. **Given** a movie at `SEARCHING`, **when** `ReleaseGrabbed` then `DownloadCompleted` then `FileImported` arrive, **then** the stage moves `DOWNLOADING` → `IMPORTING` → `IMPORTING` ("Waiting for Jellyfin") until `ItemAvailable` and the Subs chip is "Subs …".
4. **Given** a file imported, **when** `ItemAvailable` arrives, **then** the stage is `AVAILABLE` even while subtitles are still pending; after `CoverageSettled{Satisfied: [en]}` the Subs chip is "Subs ✓ en".
5. **Given** an available file, **when** `JobQueued` then `JobStarted` then `FileTranscoded` arrive, **then** the stage stays `AVAILABLE` and the transcode step goes `QUEUED` → `RUNNING` (with job ID) → `DONE`.
6. **Given** an available file, **when** an upgrade `ReleaseGrabbed` arrives, **then** `DOWNLOADING` with detail "Upgrade".
7. **Given** `SearchCompleted{Outcome: NOTHING_ACCEPTED}`, **then** `SEARCHING` with `failed=true`, and that row is the summary stage of the title.
8. **Given** a handler that publishes a second event, **then** the history has both events in the order of their `Publish` calls.
9. **Given** `catalog.TitleRemoved`, **then** the title's timeline and pipeline rows are deleted and history rows stay.
10. **Given** `requests.RequestApproved` for user U, **then** U gets one in-app `REQUEST_APPROVED` notification and one `NotificationCreated` event; admins get nothing.
11. **Given** `library.ImportFailed`, **then** every enabled admin gets an in-app `IMPORT_FAILED`, and each admin URL subscribed to it gets one `SendNotification` job.
12. **Given** a requester saves a URL subscribed to `IMPORT_FAILED`, **then** `422`.
13. **Given** `ReleaseGrabbed` and no URL subscribed to `GRABBED`, **then** no in-app notification and no send job.
14. **Given** `NotificationSender.Send` returns `ErrNotificationUnavailable` for each attempt, **then** the job stops, `last_error` is set, and the in-app notification still exists.
15. **Given** an invalid shoutrrr URL, **when** saved, **then** `422` and nothing is stored.
16. **Given** a stored URL, **when** listed by its owner, **then** the token part is masked; another user gets `404`.
17. **Given** history rows older than 90 days, **when** the prune job runs, **then** they're deleted and newer rows remain.
18. **Given** `RequestCreated` for request R, **then** one `REQUEST_PENDING` attention item opens and `AttentionChanged{Open: true, Count: n+1}` is published; **when** `RequestApproved` for R arrives, **then** it clears with `AttentionChanged{Open: false}`.
19. **Given** two `AgentOffline` events for agent A, **then** one `AGENT_OFFLINE` item exists; `AgentOnline` clears it.
20. **Given** `transcode.JobFailed{Final: false}`, **then** no notification and no attention item; with `Final: true`, both.
21. **Given** a running transcode, **when** `JobFailed{Final: false}` arrives, **then** the transcode step is `QUEUED` and the row leaves "Live now"; the next attempt's `JobStarted` sets `RUNNING` again.
22. **Given** a season pack D downloading two episodes and a fallback grab covering the first, **when** `ReleaseRejected{Download: D, Next: fallback}` arrives, **then** the first episode keeps downloading the fallback and the second has no download, with detail "Rejected: <reason>".
23. **Given** a row downloading a download that left qBittorrent, or running a job back in `QUEUED`, **when** the pipeline repair runs, **then** the download is cleared or the transcode step is `QUEUED`; later events still apply.
24. **Given** open `AGENT_OFFLINE` and `REQUEST_PENDING` items, **when** an admin clears attention, **then** both close with `AttentionChanged{Open: false, Count: 0}`; a later `AgentOnline` changes nothing and a later `AgentOffline` opens a new item. A requester gets `403`.
25. **Queries:**
    - Timeline and history are newest first.
    - An unknown title gives an empty list, no error.
    - `limit` is capped at 200.
    - The pipeline orders episodes by season, then number.
