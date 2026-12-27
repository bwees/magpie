# Magpie v1 spec

Magpie is a self-hosted app that finds, downloads, organises, subtitles and transcodes movies and TV for a Jellyfin library. It replaces Sonarr, Radarr, Bazarr, Seerr and Tdarr. qBittorrent (downloads) and Prowlarr (indexers) stay as external services. GPU work runs on agent containers spread across machines.

This spec comes out of the wayfinding map at [`.scratch/v1-spec/map.md`](../../.scratch/v1-spec/map.md). Every rule links back to the ticket that decided it.

## How to read it

| File | What it covers |
|---|---|
| [00-context-map.md](00-context-map.md) | The areas of the product and what each one owns, how events work, the **event catalog**, key flows. Read first. |
| [01-architecture.md](01-architecture.md) | Stack, layers, database, jobs and schedules, live events, external systems, tests, packaging |
| [contexts/identity.md](contexts/identity.md) | Users, Jellyfin sign-in, roles |
| [contexts/catalog.md](contexts/catalog.md) | TMDB titles, episodes, episode groups, monitoring |
| [contexts/requests.md](contexts/requests.md) | Requests, approvals, issues |
| [contexts/acquisition.md](contexts/acquisition.md) | Prowlarr search, quality model, decisions, grabs, blocked files, qBittorrent, seeding, cutoff |
| [contexts/library.md](contexts/library.md) | Import, naming, files, library scan, Jellyfin availability |
| [contexts/subtitles.md](contexts/subtitles.md) | Languages, OpenSubtitles, sync, Whisper requests |
| [contexts/transcode.md](contexts/transcode.md) | Transcode policy, agents, agent protocol, verification |
| [contexts/activity.md](contexts/activity.md) | Timeline, history, pipeline status, notifications |
| [10-ux.md](10-ux.md) | Screens, flows, mobile, visual style, which area feeds each block |
| [11-migration.md](11-migration.md) | One-time Sonarr/Radarr import |
| [12-settings.md](12-settings.md) | Every setting, its owner and default |
| [13-seerr-api.md](13-seerr-api.md) | The Seerr API for Jellyfin apps |
| [ADR 0002](../adr/0002-flat-layers.md) | Why the server has flat layers and no package per context |

Each file in `contexts/` describes one area of the product, not a package. The files have the same sections: owns / must not, data model, events published, events consumed, clients, HTTP surface, behaviour, test seeds.

## v1 scope

- Movies and TV; TMDB is the only metadata source.
- Multi-user requests with approval; Jellyfin sign-in plus one local admin.
- Indexers through Prowlarr, queried per indexer so results stream in.
- Torrents through qBittorrent ≥ 5.2; blocked-file rejection before any data downloads.
- Sonarr-compatible quality model (profiles, custom formats, TRaSH sync) shared by movies and TV.
- Import with hardlink or move, fixed Jellyfin naming; a file is available once imported.
- Subtitles in this order: embedded track, then OpenSubtitles, then Whisper on agents. Auto-sync.
- Transcoding to HEVC 10-bit or AV1 on Linux GPU agents (NVIDIA, Intel, AMD). Media moves over the agent connection, with no shared mount.
- In-app and per-user shoutrrr notifications.
- One-time Sonarr/Radarr import.
- Dark-only UI, desktop and mobile.

## Out of scope for v1

Usenet · music, books, audiobooks · anime as first-class (absolute numbering, XEM) · Plex and Emby · agents on the open internet · macOS and Windows agents · splitting one file across agents · Postgres · replacing Prowlarr · release push API (autobrr) · automatic adds from lists (TMDB lists, collections, favourites) · single-episode requests · request quotas · watchlists · OCR of image subtitles · DV/HDR10+ transcoding · scene numbering (XEM).
