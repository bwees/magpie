# Catalog

Knows what exists (from TMDB) and what is wanted: Titles, seasons, episodes, their IDs, release dates, monitoring and wanted languages.

- **Reads:** no other area.
- **Publishes:** `TitleAdded`, `TitleAddFailed`, `MonitoringChanged`, `ProfileChanged`, `LanguagesChanged`, `ScanFolderMatched`, `EpisodesAnnounced`, `WantedReleased`, `EpisodesUnreleased`, `EpisodeGroupChanged`, `TitleRemoved`.
- **Consumes:** `requests.RequestApproved`, `requests.LastOwnerRemoved`, `library.FolderFound`, `acquisition.ProfileDeleted`, `library.FileDeleted` (`ROOT_FOLDER_REMOVED` only), `platform.ServiceHealthChanged` (TMDB healthy → resume refresh).
- **Import from Sonarr/Radarr:** `ImportTitles` ([11-migration.md](../11-migration.md)).

## Owns / Must not

| Owns | Must not |
|---|---|
| Titles (movie, series), seasons, episodes, TMDB metadata | Search indexers, grab releases, or decide quality |
| External IDs: TMDB (source of record), TVDB and IMDb (optional) | Touch files, folders or Jellyfin |
| Episode group choice per series | Validate that a profile exists (it stores the reference only) |
| Monitoring per movie, season and episode | Know about requests beyond the correlation ID it echoes back |
| Profile assignment per Title (opaque `ProfileID`) | Store connection credentials (the TMDB key is a connection setting of the platform) |
| Wanted languages: global ordered list + per-Title override | |
| Library-scan matching and its review queue | |
| Image cache (poster, backdrop, logo) | |
| Release dates and the "released" decision | |
| Settings: metadata language, release region | |

## Data model

| Table | Key columns |
|---|---|
| `catalog_titles` | `id`, `kind`, `tmdb_id` (unique per kind), `tvdb_id?`, `imdb_id?`, `external_id_source` (`TMDB` \| `IMPORT`), `name`, `original_name`, `aliases` JSON, `imported_aliases` JSON, `year`, `overview`, `original_language`, `runtime_minutes?`, `series_status?` (`CONTINUING` \| `ENDED`), `profile_id`, `monitored`, `monitor_future_seasons`, `allow_upgrades` (upgrades this Title while they are off globally), `episode_group_id?`, `languages_override?` JSON, `origin`, `requested_by?`, `request_id?` (the request that created it; a repeated job for it changes nothing), `added_at`, `metadata_refreshed_at`, `release_digital_at?`, `release_physical_at?`, `release_theatrical_at?`, `released`, `released_at?` |
| `catalog_seasons` | `id`, `title_id`, `number` (in the current numbering), `monitored` |
| `catalog_episodes` | `id`, `title_id`, `tmdb_episode_id` (unique), `season_number`, `episode_number` (current numbering), `aired_season`, `aired_number` (TMDB aired order), `name`, `air_date?`, `runtime_minutes?`, `monitored`, `released`, `released_at?` |
| `catalog_images` | `title_id`, `kind` (`POSTER` \| `BACKDROP` \| `LOGO`), `tmdb_path`, `local_path`, `fetched_at` |
| `catalog_languages` | `position`, `language`, `forced`, `hearing_impaired` (global wanted languages, ordered) |
| `catalog_scan_review` | `id`, `folder_path` (unique), `kind`, `parsed_title`, `parsed_year?`, `tmdb_hint?`, `candidates` JSON (`tmdb_id`, `kind`, `name`, `year`, `overview`, `poster_path`, `score`), `state` (`PENDING` \| `MATCHED` \| `IGNORED`), `title_id?` (set when `MATCHED`), `created_at`, `updated_at`. Every folder Catalog has seen has a row: an automatic match is stored `MATCHED`. |

- Settings live in `platform_settings`: `catalog.metadata` (`language`, default `en-US`; `releaseRegion`, default `US`), `catalog.schedule.movieRefresh` (`168h`), `catalog.schedule.continuingSeriesRefresh` (`24h`), `catalog.schedule.endedSeriesRefresh` (`168h`), `catalog.schedule.releaseClock` (`1h`) and `catalog.refresh.paused` (set by a `401`).
- Cached images are files under `<data dir>/images/<titleId>/`, with resized variants beside them.
- `EpisodeID` is stable across episode-group changes: it is tied to `tmdb_episode_id`, not to season/number.
- `season_number` and `episode_number` always reflect the selected episode group, or aired order when none is selected.

What the other areas read from Catalog:
- **Wanted:** for a series, its monitored, released episodes in the order of season and number; an unmonitored series wants nothing. A movie is wanted when it is monitored and released. The reader decides if a file is missing.
- **Wanted languages:** the override of the Title if it is set, else the global list. The global list is never empty after setup.
- **Release dates:** the earliest theatrical, digital and physical date in `releaseRegion`, else in any region.
- **Names:** the aliases are the alternative titles from TMDB, for release matching. The aired numbers are for release names, and the current numbers for everything else.
- A read never calls TMDB. It returns what is stored.

## Events published

```go
// TitleAdded: a new Title was created and its metadata stored.
type TitleAdded struct {
    Title       domain.TitleID
    Kind        domain.MediaKind
    External    domain.ExternalIDs
    Profile     domain.ProfileID
    Monitored   []domain.EpisodeID // empty for movies
    Released    bool
    RequestedBy *domain.UserID
    RequestID   *domain.RequestID // correlation for Requests; nil unless Origin = REQUEST
    Origin      domain.Origin     // REQUEST | MANUAL | LIBRARY_SCAN | MIGRATION
    ScanFolder  string            // set when Origin = LIBRARY_SCAN: the folder Library reported
}

// TitleAddFailed: a RequestApproved could not create the Title.
type TitleAddFailed struct {
    Tmdb      domain.TmdbID
    Kind      domain.MediaKind
    RequestID *domain.RequestID
    Reason    string // "TMDB_NOT_FOUND" | "TMDB_UNAUTHORIZED" | "TMDB_UNAVAILABLE"
}

// MonitoringChanged: episodes or the movie were (un)monitored.
type MonitoringChanged struct {
    Title     domain.TitleID
    Added     []domain.EpisodeID
    Removed   []domain.EpisodeID
    Movie     *bool             // set for movies
    RequestID *domain.RequestID // set when caused by a request
}

// ProfileChanged: the Title's quality profile assignment changed.
type ProfileChanged struct {
    Title    domain.TitleID
    From, To domain.ProfileID
}

// ScanFolderMatched: a folder reported by library.FolderFound now belongs to a Title
// (auto-matched or confirmed in the review queue). Library links the files.
type ScanFolderMatched struct {
    Folder string
    Title  domain.TitleID
}

// LanguagesChanged: the global wanted-language list or a Title's override changed.
type LanguagesChanged struct {
    Title     *domain.TitleID         // nil = global list changed
    Languages []WantedLanguage        // new effective list (for Title) or new global list
}

// EpisodesAnnounced: a metadata refresh found new episodes for a series.
type EpisodesAnnounced struct {
    Title    domain.TitleID
    Episodes []domain.EpisodeRef
}

// WantedReleased: monitored items crossed their release point.
type WantedReleased struct {
    Title    domain.TitleID
    Episodes []domain.EpisodeID // empty for a movie
}

// EpisodesUnreleased: a refresh moved released episodes' air dates into the future.
type EpisodesUnreleased struct {
    Title    domain.TitleID
    Episodes []domain.EpisodeID
}

// EpisodeGroupChanged: numbering of a series changed.
type EpisodeGroupChanged struct {
    Title   domain.TitleID
    GroupID string // "" = aired order
    Moves   []EpisodeMove
}
type EpisodeMove struct {
    Episode            domain.EpisodeID
    FromSeason, FromNo int
    ToSeason, ToNo     int
}

// TitleRemoved: Title deleted from Magpie.
type TitleRemoved struct {
    Title       domain.TitleID
    DeleteFiles bool
}
```

## Events consumed

| Message | Reaction | Failure |
|---|---|---|
| `requests.RequestApproved` | Title not tracked: fetch from TMDB, create it with the request's profile, and monitor the scope: the movie, all seasons plus future seasons, or only the chosen seasons. Then publish `TitleAdded{RequestID, Origin: REQUEST}`. Title tracked: monitor the requested seasons (or the movie) and publish `MonitoringChanged{RequestID}`; the existing profile is kept. | The job `AddTitle` does the TMDB fetch. TMDB error → retry 3× after 30 s, 2 min, 10 min, then `TitleAddFailed`; a `404` fails at once. `(kind, tmdb_id)` prevents duplicate Titles |
| `library.FolderFound` | Match the folder to TMDB: a `[tmdbid-N]` tag (or `TmdbHint`) is exact; otherwise search TMDB by parsed title + year. One candidate with score ≥ 0.9 → match. Anything else → a `catalog_scan_review` row; the admin picks a candidate or ignores the folder. On a match: create the Title if new (default profile, monitored) and publish `TitleAdded{Origin: LIBRARY_SCAN, ScanFolder}`; then, new or existing, publish `ScanFolderMatched{Folder, Title}`. | The job `MatchFolder` retries until TMDB answers |
| `acquisition.ProfileDeleted` | Move every Title on `Profile` to `ReplacedBy` through the same update as `PATCH profileId`, so each moved Title publishes `ProfileChanged{From: Profile, To: ReplacedBy}`. | All Titles move in the transaction of the delete |
| `library.FileDeleted` | Only for `Reason: ROOT_FOLDER_REMOVED`: unmonitor the file's episodes, or the movie when the file has no episodes, and publish `MonitoringChanged`. The files stay on disk, so Magpie must not search for them again. Other reasons change nothing. | |

The import from Sonarr and Radarr calls `ImportTitles`. It applies the same creation rules with `Origin: MIGRATION` and publishes `TitleAdded{Origin: MIGRATION}`. TVDB/IMDb IDs it supplies are stored only when TMDB has none (`external_id_source = IMPORT`). Aliases it supplies (Sonarr's alternate titles, opt-in) are kept in `imported_aliases` and read with TMDB's, so a refresh doesn't drop them. Source keys are kept in `catalog_import_sources`, so a re-run returns the same IDs; a title that has its `(kind, tmdb_id)` already is reused unchanged.

## Clients

```go
// TMDB is implemented by internal/clients/tmdb.
type TMDB interface {
    Movie(ctx context.Context, id domain.TmdbID, lang string) (TmdbMovie, error)    // details + release_dates + external_ids + images
    Series(ctx context.Context, id domain.TmdbID, lang string) (TmdbSeries, error)  // details + seasons summary + external_ids + images
    Season(ctx context.Context, id domain.TmdbID, season int, lang string) (TmdbSeason, error)
    EpisodeGroups(ctx context.Context, id domain.TmdbID) ([]TmdbEpisodeGroupSummary, error)
    EpisodeGroup(ctx context.Context, groupID string) (TmdbEpisodeGroup, error)
    Find(ctx context.Context, source string, externalID string) (TmdbFindResult, error) // "tvdb_id" | "imdb_id"
    Search(ctx context.Context, query string, page int) (TmdbSearchPage, error)        // movies + tv
    Trending(ctx context.Context, window string) ([]TmdbSearchItem, error)              // "week"
    Changes(ctx context.Context, kind domain.MediaKind, since time.Time) ([]domain.TmdbID, error)
    Image(ctx context.Context, path string, size string) (io.ReadCloser, error)
    ImageURL(path string, size string) string // public URL, for hotlinking discovery results
}

var ErrTmdbNotFound, ErrTmdbUnauthorized, ErrTmdbUnavailable error // unavailable: after retries
```

- The interface and its `Tmdb*` result types are in `internal/clients/catalog.go`.
- The client rate-limits to 40 requests/s with a token bucket. On `429` it waits for `Retry-After` (or 1s, doubling up to 30s) and retries up to 5 times. Then it returns `ErrTmdbUnavailable`. `5xx` answers and network errors retry the same way.
- The key may be a v3 API key (sent as `api_key`) or a v4 read access token (sent as `Authorization: Bearer`). A missing key is `ErrTmdbUnauthorized`.
- `ErrTmdbUnauthorized` pauses the refresh schedules until the TMDB connection is healthy again (`platform.ServiceHealthChanged`).

## HTTP surface

Routes under `/api/catalog`. The schemas are in the OpenAPI document.

- `GET /titles` list Titles (filters: `q` on name, original name and aliases, `kind`, `monitored`, `released`, `ids` (repeated, at most 500); `sort`: `NAME` (default), `ADDED` or `YEAR`, both newest first).
  - Each series also carries `seasonCount` (numbered seasons, no specials), `wantedEpisodeCount` (monitored, released episodes; 0 when the series is unmonitored) and `nextEpisode` (`season`, `number`, `airDate` of the first announced, unreleased episode; left out when there is none). Movies have 0, 0 and no `nextEpisode`. The TV page reads them.
  - There is no sort by activity: Home's "Recently active" order comes from `GET /api/activity/pipeline?recent=true`, and its names and posters from `GET /titles?ids=`.
- `GET /titles/{id}` one Title with seasons and episodes.
- `PATCH /titles/{id}` set `profileId`, `monitored`, `monitorFutureSeasons`, `allowUpgrades` (admin).
- `PATCH /titles/{id}/seasons/{n}` set season monitoring (admin).
- `PATCH /titles/{id}/episodes/{episodeId}` set episode monitoring (admin).
- `PUT /titles/monitoring` monitor or unmonitor a movie, some seasons or a whole series in one call (admin). The Storage page uses it.
- `GET /titles/{id}/episode-groups` list TMDB episode groups for a series.
- `PUT /titles/{id}/episode-group` select a group, or `""` for aired order (admin).
- `POST /titles/{id}/refresh` refresh metadata now (admin).
- `DELETE /titles/{id}` remove a Title for every user and delete its files (admin). The Storage page uses it. Removing a Title from one user's library is `DELETE /api/requests/library/{titleId}`.
- `GET /images/{titleId}/{kind}?w=` serve a cached image, resized. `w` rounds up to 92, 154, 185, 342, 500, 780 or 1280; no `w`, or one wider than the image, serves the cached file.
- `GET /discover?q=` TMDB search, each item marked `inLibrary` (with its `titleId`); an empty `q` returns TMDB trending this week (`trending: true`). TMDB failures answer `503 tmdb_unavailable`.
- `GET /discover/{kind}/{tmdbId}` one movie or series as a discover item plus its `seasons` (`number`, `episodeCount`, `monitored`), for request rows and the request scope picker. A tracked Title is read from the library (cached poster, its seasons); anything else from TMDB (`404` if TMDB has no such ID).
- `GET /settings`, `PUT /settings` metadata language, release region (admin). The TMDB key is a connection setting (`/api/platform/connections`).
- `GET /languages` the global wanted languages, ordered, plus `available`: the ISO 639-1 codes and English names a list may hold. `PUT /languages {languages}` replaces the list (admin): at least one language, each a known ISO 639-1 code, no duplicates, else `422 invalid_wanted_languages`. Shown in Settings → Languages & subtitles and the setup wizard.
- `PUT /titles/{id}/languages {languages}` set a Title's override, or clear it with `null` (admin). Same validation. `TitleResponse.languagesOverride` is `null` when the Title uses the global list.
- `PATCH /titles/{id}/seasons/{n}` and `PATCH /titles/{id}/episodes/{episodeId}` take `{monitored}` and return the Title. `n` is in the current numbering. Unknown seasons and episodes answer `404`; a movie answers `409 not_a_series`. So do the episode-group routes.
- `GET /titles/{id}/episode-groups` items: `id`, `name`, `type` (`ORIGINAL_AIR_DATE` \| `ABSOLUTE` \| `DVD` \| `DIGITAL` \| `STORY_ARC` \| `PRODUCTION` \| `TV`), `episodeCount`, `groupCount`. `PUT /titles/{id}/episode-group {groupId}` answers `422 unknown_episode_group` for a group TMDB doesn't list for the series. `TitleResponse.episodeGroupId` is the selected group (`""` = aired order).
- `GET /scan-review`, `POST /scan-review/{id}/match {tmdbId}`, `POST /scan-review/{id}/ignore` library-scan review queue (admin).
  - `GET` lists `PENDING` rows, oldest first: `id`, `folderPath`, `kind`, `parsedTitle`, `parsedYear`, `tmdbHint`, `state`, `titleId`, `createdAt`, and `candidates` (`tmdbId`, `kind`, `name`, `year`, `overview`, `posterUrl` hotlinked from TMDB, `score` 0–1).
  - `match` takes any TMDB ID of the row's kind (a candidate, or one the admin found with `/discover`). It fetches the Title synchronously, then creates it if new and publishes `ScanFolderMatched` like an automatic match. Both answer the row: `404 scan_review_not_found`, `409 scan_review_resolved` unless `PENDING`, `404 tmdb_not_found` when TMDB has no such ID, `503 tmdb_unavailable`. A failed match leaves the row `PENDING`.
- `GET /attribution` TMDB logo and notice for the About page.

Adding a Title from the top-bar search goes through Requests (`POST /api/requests`). An admin's request is approved immediately. Catalog has no direct add endpoint.

## Behaviour

**Source of record** ([ticket 09](../../../.scratch/v1-spec/issues/09-choose-metadata-source.md))
- TMDB is the only metadata source. The user enters their own TMDB API key during setup; Magpie ships none.
- The About page shows TMDB attribution: the TMDB logo and the notice "This product uses the TMDB API but is not endorsed or certified by TMDB."

**External IDs** ([ticket 31](../../../.scratch/v1-spec/issues/31-import-wizard-and-model-gaps.md))
- `tvdb_id` and `imdb_id` come from TMDB `external_ids`.
- When TMDB has none, an ID supplied by `ImportTitles` (migration) is stored with `external_id_source = IMPORT`.
- A later refresh that finds a TMDB-provided ID replaces an `IMPORT` ID.

**Episode groups** ([ticket 09](../../../.scratch/v1-spec/issues/09-choose-metadata-source.md))
- Default numbering is TMDB aired order. An admin may select one TMDB episode group per series.
- Numbering matches Jellyfin's ([PR 16052](https://github.com/jellyfin/jellyfin/pull/16052)): an episode's season is its group's `order` and its number is its `order` inside the group + 1.
- Selecting a group recomputes `season_number`/`episode_number` for every episode, rebuilds `catalog_seasons` with monitoring carried by episode (a season is monitored when any of its episodes is), and publishes `EpisodeGroupChanged` listing every episode whose numbering moved.
- Episodes the group doesn't place go to season 0, in aired order, numbered after the group's own season-0 episodes. Unplaced specials therefore keep their aired numbers unless the group has its own specials.
- A refresh re-applies the selected group. Existing episodes it moves publish `EpisodeGroupChanged`. If TMDB no longer has the group, the series falls back to aired order and publishes `EpisodeGroupChanged{GroupID: ""}`.
- Title responses have the selected group ID, so the UI can tell the user to pick the same group in Jellyfin.

**Monitoring**
- A movie has one `monitored` flag.
- A series has per-season and per-episode flags.
  - Monitoring a season monitors all its episodes.
  - Episodes added later by a refresh inherit their season's flag.
  - With `monitorFutureSeasons`, new seasons are monitored on arrival. Season 0 (specials) never is.
  - The Title's own `monitored` flag gates the series: an unmonitored series wants nothing and its episodes publish no `WantedReleased`. Turning it off or on publishes `MonitoringChanged` with every monitored episode in `Removed` or `Added`.
  - Season and episode changes publish `MonitoringChanged` with the episodes whose flag changed. An episode change leaves its season's flag alone.
- Whole-series requests set every season but season 0 monitored and `monitorFutureSeasons = true`, like Sonarr. Season requests monitor only the chosen seasons, by number in the current numbering. A request for a tracked series also turns the Title's flag on.

**Released rule** ([ticket 31](../../../.scratch/v1-spec/issues/31-import-wizard-and-model-gaps.md))
- A movie is released when today ≥ the earliest TMDB Digital (type 4) or Physical (type 5) release date in `releaseRegion`.
  - If the region has neither, the earliest Digital/Physical date in any region counts.
  - With no Digital/Physical date anywhere, the movie counts as released at its earliest Theatrical date + 90 days. Theatrical means TMDB types 2 (limited) and 3, from the region if it has one, else any region.
  - With no date at all, it stays unreleased. A manual search is still allowed.
- An episode is released when its `airDate` (a date, read in the server's time zone) is today or earlier. Episodes that have aired when a series is added are released at once. Episodes a refresh finds are released by the clock, so already-aired ones publish `WantedReleased` on its next run. A refresh that moves a released episode's air date into the future makes it unreleased again, so the clock releases it on the new date, and publishes `EpisodesUnreleased`. A series is released once any episode is.
- The hourly release clock finds monitored items that just crossed their release point, sets `released_at`, and publishes one `WantedReleased` per Title.
- `TitleAdded.Released` tells Acquisition whether to search straight away (only for `Origin` REQUEST or MANUAL).

**Metadata refresh** ([ticket 24](../../../.scratch/v1-spec/issues/24-scheduling.md))
- Continuing series: daily. Ended series and movies: weekly.
- Each run first calls TMDB `/changes` for the span since the previous run (its interval, at most TMDB's 14 days) and skips unchanged Titles. Every Title is still fully refreshed at least once every 30 days. Unchanged Titles only re-fetch stale images.
- Continuing and ended series run as two schedules, each checking `/changes` over its own interval.
- New episodes produce `EpisodesAnnounced`. Changed air dates feed the release clock. Episodes TMDB drops stay in Catalog.

**Image cache** ([ticket 09](../../../.scratch/v1-spec/issues/09-choose-metadata-source.md))
- Poster, backdrop and logo are downloaded when a Title is added, and served resized from `/api/catalog/images`.
- Images are re-fetched when `fetched_at` is older than 5 months, staying inside TMDB's 6-month cache limit.
- Discovery results for Titles not in the library hotlink `image.tmdb.org`.

**Wanted languages** ([ticket 16](../../../.scratch/v1-spec/issues/16-subtitle-design.md))
- One global ordered list with per-language `forced` and `hearingImpaired` flags, set in the setup wizard. Each Title may override it.
- Subtitles uses it to decide which subtitles to find. Transcode uses it to decide which audio and subtitle streams to keep (plus the original language).
- Any change publishes `LanguagesChanged`.

**Library scan matching** ([ticket 18](../../../.scratch/v1-spec/issues/18-import-and-library.md))
- Catalog owns matching and the review queue; Library only reports folders (`FolderFound`) and links files after `ScanFolderMatched`.
- Titles created by a scan get `Origin = LIBRARY_SCAN`. Acquisition doesn't search them until Library has linked their files.
- `FolderFound` queues a `MatchFolder` job. A folder with a review row is left alone, so a rescan publishes nothing.
- A tag (`TmdbHint`) is fetched directly; if TMDB doesn't know it, the folder is searched instead.
- Search: TMDB `/search/multi` for the parsed title, results of the folder's kind. Score = name similarity (1 − Levenshtein distance / longer length, over lowercased names with punctuation as spaces and `&` as "and"; the better of name and original name), × 0.95 when the years differ by one or TMDB has no year, × 0.6 when they differ by more; no folder year leaves it as is. Exactly one result ≥ 0.9 matches; otherwise the best five are stored as candidates on a `PENDING` row.
- A new Title is created on the default profile (empty `profile_id`, which Acquisition reads as its default profile), monitored; a series monitors every regular season and future seasons, like a whole-series request.
- TMDB errors other than not-found retry the job after 30 s, doubling up to 1 h, until TMDB answers.
- Removing a Title deletes the review rows matched to it, so a later scan can match the folder again.

**Origin**
- `REQUEST`: created from `RequestApproved` (including admin adds from the top-bar search, which go through Requests).
- `LIBRARY_SCAN`, `MIGRATION`: see above.
- `MANUAL`: reserved for admin adds outside Requests; no v1 screen creates it.

**Removal**
- `DELETE /titles/{id}`, and `requests.LastOwnerRemoved` through the `RemoveTitle` job, delete Catalog rows and cached images, then publish `TitleRemoved{DeleteFiles: true}`. The other areas clean up their own data. Magpie never keeps files of a Title it no longer tracks, so `DeleteFiles` is always true.

## Test seeds

1. **Given** no Title for TMDB movie 974576, **when** `RequestApproved{kind: MOVIE, tmdb: 974576, profile: P}` arrives, **then** one Title exists with profile P and `monitored = true`, and `TitleAdded{RequestID, Origin: REQUEST}` is published once.
2. **Given** the `AddTitle` job of one request runs twice, **then** one Title exists and one `TitleAdded` is published.
3. **Given** a series is already tracked with season 1 monitored, **when** `RequestApproved{seasons: [2]}` arrives, **then** season 2 episodes become monitored, the profile is unchanged, and `MonitoringChanged{Added: S2 episodes, RequestID}` is published (no `TitleAdded`).
4. **Given** TMDB returns 404 for the requested ID, **when** `RequestApproved` arrives, **then** no Title is created and `TitleAddFailed{Reason: "TMDB_NOT_FOUND", RequestID}` is published.
5. **Given** TMDB returns 429 twice then 200, **when** a Title is added, **then** the client retries and the add succeeds without error.
6. **Given** a whole-series request, **when** a refresh finds a new season 3, **then** season 3 is monitored and `EpisodesAnnounced` lists its episodes.
7. **Given** a movie whose only Digital date is in another region (yesterday), **when** the release clock runs, **then** `Released = true` and `WantedReleased{Title}` is published once.
8. **Given** a movie with only a Theatrical date 89 days ago, **when** the release clock runs, **then** it stays unreleased; **when** it runs the next day (90 days), **then** `Released = true` and `WantedReleased` is published once. A movie with no dates at all never becomes released.
9. **Given** a monitored episode with `airDate` = today, **when** the release clock runs twice, **then** exactly one `WantedReleased` includes it.
10. **Given** a series with episodes S01E01–S01E10, **when** an episode group that splits them into S01E01–05 and S02E01–05 is selected, **then** EpisodeIDs are unchanged, S02E01 is the old S01E06, and `EpisodeGroupChanged` lists 5 moves.
11. **Given** `ImportTitles([{Source: "sonarr:12", External.Tvdb: "123"}])` and TMDB has no `tvdb_id`, **then** the Title stores `tvdb_id = 123` with `external_id_source = IMPORT` and `TitleAdded{Origin: MIGRATION}` is published; calling it again returns the same TitleID and publishes nothing; **when** a later refresh finds `tvdb_id = 456`, **then** `tvdb_id = 456` and the source is `TMDB`.
12. **Given** a Title, **when** `PATCH profileId` changes it from P to Q, **then** `ProfileChanged{From: P, To: Q}` is published.
13. **Given** an unknown TitleID, **then** the Title and its episodes are `404 title_not_found`.
14. **Given** a cached image with `fetched_at` 5 months and 1 day ago, **when** the refresh job runs, **then** the image is re-downloaded.
15. **Given** an invalid TMDB key, **when** any TMDB call returns 401, **then** the refresh pauses and stored data stays available.
16. **Given** a Title, **when** `DELETE /titles/{id}`, or `requests.LastOwnerRemoved` for it arrives, **then** Catalog rows and images are gone and `TitleRemoved{DeleteFiles: true}` is published.
17. **Given** `FolderFound{Folder: ".../Dune Part Two (2024) [tmdbid-693134]"}` and no such Title, **then** a Title is created and `TitleAdded{Origin: LIBRARY_SCAN, ScanFolder}` then `ScanFolderMatched{Folder, Title}` are published; a second job for the same folder publishes nothing.
18. **Given** `FolderFound{Folder: ".../Dune"}` with no tag and two TMDB candidates scoring < 0.9, **then** one `catalog_scan_review` row exists and no event is published; **when** the admin matches it, **then** `ScanFolderMatched` is published.
19. **Given** an existing Title and a `FolderFound` that matches it exactly, **then** no `TitleAdded` is published but `ScanFolderMatched` is.
20. **Given** global languages [en, es], **when** a Title override [ja, en] is set, **then** the Title wants [ja, en], the global list is still [en, es], and `LanguagesChanged{Title}` is published; clearing the override returns the global list again.
21. **Given** Titles A on profile P and B on Q, **when** `ProfileDeleted{Profile: P, ReplacedBy: R}` arrives, **then** A is on R, B stays on Q, and one `ProfileChanged{Title: A, From: P, To: R}` is published.
