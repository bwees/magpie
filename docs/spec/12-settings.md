# Settings catalogue

Every setting: owner, default, validation, and where it appears. Owners follow [00-context-map.md](00-context-map.md): only the owner stores and validates a setting. The values are in `platform_settings`. The sections below have the names and the order of the Settings pages. "Platform" means the connections, the backups and the environment, not an area of the product.

All defaults below are confirmed (decided in the wayfinding tickets or confirmed by the user during spec assembly, [ticket 29](../../.scratch/v1-spec/issues/29-assemble-spec.md)).

## Environment (bootstrap only)

Set on the container. Everything else lives in SQLite and is edited in the UI ([ticket 26](../../.scratch/v1-spec/issues/26-packaging.md)).

| Variable | Image | Default | Validation | Use |
|---|---|---|---|---|
| `MAGPIE_PORT` | server | `3000` | 1–65535 | HTTP listen port |
| `MAGPIE_DATA_DIR` | server | `/data` | writable dir | SQLite DB, backups, image cache |
| `MAGPIE_BASE_URL` | server | none | absolute http(s) URL | Links in notifications |
| `MAGPIE_TRUSTED_PROXIES` | server | none | address ranges, such as `172.18.0.0/16` | The reverse proxies whose `X-Forwarded-*` headers count |
| `MAGPIE_SESSION_IDLE`, `MAGPIE_SESSION_LONGEST` | server | `2160h` (90 days), `9600h` (400 days) | ≥ 1 min | The end of a session without use, and of each session |
| `MAGPIE_AGENT_SECRET` | server | none (required; the server refuses to start without it) | ≥ 32 chars | Shared secret agents present ([ticket 14](../../.scratch/v1-spec/issues/14-agent-protocol.md)). Env-only; rotate by changing it and restarting. |
| `MAGPIE_URL` | agent | none (required) | absolute URL | Server to dial |
| `MAGPIE_AGENT_SECRET` | agent | none (required) | must equal the server secret | Agent auth |
| `MAGPIE_AGENT_NAME` | agent | hostname | `[a-z0-9-]` | Name shown in the UI. The stable agent ID is a ULID the agent creates on first start in `<scratch>/.magpie-agent-id`. |
| `MAGPIE_SCRATCH_DIR` | agent | `/scratch` | writable dir | Source/output scratch space and the agent ID; mount it as a volume. Each job's scratch is `jobs/<job>/` (`job.json`, `source`, `output.mkv`); scratch that survives a restart is offered back as a `ResumableJob` and deleted after 10 minutes if no offer resumes it. |
| `MAGPIE_AGENT_CPU` | agent | `false` | `true` \| `false` | Offers the software encoders (libx265, libsvtav1) as device `cpu` with vendor `CPU`, for testing without a GPU. |

## Account

Owner: **Identity**. Visible to every user.

| Setting | Default | Validation |
|---|---|---|
| Show only my titles | off | `PUT /api/identity/me/preferences`; saves on change |
| Local admin password (the local admin only) | set in the first-run wizard | ≥ 12 chars |

## Notifications

Owner: **Activity**. Per user, visible to every user ([ticket 25](../../.scratch/v1-spec/issues/25-notifications-activity.md)).

| Setting | Default | Validation |
|---|---|---|
| Notification URLs (label + shoutrrr URL) | none | at most 10 per user; URL parses with shoutrrr, schemes `discord`, `gotify`, `ntfy`, `pushover`, `slack`, `smtp`, `telegram`; Send test |
| Events per URL | none ticked | event must be in the user's role-scoped list |
| In-app notifications | always on | |
| Global activity retention | 90 days | 7–365 (admin only) |

Role-scoped event lists:
- **Requester:** their request approved/declined, available, issue reply/resolved.
- **Admin:** also request pending approval, issue reported, failures (import, transcode, service unreachable, agent offline), grab, import, transcode, blocked-file rejection.

## Automatic search

Owner: **Acquisition**. The three intervals are `GET · PUT /api/acquisition/schedules`. The two waits are in `GET · PUT /api/acquisition/settings`, with the Quality settings.

| Setting | Default | Validation |
|---|---|---|
| Search when a title is added | on | `GET · PUT /api/acquisition/search-options`; saves on change. Requested and manually added titles only. |
| Check for new releases every (RSS sync per indexer) | 15 min | 10–120 min |
| Search for missing titles every (missing backlog sweep) | 1 day, spread | 1–7 days |
| Search for upgrades every (cutoff-unmet sweep) | 7 days, spread | 1–30 days |
| Wait for a better release (default delay profile) | 0 min | 0–1440. Bypassed when the release meets the cutoff or reaches the profile's maximum attainable CF score. |
| Wait for slow indexers (search settle window) | 30 s | 5–120 s |

## Indexers

Owner: **Acquisition**. The list is read-only from Prowlarr ([ticket 22](../../.scratch/v1-spec/issues/22-indexer-engine.md)); FlareSolverr is set up in Prowlarr.

| Setting | Default | Validation |
|---|---|---|
| Per-indexer priority | 25 | 1–50 (lower is preferred) |
| Per-indexer minimum seeders | 1 | 0–100 |
| Per-indexer after-download override | Use global | `USE_GLOBAL` \| `SEED_UNTIL_GOALS` \| `DONT_SEED` |
| Per-indexer seeding goal | use global: ratio 2.0 or 14 days, whichever first | ratio 0–100, days 0–365; empty = global |
| Maximum release size | off | bytes in `acquisition.maximumSize`, 0 = off; no UI yet |
| Search timeout per indexer | 60 s | 10–120 s |
| Result cache | 30 min | 0–120 min (0 = off; a search's own results still stay 30 min) |
| Indexer list sync | 1 h | 15 min–24 h |

The per-indexer rows live on each indexer (`PUT /api/acquisition/indexers/{id}`); the last three are one setting, `acquisition.indexers` (`GET/PUT /api/acquisition/indexer-options`).

## Quality

Owner: **Acquisition**. Decided in [ticket 10](../../.scratch/v1-spec/issues/10-quality-model.md).

| Setting | Default | Validation |
|---|---|---|
| Quality profiles | first-run presets `720p`, `1080p`, `2160p` (resolution-only: one group with every source at that resolution, which is also the cutoff; source preference from TRaSH CF scores) | name unique; cutoff must be an allowed quality; one shared pool for movies and TV |
| Default profile for new requests | `1080p` | must exist |
| Profile sizes (MB/min min/preferred/max per quality) | presets: the lowest TRaSH minimum of the group (720p 10, 1080p 12.5, 2160p 25), preferred 1999, max 2000 | 0 ≤ min ≤ preferred ≤ max |
| Profile scores: min CF score, cutoff CF score, upgrade-until | from preset | integers |
| Custom formats (Advanced) | TRaSH-linked set | regexes compile with `regexp2`, 100 ms match timeout |
| "Block term" quick action | none | creates a CF scored −10000 |
| Upgrades | on | when off, no automatic grab replaces a library file and the cutoff-unmet sweep skips the title, unless the Title has `allowUpgrades` (title page → Always upgrade). REGRAB and interactive grabs still replace files. |
| TRaSH Guides sync | on, daily; **Sync now** queues one | user score overrides kept across syncs; the first-run quality step starts the first sync |
| Movie availability rule | search only after TMDB digital/physical release date; with neither, theatrical + 90 days | fixed rule, owner Catalog ([ticket 31](../../.scratch/v1-spec/issues/31-import-wizard-and-model-gaps.md)) |

## Downloads

Owner: **Acquisition**. Decided in [ticket 11](../../.scratch/v1-spec/issues/11-blocked-file-policy.md). The first five rows and the after-download mode are `GET · PUT /api/acquisition/download-options`; patterns, the switch and the mode save on change, the timeouts and the seeding goal with Save.

| Setting | Default | Validation |
|---|---|---|
| Reject releases with blocked files | on | |
| Blocked file patterns | `*.exe *.msi *.bat *.cmd *.com *.scr *.lnk *.ps1 *.vbs *.js *.jar *.apk *.dmg *.iso *.rar *.r[0-9][0-9] *.zip *.7z` | glob or `regex:` prefix; regex must compile |
| Magnet metadata timeout | 5 min (then temporary blocklist for 24 h), counted while qBittorrent fetches, not while it queues the torrent | 1–60 min |
| Stalled download limit | 6 h (then `DownloadFailed`, temporary blocklist for 24 h, grab next), counted while qBittorrent fetches; survives a restart | 30 min–72 h |
| Global seeding goal | ratio 2.0 or 14 days, whichever first (`acquisition.seedingGoal`) | ratio 0–100, days 0–365 |

## Library

Owner: **Library** unless noted.

| Setting | Default | Validation |
|---|---|---|
| Root folders (Movies, TV) | set in the wizard | must exist, be writable, and be visible to Jellyfin |
| After download (seeding mode) | Seed until goals | `SEED_UNTIL_GOALS` \| `DONT_SEED`. Owner: Acquisition (`acquisition.seedingMode`, in `GET · PUT /api/acquisition/download-options`; also shown under Downloads); Library receives it in `DownloadCompleted.SeedingMode`. |
| Hardlink check | automatic | Shows the result per root folder against qBittorrent's save path for Magpie's category. Copy fallback when downloads and library are on different filesystems. |
| Naming | fixed Jellyfin convention | read-only: `Movies/Title (Year) [tmdbid-N]/Title (Year).mkv`, `TV/Show (Year) [tmdbid-N]/Season 01/Show S01E02.mkv` |
| Scan existing library | action | match by `[tmdbid-N]`, else fuzzy title+year → review. `POST /api/library/scan`; status and counts from `GET /api/library/scan`; review queue from Catalog's `/api/catalog/scan-review` |
| Import from Sonarr/Radarr | action | See [11-migration.md](11-migration.md) |
| Rename matched folders on scan | off | `library.scan.options` `{renameMatched}`, `PUT /api/library/scan/options` |

## Languages & subtitles

Owner: **Subtitles**, except where noted. Decided in [ticket 16](../../.scratch/v1-spec/issues/16-subtitle-design.md).

| Setting | Default | Validation |
|---|---|---|
| Wanted languages (ordered, with Forced / HI-ok flags) | English | Owner: **Catalog**. ≥ 1 language, ISO 639-1. Subtitles and Transcode both read it; Acquisition reads it for release languages. |
| OpenSubtitles login | none | Connection setting (see Connections). Shows today's quota (20 free / 1000 VIP). |
| Generate with Whisper when nothing is found | off | original language only; the admin turns it on once an agent passes `WHISPER_VULKAN` |
| Whisper model | `large-v3-turbo` | `large-v3-turbo` \| `large-v3` \| `medium` \| `small`; only for languages [Parakeet](contexts/transcode.md#agent-side-job-run) doesn't know |
| Auto-sync downloaded subtitles | on | never applied to Whisper output |
| Upgrade window | 7 days | 0–30 days |
| Minimum score | episodes 90%, movies 70% | 50–100 |

## Transcoding

Owner: **Transcode**. Decided in [ticket 13](../../.scratch/v1-spec/issues/13-transcode-policy.md).

| Setting | Default | Validation |
|---|---|---|
| Enabled | on | off holds queued transcodes and queues nothing new; turning it back on re-scans the backlog |
| Target | HEVC 10-bit | `HEVC_10` \| `AV1_10`. AV1 runs only on agents that passed an AV1 test. Container is always MKV. |
| Quality preset | High | Archive \| High \| Balanced \| Small |
| Per-encoder overrides (Advanced) | none | per encoder: its quality value (`cq`, `global_quality` or `crf`) in that encoder's range, shown with the calibrated value as placeholder |
| Max bitrate per resolution | 2160p 25, 1080p 10, 720p 5, SD 2 Mbps | 1–200 Mbps |
| Skip: already target codec and under cap | on | |
| Skip: source bitrate already low | on, below 50% of its resolution cap | 10–100% of cap |
| Skip: result not smaller by | 15% | 0–90% |
| Failed job retries | 3 attempts, backoff 1 / 5 / 30 min, different agent preferred | fixed |
| Skip Dolby Vision / HDR10+ | on (fixed in v1) | read-only |
| Backlog | action: Re-scan library; shows queued backlog jobs, files not transcoded yet and skips per reason | a policy change re-scans on its own |

## Agents

Owner: **Transcode**. Decided in [ticket 14](../../.scratch/v1-spec/issues/14-agent-protocol.md).

| Setting | Default | Validation |
|---|---|---|
| Shared secret | from `MAGPIE_AGENT_SECRET` | shown masked with Copy; no rotate button. Rotating it means changing env and restarting. |
| Agent scratch requirement | ≥ 2.2 × source size (direct read ≈ 1.2 ×) | fixed |
| Concurrent transfers (server-wide) | 2 | 1–16 |
| Default jobs per GPU | 1 | 1–4 |
| Per agent: slots | 1 per GPU | 0 (drain) – 8 |
| Per agent: transfer mode | Download first | `DOWNLOAD_FIRST` \| `DIRECT_READ` |
| Heartbeat / lease | 10 s / 60 s | fixed |

Per-agent settings are edited on Activity → Agents.

## Connections

Owner: **Platform** (`platform.connections.*`). Each service has one connection, which all areas use. No area stores credentials. Each card has a status badge (live from `platform.ServiceHealthChanged`) and **Test**.

| Setting | Default | Validation / Test result |
|---|---|---|
| TMDB API key | none (required) | Test: key valid. The user supplies the key; none is bundled ([ticket 09](../../.scratch/v1-spec/issues/09-choose-metadata-source.md)). |
| qBittorrent URL, API key | none (required) | Test: version ≥ 5.2 ([ticket 18](../../.scratch/v1-spec/issues/18-import-and-library.md)), category `magpie` created |
| qBittorrent category | `magpie` | `[a-z0-9-]` |
| qBittorrent download path / same path in Magpie | none (paths match) | both or neither. The import rewrites qBittorrent's `content_path` from the first prefix to the second, whole folders only. |
| Prowlarr URL, API key | none (required) | Test: lists indexers |
| Jellyfin URL, API key | none (required) | Test: version ≥ 12, libraries listed. Auth header `Authorization: MediaBrowser Token=…` only. |
| OpenSubtitles app key | bundled with Magpie | not user-editable ([ticket 16](../../.scratch/v1-spec/issues/16-subtitle-design.md)) |
| OpenSubtitles username / password | none | Test login. |

## Users

Owner: **Identity**. Decided in [ticket 15](../../.scratch/v1-spec/issues/15-users-and-auth.md).

| Setting | Default | Validation |
|---|---|---|
| Role per user | Requester | `ADMIN` \| `REQUESTER`; at least one admin must remain |
| Auto-approve movies / TV per user | off | |
| View others' requests per user | off | |
| Report issues per user | on | |
| Default permissions for new Jellyfin users | Requester, auto-approve off | |
| Allow Jellyfin sign-in | on | the local admin is always available |

## API keys

Owner: **Identity**. An admin creates and deletes keys. A key has the rights of the admin who created it.

## Backups

Owner: **Platform**.

| Setting | Default | Validation |
|---|---|---|
| Daily snapshot | on, 03:00, keep 7; no UI yet | keep 1–90 |
| Back up now / Restore | action | restore only from `data/backups` |

## Schedules

All from [ticket 24](../../.scratch/v1-spec/issues/24-scheduling.md). Each row is owned by the area that runs the loop, and is edited on the page of that area. The searches of the sweeps are queued 4 s apart.

| Loop | Owner | Default | Bounds |
|---|---|---|---|
| RSS sync per indexer | Acquisition | 15 min | 10–120 min |
| qBittorrent poll | Acquisition | 2 s active / 15 s idle | 1–10 s / 5–60 s |
| Pending (delay) queue check | Acquisition | 1 min | fixed |
| Seeding goal check | Acquisition | 5 min | 1–60 min |
| Missing backlog sweep | Acquisition | daily, spread | 1–7 days |
| Cutoff-unmet sweep | Acquisition | weekly, spread | 1–30 days |
| Prowlarr indexer list refresh | Acquisition | 1 h | 15 min–24 h |
| TRaSH sync | Acquisition | daily | daily, or off (the TRaSH Guides sync switch under Quality); a weekly option isn't built yet |
| TMDB refresh | Catalog | continuing series daily; ended series and movies weekly; images < 5 months | images must stay < 6 months (TMDB terms) |
| Subtitle upgrade check | Subtitles | 6 h | 1–24 h (edited under Settings → Languages & subtitles; the same sweep retries missing languages) |

## Per-title settings (title page → Settings tab)

| Setting | Owner | Default |
|---|---|---|
| Quality profile | Catalog (stores the `ProfileID`; profiles are owned by Acquisition) | profile from the request or add dialog |
| Episode order (TMDB episode group) | Catalog | aired order |
| Monitored (title / season / episode) | Catalog | on |
| Exclude from transcoding | Transcode (keyed by `TitleID`) | off |
| Subtitle language override | Catalog (keyed by `TitleID`; publishes `LanguagesChanged`) | use global |
