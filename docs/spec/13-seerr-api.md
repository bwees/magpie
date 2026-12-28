# Seerr API

Magpie answers a part of the [Seerr](https://github.com/seerr-team/seerr) API at `/api/v1`. Jellyfin apps with Seerr support can then browse and request titles in Magpie. There is no web page for it. The supported client is [Everyfin](https://github.com/zackpollard/everyfin).

`SeerrController` signs users in with `IdentityService` and changes requests with `RequestService`, so the rules are the same as in Magpie's own API. `SeerrService` describes titles and requests in Seerr's words. It passes TMDB's answers on with Seerr's field names, and adds `mediaInfo`.

## Routes

| Group | Routes |
|---|---|
| Sign-in | `POST auth/jellyfin`, `POST auth/jellyfin/quickconnect/{initiate,authenticate}`, `GET auth/me`, `POST auth/logout` |
| Settings | `GET settings/public`, `GET settings/discover`, `GET settings/jellyfin` (admin), `GET backdrops`, `GET user/{id}/quota` |
| Users | `GET user/jellyfin/{id}` (admin), `POST user/import-from-jellyfin` (admin) |
| Titles | `GET search`, `GET discover/trending`, `GET discover/{movies,tv}`, `GET discover/{movies,tv}/upcoming`, `GET {movie,tv}/{id}`, `GET {movie,tv}/{id}/recommendations`, `GET collection/{id}`, `GET person/{id}`, `GET person/{id}/combined_credits` |
| Requests | `GET request`, `POST request`, `GET request/count`, `DELETE request/{id}`, `POST request/{id}/{approve,decline,retry}`, `GET user/{id}/requests` |

- `GET request` has the filters `all` and `pending`. A different filter returns all requests.
- `POST request` takes a list of season numbers, and not the text `all`.
- `PUT request/{id}` always answers `404`. The client then sends a new request for the added seasons.
- `settings/discover` lists no genre, studio or network rows, so clients do not ask for them.

## Behaviour

- **Session:** the cookie `connect.sid` has a Magpie session token. Without a valid session, the answer is `403` with the field `error`. Clients sign in again when they see it.
- **API key:** the header `X-Api-Key` has a key from Settings → API keys, and acts as the admin who created it. With the number of a user in `X-Api-User`, the key acts for that user. A wrong number gets `403`, and never the rights of the admin. The Everyfin plugin for Jellyfin uses both headers.
- **Numbers as IDs:** Seerr clients need integers, and the Everyfin plugin reads 32 bits with a sign. The number of a user or a request is the first 31 bits of the SHA-256 of its ULID. A title has its TMDB ID.
- **Availability:** a user who shows only their own titles sees a title of other users as not requested, so they can request it. A season counts as requested only when each of its episodes is monitored. A request for a removed title is history, and does not count.
- **Downloads:** `mediaInfo.downloadStatus` lists the downloads of a title that are not in the library yet, from the last qBittorrent poll. A download of many episodes has one entry for each episode, each with the full size and the same `downloadId`. A stalled or failed download is a `warning`, a stopped one is `paused`, and a download that waits for its import is `completed`. The release name is left out, because Magpie does not show it to requesters.
- **Remove a request:** a requester cancels their own pending request. When an admin removes the request of a different user, Magpie declines it.
- **Errors:** when TMDB or Jellyfin does not answer, or TMDB does not know a title, the status is `500`, as in Seerr.
- **Images:** Magpie does not proxy images. Clients load them from TMDB.
- **Limits:** the local admin cannot sign in to these apps, because they compare Jellyfin user IDs. Everyfin offers no season that is partly available, so its missing episodes need a request in Magpie's own web page.
