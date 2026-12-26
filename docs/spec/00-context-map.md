# Context map

The areas of the product, what each one owns, and the events between them. Glossary: [CONTEXT.md](../../CONTEXT.md).

A context is an area of the product, not a package. The code is in flat layers, and a file name starts with its area ([ADR 0002](../adr/0002-flat-layers.md), [01-architecture.md](01-architecture.md#layers)).

## Contexts

| Context | Responsible for | Owns (only it writes) | Must not |
|---|---|---|---|
| **Identity** | Who the user is and what they may do | Users, roles, per-user toggles, sessions, local admin | Know about titles or requests |
| **Catalog** | What exists and what is wanted | Titles, seasons, episodes (TMDB), external IDs, episode group choice, monitoring, the title's profile assignment, wanted languages (global + per-title), library-scan matching and its review queue, image cache, release dates | Search, download, or touch files |
| **Requests** | Users asking for titles, approval, and issues | Requests, approvals, issues, issue comments | Add titles itself; decide releases |
| **Acquisition** | Finding and downloading the right release | Quality profiles, custom formats, TRaSH sync, indexer settings (read from Prowlarr), searches, release decisions, pending releases, blocklist, downloads in qBittorrent, blocked-file checks, seeding goals, cutoff evaluation | Move files into the library; talk to Jellyfin |
| **Library** | Files on disk and what Jellyfin sees | Media files, imports, naming, hardlink/move, library scan (walking folders), file swaps, Jellyfin availability | Choose releases; decide what a folder is; run GPU work |
| **Subtitles** | Subtitle coverage per media file | Subtitle files, OpenSubtitles session/quota, sync, upgrade window, Whisper requests | Write video files; run agents directly; own the wanted-languages list |
| **Transcode** | GPU work on agents | Agents, jobs (transcode and Whisper), scheduler, leases, transfers, verification, transcode target/policy | Replace library files itself |
| **Activity** | What happened, and telling people | Timeline, global history, pipeline-status projection (stages + chips), attention list, notification URLs and subscriptions, in-app notifications | Change any other context's state |

The platform is not a context. It has the connections to external services and their health checks, the settings store, the backups, and the import from Sonarr and Radarr.

## Rules between the areas

- Only the owner of a table writes to it. An area changes the state of a different area through an event. Only a review finds a break of this rule.
- A service never calls a different service. It publishes an event, or it reads through a repository. Each service can read each repository.
- References between areas are plain ID columns without a foreign key.
- Only a workflow uses more than one service. The import from Sonarr and Radarr is one: it calls the import methods of Catalog, Acquisition, Library and Activity ([11-migration.md](11-migration.md)).
- A download gives Library all that it needs in `DownloadCompleted`. Transcode learns about the cutoff only from `CutoffMet`, and reads the wanted languages from Catalog.

## How events work

The event structs are in `server/internal/events`, one file for each area. `domain.Message` gives each event its name, such as `catalog.TitleAdded`.

- **One transaction:** `Publish` calls each handler immediately, in the transaction of the publisher. The change, the reactions and the events that they publish commit together.
- **Errors:** an error in a handler goes to the publisher and undoes the complete change. No event is stored, delivered later or delivered twice.
- **Slow work:** a handler does not use the network and does not do long disk work. It adds a job in the same transaction. The job starts after the commit, and has attempts with a longer wait after each failure ([01-architecture.md](01-architecture.md#background-work)).
- **Repeated jobs:** a job can run again after a crash. Each job first reads the current state, so a second run changes nothing.
- **Recorded events:** Activity gets each event before the other handlers. It records the events whose `Recorded()` is true. The others, marked *(not recorded)* below, only tell the live views that something moved.
- **Command:** `transcode.RunAgentJob` is an event that asks for work. It is the only one.
- **Live events:** a browser gets most events after the commit, if its user can see them ([01-architecture.md](01-architecture.md#live-events)).

## Event catalog

| Event | Publisher | Key payload | Consumers → reaction |
|---|---|---|---|
| `identity.UserCreated` | Identity | user, role, source | Activity → history (no notification prefs to create: in-app is always on and URLs start empty) |
| `identity.AccessChanged` *(not recorded)* | Identity | user (role, permissions or disabled flag changed) | live connections of the user close, so a new connect uses the new rights |
| `catalog.TitleAdded` | Catalog | title, kind, external IDs, profile, monitored episodes, released, requestedBy, requestID?, origin, scanFolder? | Acquisition → search now if released and origin REQUEST/MANUAL (never for LIBRARY_SCAN/MIGRATION); Requests → link request; Activity → timeline/pipeline |
| `catalog.TitleAddFailed` | Catalog | tmdb, kind, requestID, reason | Requests → request FAILED |
| `catalog.MonitoringChanged` | Catalog | title, episodes ±, movie?, requestID? | Acquisition → search newly monitored; Requests → link/extend request items; Activity |
| `catalog.ProfileChanged` | Catalog | title, from, to | Acquisition → re-check cutoff and upgrades |
| `catalog.LanguagesChanged` | Catalog | title? (nil = global), languages | Subtitles → recompute wanted (Transcode reads the languages when it offers a job, so it needs no handler) |
| `catalog.ScanFolderMatched` | Catalog | folder, title | Library → link files in place |
| `catalog.EpisodesAnnounced` | Catalog | title, episodes | Requests → add items in scope |
| `catalog.WantedReleased` | Catalog | title, episodes (release point reached) | Acquisition → search; Requests → add items |
| `catalog.EpisodesUnreleased` | Catalog | title, episodes (a refresh moved their air dates into the future) | Activity → pipeline rows stop showing a search |
| `catalog.EpisodeGroupChanged` | Catalog | title, old→new numbering | Library → rename/re-link files, `FileRenamed` per moved file |
| `catalog.TitleRemoved` | Catalog | title, deleteFiles | Acquisition → cancel; Library → delete/unlink + `FileDeleted`; Transcode → cancel jobs; Requests → close issues; Activity → drop timeline |
| `requests.RequestCreated` | Requests | request, user, kind, tmdb, scope (pending only) | Activity → admin notification + attention item |
| `requests.RequestApproved` | Requests | request, user, tmdb, kind, scope, seasons, profile, auto | Catalog → add title / monitor seasons; Activity → requester notification, clear attention |
| `requests.RequestDeclined` | Requests | request, user, reason | Activity → notify, clear attention |
| `requests.RequestCancelled` | Requests | request, user (pending request withdrawn by its requester) | Activity → clear attention |
| `requests.RequestLinked` *(not recorded)* | Requests | request, user, title (the Title of an approved request is known) | live view → the requester now watches the title |
| `requests.RequestAvailable` | Requests | request, user, title | Activity → notify |
| `requests.LastOwnerRemoved` | Requests | title, user (the last owner removed the Title from their library) | Catalog → remove the Title, publishing `TitleRemoved{deleteFiles: true}` |
| `requests.IssueReported` | Requests | issue, title, episode?, kind, user | Activity → notify admins, attention item |
| `requests.IssueCommented` | Requests | issue, author, reporter | Activity → notify reporter/admins |
| `requests.IssueActionRequested` | Requests | issue, title, episode?, action `REGRAB` \| `RERUN_SUBTITLES` | Acquisition → find the file, blocklist + search (REGRAB); Subtitles → redo (RERUN_SUBTITLES) |
| `requests.IssueResolved` | Requests | issue, reporter, by | Activity → notify reporter, clear attention |
| `acquisition.SearchStarted` | Acquisition | search, title, episodes, trigger | Activity → timeline/pipeline |
| `acquisition.SearchResultsReceived` *(not recorded)* | Acquisition | search, indexer, status, releases[] | live view → the connections that watch the search |
| `acquisition.SearchCompleted` | Acquisition | search, title, counts, failed indexers, outcome `GRABBED` \| `NOTHING_ACCEPTED` \| `PENDING_DELAY` \| `RELEASES_FOUND` (interactive only) \| `NO_RELEASES` (indexers returned nothing) | Activity |
| `acquisition.ReleaseGrabbed` | Acquisition | download, release, indexer, infoHash, title, episodes, quality, cfScore | Activity |
| `acquisition.ReleaseRejected` | Acquisition | release, infoHash, reason, blockedFile?, download? (nil when rejected before the grab), next? | Activity → timeline; pipeline rows downloading `download` go idle |
| `acquisition.DownloadProgressed` *(not recorded)* | Acquisition | download, state, progress, speed, eta | live view |
| `acquisition.DownloadCompleted` | Acquisition | download, title, episodes, contentPath, files[], releaseName, infoHash, quality, cfScore, seedingMode (published only after the blocked-file backstop passes) | Library → import |
| `acquisition.DownloadFailed` | Acquisition | download, reason | Activity → notify |
| `acquisition.DownloadRemoved` | Acquisition | download, title | Activity → rows still on the download go back to no download |
| `acquisition.CutoffMet` | Acquisition | mediaFile, title, episodes, quality, cfScore, origin | Transcode → evaluate policy and queue (DOWNLOAD origin ahead of LIBRARY_SCAN/MIGRATION) |
| `acquisition.ProfileDeleted` | Acquisition | profile, replacedBy (the default profile at delete time) | Catalog → move the profile's titles to `replacedBy`, publishing `ProfileChanged` for each |
| `library.FileImported` | Library | mediaFile, title, episodes, path, quality, releaseName, osHash, size, mediaInfo, replaces? (informational), download? (nil for scan/migration), sidecars, origin | Acquisition → cutoff check + seeding/remove; Subtitles → find subtitles; Requests → resolve REGRAB issues; Activity |
| `library.ImportFailed` | Library | download, reason, retryable, manual | Acquisition → manual: keep the torrent and its data and wait for the user; otherwise blocklist, try next; Activity → notify |
| `library.ImportRemoved` | Library | download, title, releaseName (the user chose Remove & blocklist on a failed or manual import) | Acquisition → blocklist, delete with data, try next; Activity |
| `library.FileTranscoded` | Library | mediaFile, oldSize, newSize | Acquisition → stop upgrades; Subtitles → re-check embedded tracks; Transcode → job SWAPPED; Activity |
| `library.TranscodeSwapRejected` | Library | job, mediaFile, reason `SOURCE_CHANGED` \| `HASH_MISMATCH` \| `PROBE_FAILED` \| `FILE_GONE`, detail | Transcode → job FAILED / retry; Activity |
| `library.FileDeleted` | Library | mediaFile, title, episodes, path, reason `UPGRADED` \| `REMOVED` \| `TITLE_REMOVED` \| `ROOT_FOLDER_REMOVED` | **Only cleanup signal for a removed file.** Acquisition → drop file score; Catalog → unmonitor on `ROOT_FOLDER_REMOVED`; Subtitles → drop sidecars; Transcode → cancel jobs; Activity |
| `library.FileRenamed` | Library | mediaFile, title, episodes (new numbering), oldPath, newPath, sidecars [{oldPath, newPath}] (published with the new path) | Subtitles → rewrite stored sidecar paths; Activity → timeline |
| `library.FolderFound` | Library | path, kind, parsed title/year, tmdbHint | Catalog → match against TMDB or review queue |
| `library.ItemAvailable` | Library | title, episodes | Requests → mark available; Activity |
| `subtitles.SubtitleAdded` | Subtitles | mediaFile, title, episodes, language, source, synced | Requests → resolve RERUN_SUBTITLES issues; Activity |
| `subtitles.SubtitleMissing` | Subtitles | mediaFile, language, reason | Activity |
| `subtitles.CoverageSettled` | Subtitles | mediaFile, title, satisfied, missing | Activity → Subs chip |
| `transcode.JobQueued` | Transcode | job, kind, mediaFile, title, origin | Activity → Transcode chip |
| `transcode.JobStarted` | Transcode | job, kind, mediaFile, agent, attempt | Activity → Transcode chip |
| `transcode.JobProgressed` *(not recorded)* | Transcode | job, stage, progress | live view |
| `transcode.TranscodeVerified` | Transcode | job, mediaFile, stagedPath, sha256, sourceETag, stats | Library → swap file |
| `transcode.TranscodeSkipped` | Transcode | mediaFile, reason (not worth it, DV, under cap, low bitrate…) | Activity |
| `transcode.JobFailed` | Transcode | job, kind, mediaFile, reason, final, language (Whisper) | Subtitles (Whisper jobs); Activity → notify + attention when final; Transcode chip back to queued when not |
| `transcode.JobCancelled` | Transcode | job, mediaFile, reason (transcode jobs only; a cancelled Whisper job publishes a final `JobFailed`) | Activity → clear the Transcode chip |
| `transcode.WhisperCompleted` | Transcode | job, mediaFile, language, stagedPath | Subtitles → store sidecar |
| `transcode.AgentOnline` / `AgentOffline` | Transcode | agent | Activity → notify / attention on offline, clear on online |
| `activity.NotificationCreated` *(not recorded)* | Activity | notification, user, kind, title, link | live view → that user only |
| `activity.AttentionChanged` *(not recorded)* | Activity | item, kind, ref, open, count | live view (admins) |
| `activity.ProjectionUpdated` *(not recorded)* | Activity | projection `TIMELINE` \| `HISTORY` \| `PIPELINE`, title? | live view → views refetch the timeline, history or stage bar |
| `platform.ServiceHealthChanged` | Platform | service, healthy, error | Activity → notify + attention; Catalog → resume TMDB refresh paused by a `401` |
| `platform.MigrationProgressed` *(not recorded)* | Platform (import job) | phase, step, done, total | live view (admins) → the import wizard's progress bar |

| Command | Sender | Owner → behaviour |
|---|---|---|
| `transcode.RunAgentJob{Kind: WHISPER, MediaFile, Language, Model}` | Subtitles | Transcode → queue a Whisper job; reply with `WhisperCompleted` or `JobFailed`. Struct: [transcode › Command accepted](contexts/transcode.md#command-accepted) |

## Key flows

1. **Request → Available:** `RequestApproved` → Catalog `TitleAdded{REQUEST}` → Acquisition search → `ReleaseGrabbed` → `DownloadCompleted` → Library `FileImported{DOWNLOAD}` + `ItemAvailable` → Requests `RequestAvailable` → Activity notifies. Subtitles, the Acquisition cutoff check and the Jellyfin refresh follow the import.
2. **Blocked file:** Acquisition grab → metadata check fails, or the completion backstop finds a blocked file → `ReleaseRejected` → Acquisition grabs the next cached release or searches. No other context is involved.
3. **Upgrade:** RSS/backlog in Acquisition reads the library file (current quality, transcoded?) → grab → `DownloadCompleted` → `FileImported{Replaces: old}` → `FileDeleted{old, UPGRADED}` → consumers clean up the old file.
4. **Transcode:** `CutoffMet{Origin}` → Transcode `JobQueued` → agent accepts (`JobStarted`) → `TranscodeVerified` → Library re-checks the source ETag and swaps → `FileTranscoded` (or `TranscodeSwapRejected`) → Acquisition stops upgrading.
5. **Whisper:** Subtitles finds no provider match → `RunAgentJob` → `WhisperCompleted` → Subtitles writes the sidecar → `SubtitleAdded` → `CoverageSettled`.
6. **Issue REGRAB:** `IssueActionRequested{title, episode}` → Acquisition finds the file, blocklists its release and searches (allowed even after transcode) → normal flow 3 → `FileImported` → Requests resolves the issue.
7. **Library scan:** Library walks root folders → `FolderFound` → Catalog matches against TMDB (exact `[tmdbid-N]`, else fuzzy; low confidence → review queue) → `TitleAdded{LIBRARY_SCAN}` (new titles only) and `ScanFolderMatched` → Library links files in place → `FileImported{LIBRARY_SCAN}` → Acquisition cutoff check (no immediate search; normal sweeps) → `CutoffMet{LIBRARY_SCAN}` → Transcode queues behind downloads.

The flow tests in `server/internal/tests/flows` start the complete application with fake clients and check these flows.
