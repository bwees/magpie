# Architecture

Magpie is one self-hosted server that finds, downloads, imports, subtitles and transcodes movies and TV for a Jellyfin library. It replaces Sonarr, Radarr, Bazarr, Seerr and Tdarr. qBittorrent and Prowlarr stay external. GPU work runs on separate agent containers.

The areas of the product and their events are in [00-context-map.md](00-context-map.md). This file describes the parts that all areas use.

## Stack

| Part | Choice |
|---|---|
| Server | Go with [gusset](https://github.com/bwees/gusset): dependency injection, HTTP with OpenAPI, events, jobs, live events, sessions, configuration |
| Database | SQLite through [ncruces/go-sqlite3](https://github.com/ncruces/go-sqlite3) (no cgo), with [ant](https://github.com/skudra-go/ant) for models, queries and migrations |
| Jobs | [River](https://riverqueue.com) through gusset, on the same SQLite file |
| Web | SvelteKit SPA (`adapter-static`), shadcn-svelte, Tailwind |
| API client | oazapfts client generated from the OpenAPI document, Socket.IO client for live events |
| Tools | mise for tool versions and tasks; goreleaser for images |
| Licence | GPL-3.0 ([ticket 21](../../.scratch/v1-spec/issues/21-licence.md)). Permits the port of Sonarr/Radarr parser and decision code |

## Layers

[ADR 0002](../adr/0002-flat-layers.md) has the reasons. Each layer is one package, and a file name starts with its area, such as `library_scan.go`.

```
server/
  main.go                      starts the application, applies a staged restore, restarts after a restore
  internal/
    app/                       the list of all constructors and the rules between the layers
    controllers/               HTTP routes, the live events, the agent socket
    middleware/                sign-in and the setup gate
    workflows/                 work that needs more than one service: the Sonarr/Radarr import, the transcode loop
    services/                  the rules of Magpie, and the handlers of events, jobs and schedules
    providers/                 state and checks that many parts share: health, agent hub, search registry, file access
    repositories/              the queries
    clients/                   interfaces to outside systems; one package below it for each system
      fakes/                   a fake for each interface
    database/                  the connections, backups, `models/`, `migrations/`, `legacy/`
    settings/                  the settings store and the connection settings
    dtos/ events/ domain/      the data types: API, events, and values that all layers use
    arrimport/                 the plan of the Sonarr/Radarr import
    agentproto/                the protocol types that the server and the agent share
    config/                    the environment variables
    utils/                     pure code: release-name parser, decision engine, SRT
    apptest/ seeds/ tests/     test help, test data, and the tests of each area
  agent/                       the transcode agent (separate image)
  tools/schema/                writes a migration from the models
web/                           SvelteKit SPA
```

- `rules` in `internal/app` says which layers a layer can use. gusset checks the rules at each start.
- A service never calls a different service. `services.Base` gives each service the repositories, the events, the jobs, the clock and the settings.
- An interface exists only for an outside system. The files in `internal/clients` declare them, and `internal/app` connects the real clients.

## HTTP

- All routes are below `/api/<area>/…`. Each route has a stable operation ID, which becomes the name of the client function.
- `mise run openapi` writes `server/openapi.json` and `web/src/lib/sdk/client.ts`. CI fails if they are not current. The document also has the schema `LiveEvents` with the data of each live event.
- **Access:** each route says who can use it: everybody, a signed-in user, or an admin. The sign-in middleware finds the user from the session cookie or the header `X-Api-Key`. Sessions are in [identity › Behaviour](contexts/identity.md#behaviour).
- **Agents:** the socket `/api/transcode/agents/ws` and the byte routes below `/api/transcode/agents/jobs` check the agent secret, not a session.
- **Setup gate:** until an admin exists, each `/api` route except `identity/setup/admin`, `openapi.json`, `v1/settings/public` and the agent routes answers `409` with the code `setup_required`.
- **Seerr:** the routes below `/api/v1` answer apps with Seerr support. They have their own cookie and errors, and are not in the OpenAPI document ([13-seerr-api.md](13-seerr-api.md)).
- **Health:** `/livez` answers while the process runs. `/readyz` answers when the server is ready. They need no sign-in.
- **Errors:** problem JSON (RFC 9457) with `status`, `title`, `code`, `detail`, `requestId` and, for a wrong input, `errors` for each field. A client compares the `code`, such as `title_not_found`.

| Status | Use |
|---|---|
| 400 | The body is not valid JSON (`invalid_json`) |
| 401, 403, 404 | Not signed in, not permitted, does not exist or not visible |
| 409 | The current state does not permit it |
| 410 | It expired |
| 422 | The input is wrong. The general code is `invalid`; an area can have its own code |
| 429 | Too many attempts, or a quota is empty |
| 503 | An outside system does not answer or refuses Magpie |

- **Proxy:** `MAGPIE_TRUSTED_PROXIES` has the addresses of a reverse proxy. Without it, the server ignores the `X-Forwarded-*` headers: the cookie is not `Secure`, and all users have one address for the sign-in limit.

## Database

[Ticket 20](../../.scratch/v1-spec/issues/20-postgres-in-v1.md), research [19](../../.scratch/v1-spec/research/19-sqlite-and-postgres.md).

- One SQLite file, `magpie.db`, in the data dir. WAL mode, `synchronous=NORMAL`, `foreign_keys=ON`. The data dir must be on a local disk, because WAL does not work over NFS or SMB. The server does not start on a network filesystem.
- **Writer:** one connection with `_txlock=immediate`. All writes go through `db.Write(ctx, fn)`, a `gusset.Tx`. A `Write` inside a `Write` joins it. River uses the same connection.
- **Readers:** a read-only pool of `GOMAXPROCS*2` connections. `db.Tables(ctx)` returns the tables in the transaction of `ctx`, or on this pool. Do not hold a read during a network call.
- **Tables:** `internal/database/models` has one struct for each table. A table name starts with its area, such as `catalog_titles`. The exceptions are `issues` and `issue_comments` of Requests. River adds its own tables.
- **Migrations:** to change the schema, change the models and run `mise run schema <name>`. This writes a migration into `internal/database/migrations/versions`. The server applies the new ones at the start, after a backup.
- **Newer database:** the server does not start if the database has a migration that this version does not know.
- **Older database:** `internal/database/legacy` moves a database of the goose versions to the first ant migration, one time, after a backup. The next version of Magpie does not have this code, so an older database must start this version one time.
- **Settings:** `platform_settings` has `key`, `value` (JSON) and `updated_at`. A key starts with its owner, such as `acquisition.schedules`. A missing key reads as its default.
- **Data in memory:** search results and progress are not stored.

## Background work

[Ticket 24](../../.scratch/v1-spec/issues/24-scheduling.md). Each service names its handlers in `RegisterHandlers`.

- A **job** is a struct, such as `services.ImportDownload`. `Enqueue` in a transaction adds it only if the transaction commits. Each handler has its number of attempts and a time limit. The wait after attempt *n* is about *n*⁴ seconds.
- A job that fails its last attempt stays in the database, and the log has the error.
- A `Unique` job is dropped while an equal one waits.
- A **schedule** that was due while the server was off runs one time at the start. `h.Every` also runs at each start.
- Handlers share 10 workers. Slow work, such as an import or a scan, has its own limit.

| Schedule | Area | Default |
|---|---|---|
| qBittorrent poll | Acquisition | 2 s with active downloads, 15 s idle |
| Pending (delay) releases | Acquisition | 1 min |
| Seeding goals | Acquisition | 5 min |
| RSS sync, one job for each indexer | Acquisition | 15 min |
| Prowlarr indexer list | Acquisition | 1 h, at the start and on demand |
| Missing sweep | Acquisition | daily; its searches start 4 s apart |
| Cutoff-unmet sweep | Acquisition | weekly; its searches start 4 s apart |
| TRaSH sync | Acquisition | daily and on demand |
| TMDB refresh | Catalog | continuing series daily; ended series and movies weekly |
| Release clock (`WantedReleased`) | Catalog | hourly |
| Subtitle sweep and upgrades | Subtitles | 6 h |
| Jellyfin watch history | Library | 6 h and on demand |
| Jellyfin owner tags | Requests | daily and at the start |
| Prune of history and notifications | Activity | daily |
| Health checks | Platform | 1 min and at the start |
| Database backup | Platform | daily 03:00 |

[12-settings.md](12-settings.md) has the ones that a user can change. The transcode loop is a long task, not a schedule: it looks for silent agents and offers jobs every 5 s and after each change ([transcode › Scheduler](contexts/transcode.md#scheduler)).

## Live events

[Ticket 12](../../.scratch/v1-spec/issues/12-progressive-search-ux.md). One [Socket.IO](https://socket.io) connection for each browser tab at `/api/live`, with the session cookie. The code is in `internal/controllers/live.go` and `live_rooms.go`.

- **Events:** a live event has the name of its event, such as `acquisition.DownloadProgressed`, and its struct as the data. It leaves after the commit of its transaction. `live.go` has the list of the events that leave.
- **Reconnect:** the server replays nothing. After each connect, the client sends `watch` and then loads its views again through REST. The server closes the connection of a client that is too slow, and the client connects again.
- **`watch`:** the client sends `{searches: [{search, title}]}`, at most 10. The server answers after it changed the rooms of the connection:
  - For a requester, it adds the titles that they requested, or all requested titles with `ViewOthersRequests`. The client sends `watch` again when the requests of the user change.
  - For a search, it adds the results of this search, if the user can manage the files of its title.
- **Rooms:** each connection is in the room of its user and the room of its session. Admins are also in `admins`, and users with `ViewOthersRequests` in `requests`.

| Event | Who gets it |
|---|---|
| Personal (`activity.NotificationCreated`) | Only the user that it names |
| `acquisition.SearchResultsReceived`, `SearchCompleted` | The connections that watch the search |
| An event that names a user | Admins and this user. An event of a request also goes to the users with `ViewOthersRequests` |
| Each other event | Admins, and the users who watch its title if it has one |

- **Changed rights:** a change of the role, the permissions or the disabled flag closes the connections of the user. The end of a session closes the connections of that session. gusset also checks the sign-in of each open connection every 5 minutes.
- **Actions:** the client changes data only through REST.
- **Reverse proxy:** it must permit WebSocket on `/api/live` and `/api/transcode/agents/ws`.

## External systems

| System | Version / auth | Used by | Notes |
|---|---|---|---|
| qBittorrent | ≥ 5.2, API key | Acquisition | No push; poll `sync/maindata`. `stopCondition=MetadataReceived` / `fetchMetadata` for blocked-file checks |
| Prowlarr | API key | Acquisition | `/api/v1/indexer` list; per-indexer Torznab `/{id}/api`. Never the aggregate search |
| Jellyfin | 12.x; header `Authorization: MediaBrowser Token="…"` only (`X-Emby-Token` and `api_key` are disabled in 12) | Identity (login), Library (refresh, watch history), Requests (owner tags) | `/QuickConnect/Initiate` is POST-only in 12 |
| TMDB | User-supplied key (setup wizard) | Catalog | Non-commercial terms, attribution on About page, cache ≤ 6 months |
| OpenSubtitles.com | Magpie app key shipped in the binary + each install's user login | Subtitles | 20 downloads/day free, 1000 VIP; 5 req/s per IP |
| TRaSH Guides | Public JSON | Acquisition | Daily sync |

The clients in `internal/clients/<system>` are the only code that speaks these protocols. Their tests run against recorded answers in `testdata`.

- **Connection settings** belong to the platform: the TMDB key, qBittorrent, Prowlarr, Jellyfin and the OpenSubtitles login are in `platform_settings` below `platform.connections.*`. No area stores credentials.
- **Connections API** (admin): `GET/PUT /api/platform/connections`, and `POST /api/platform/connections/{service}/probe` to test values without a save (`tmdb`, `qbittorrent`, `prowlarr`, `jellyfin`, `opensubtitles`). Secrets come back as a fixed mask; sending the mask back keeps the stored secret. PUT changes only the services in the body and queues a health check for each in the same transaction. URLs must be absolute http(s); the qBittorrent category matches `[a-z0-9-]`.
- **Health:** `providers.HealthChecker` probes each connection every minute, at the start and after a change of its settings. It publishes `platform.ServiceHealthChanged{Service, Healthy, Error}` when the state flips.
  - Each client package has a small probe in `health.go`. A probe without a URL or credentials means `NOT_CONFIGURED`.
  - Statuses: `UNKNOWN`, `HEALTHY`, `UNHEALTHY`, `NOT_CONFIGURED`. The last status of each service is stored in `platform.health`, so a flip is found across restarts.
  - Flip rule: a service counts as healthy until a probe fails. The first failure publishes `Healthy=false`; the first success after a failure publishes `Healthy=true`; `NOT_CONFIGURED` never publishes.
  - The OpenSubtitles probe logs in once and reuses the token (`GET /infos/user`), and logs in again only on `401`. The app key is set at build time (`-X magpie/internal/clients/opensubtitles.AppKey=…`).

## Tests

- `internal/tests/<area>` tests one area through `apptest`: the real services, routes and repositories on a real database in a temporary folder, with fakes only for the outside systems.
- `internal/tests/flows` starts the complete application and checks the [key flows](00-context-map.md#key-flows).
- Each fake in `internal/clients/fakes` embeds `scripted.Script`, so a test can make a method slow or let it fail.
- The test seeds in the files of `contexts/` are the behaviours to test, in given/when/then form.

## Packaging and deployment

[Ticket 26](../../.scratch/v1-spec/issues/26-packaging.md).

- goreleaser builds both images (`.goreleaser.yaml`): `mise run release` in CI after release-please creates a release (merging its release PR on `main` tags the version; GoReleaser adds the binaries and images to that release), `mise run release:snapshot` locally (loads `latest-<arch>` tags, no push). The OpenSubtitles app key comes from `OPENSUBTITLES_APP_KEY` at build time.
- **Server image** (`ghcr.io/bwees/magpie`, amd64 + arm64, `Dockerfile`):
  - Go binary, SPA build, Alpine ffmpeg/ffprobe.
  - Never transcodes.
  - Container health check: `GET /readyz`.
- **Agent image** (`ghcr.io/bwees/magpie-agent`, amd64, `Dockerfile.agent`):
  - jellyfin-ffmpeg (pinned `.deb`, checksum-verified) with `ffmpeg` and `ffprobe` on `PATH`. It has no libvmaf, so sampled VMAF reports nil.
  - `whisper-cli` and `parakeet-cli` on `PATH`, built from a pinned whisper.cpp tag with the Vulkan backend. It uses jellyfin-ffmpeg's Mesa drivers for Intel/AMD (`VK_ADD_DRIVER_FILES`) and the Container Toolkit's driver for NVIDIA.
  - One tag covers NVIDIA (Container Toolkit; the image sets `NVIDIA_DRIVER_CAPABILITIES=compute,video,utility,graphics`: `video` for NVENC/NVDEC, `graphics` for Vulkan), Intel and AMD (`/dev/dri` plus the host `render` GID).
  - Linux only in v1.
- **Example compose** (`deploy/compose.yaml`): server, one agent, qBittorrent ≥ 5.2, Prowlarr. Downloads and library share one host dir mounted at `/media` in Magpie and qBittorrent, so imports hardlink.
- **Smoke test** (`mise run smoke`, CI `smoke` workflow): `deploy/compose.smoke.yaml` runs the snapshot server image and an agent with `MAGPIE_AGENT_CPU=true`; `internal/tests/smoke` (build tag `smoke`) checks health, completes setup and waits for the agent to come online with a passing CPU HEVC encode.
- **Env bootstrap only:**

| Var | Purpose |
|---|---|
| `MAGPIE_PORT` | HTTP port (default 3000) |
| `MAGPIE_DATA_DIR` | SQLite, backups, image cache (local disk) |
| `MAGPIE_BASE_URL` | Public URL for links |
| `MAGPIE_TRUSTED_PROXIES` | Address range of a reverse proxy |
| `MAGPIE_AGENT_SECRET` | Shared secret agents present. Required: the server refuses to start without it |

- **First-run setup wizard** (admin only, until complete):
  1. Local admin.
  2. TMDB key.
  3. qBittorrent.
  4. Prowlarr.
  5. Jellyfin.
  6. Library root folders.
  7. Quality presets.
  8. Wanted languages.
  9. OpenSubtitles login.
  10. Transcode target.
  11. Optional Sonarr/Radarr import.
- **Backups:** daily `VACUUM INTO data/backups/magpie-<date>.db`, keeping 7, plus one before every migration. "Back up now" (`POST /api/platform/backups`, admin) writes a `MANUAL` snapshot (`magpie-manual-<timestamp>.db`, newest 7 kept). Restore from Settings → Backups; the server restarts.
- **Upgrades:** migrations run at startup after a `PRE_MIGRATION` backup. If a migration fails, the server does not start and the backup stays.

## Visual style

- Dark mode only (`class="dark"` on `<html>`, `color-scheme: dark`).
- Grayscale surfaces with teal as the only accent: `--primary: oklch(0.76 0.12 195)`.
- Tokens live in `web/src/routes/app.css`, taken from the prototype `.scratch/v1-spec/prototypes/ui/src/routes/app.css`.
