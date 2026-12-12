# Requests app and media server APIs for the media home

Research for "Requests app and media server APIs for the media home" (issue #19). The v1 media home shows discover lists, search and title pages with availability, lets a **Member** make a **Request**, lists their own Requests, and shows their own media from the media server. Foyer's private **Admin** app would make every call with an API key on behalf of one Member. This file gathers what the two APIs offer for that; it does not design Foyer's interface. Every claim comes from upstream source at the versions the infra repo pins, cited by file and line. The infra repo is described, not quoted.

## Versions

| Component | Version | Pinning in the infra repo |
|---|---|---|
| Jellyfin server (the media server) | **12.4** | `jellyfin` package from the pinned unstable nixpkgs revision, which builds tag `v12.4` |
| Seerr (the requests app) | **v3.5.2** | Container image `ghcr.io/seerr-team/seerr:v3.5.2`, digest-pinned |

Source prefixes:

- `JF` = `https://github.com/jellyfin/jellyfin/blob/v12.4/`
- `SR` = `https://github.com/seerr-team/seerr/blob/v3.5.2/`

**How the infra repo sets things up today (relevant parts):** every Jellyfin user is imported into Seerr through `POST /api/v1/user/import-from-jellyfin`, and OpenTofu then sets each Seerr user's email. It finds Seerr accounts by listing `GET /api/v1/user?take=1000` and matching `jellyfinUserId` (lower-cased, dashes removed). Seerr permissions, quotas and main settings (`cacheImages`, `csrfProtection`, default permissions) are **not** managed in the infra repo; they live in Seerr's own settings. The reverse proxy puts forward auth in front of Seerr and lets only allow-listed source addresses reach `/api/*` without it. Foyer's Admin would need to be on that allow list (or reach Seerr directly), and `/imageproxy/*` is not on the bypass at all.

## Key facts and gotchas

1. **Seerr has one API key, and it is the owner.** `checkUser` compares `X-API-Key` with the single `settings.main.apiKey`. Without `X-API-User` it acts as user id 1, the owner and admin (`SR server/middleware/auth.ts` L13–23). There is no scoped key. Other integrations in the infra repo already hold the same key.
2. **`X-API-User` impersonates any user id with no check.** The header is passed to `Number()` and that user is loaded; nothing limits which ids (`auth.ts` L19–23). A **missing or empty** header silently means the owner. A non-numeric or unknown id leaves no user, so every authenticated route returns 403. Admin must always send it, set from the signed-in Member's own resolved Seerr id, never from input, and never `1`.
3. **Use `X-API-User`, not body `userId`, to request as a Member.** With `X-API-User`, the Member's own permissions, quotas and auto-approve rules apply. Body `userId` (needs MANAGE_USERS or MANAGE_REQUESTS on the caller) runs the permission and quota checks as the Member, but **auto-approve and advanced options follow the caller**. As the owner key, that auto-approves every Request (`SR server/entity/MediaRequest.ts` L86–101, L264–266, L336–366).
4. **Seerr responses leak more than a Member should see.** `mediaInfo` carries `serviceUrl`/`serviceUrl4k` (Radarr/Sonarr links), download progress, and on title pages every user's Requests (`SR server/entity/Media.ts` L221–231, L310–370, L432–459). Request lists serialize `requestedBy` and `modifiedBy` with their **email** (`SR server/entity/User.ts` L43–54, L178–186). Foyer should pass through only the fields it needs.
5. **Some Seerr reads are not limited to the caller.** For a Member with REQUEST_VIEW or MANAGE_REQUESTS, `GET /request` without `requestedBy` returns everyone's Requests (`SR server/routes/request.ts` L156–176). `GET /request/count` is global (L348–436). `GET /user` lists all users to any signed-in user (`SR server/routes/user/index.ts` L36–167).
6. **Refusals:** missing permission or quota exceeded gives **403**; a duplicate Request **409**; a blocklisted title **403**; a TV Request whose seasons are all already requested or available gives **202** with only a message and **no Request created** (`request.ts` L326–343). Error bodies are `{message, errors}`, but the 403 from `isAuthenticated` is `{status, error}` (`auth.ts` L48–52).
7. **Find the Seerr user with `GET /api/v1/user/jellyfin/{jellyfinUserId}`.** It accepts dashed or undashed ids (`SR server/routes/user/index.ts` L428–452). Imported users store Jellyfin's 32-hex `N`-format id, which matches.
8. **Jellyfin: an API key plus `userId` can read as any user.** `GetUserId` lets the Administrator role, which every API key has, name any `userId` (`JF Jellyfin.Api/Helpers/RequestHelpers.cs` L67–84). `/UserItems/Resume`, `/Shows/NextUp` and `/Items/Latest` then apply that user's libraries, parental rating and tags. `/Items` **without** `userId` returns the whole server, unrestricted (`JF Jellyfin.Api/Controllers/ItemsController.cs` L263–274).
9. **Jellyfin's `parentId` (and `ids`) bypass library access with an API key.** `/Items` skips the folder visibility check for API keys (L341–349). The allowed-libraries filter is added only when no parent or ids are given (`JF Emby.Server.Implementations/Library/LibraryManager.cs` L2097–2120). `/Items/Latest` resolves `parentId` with no user check at all (`JF Emby.Server.Implementations/Library/UserViewManager.cs` L271–292). Admin should never pass a `parentId` or `ids` it has not checked against the Member's own views.
10. **API-key calls skip Jellyfin's per-user gates:** disabled users, remote-access denial and access schedules are not checked, because API keys are "unrestricted" (`JF Jellyfin.Api/Auth/DefaultAuthorizationPolicy/DefaultAuthorizationHandler.cs` L51–56).
11. **Posters need no auth anywhere.** TMDB `posterPath` loads from TMDB's public image CDN. Jellyfin `GET /Items/{id}/Images/Primary` has no `[Authorize]` and no visibility check for anonymous callers (`JF Jellyfin.Api/Controllers/ImageController.cs` L552–580). Seerr's `/imageproxy/tmdb/...` is unauthenticated, but it returns 404 unless "cache images" is on, and it sits behind the reverse proxy's forward auth.

## 1. Requests app: authentication model

- **Middleware.** `/api/v1` runs `checkUser` first (`SR server/routes/index.ts` L48). If `X-API-Key` equals `settings.main.apiKey`, `req.user` becomes user `X-API-User` (default `1`). Otherwise it is the session user (`SR server/middleware/auth.ts` L9–41). `X-API-User` is honoured only with the API key; session users cannot use it.
- **Permission check.** `isAuthenticated(perms)` returns 403 `{status: 403, error: "You do not have permission to access this endpoint"}` when there is no user or the permission check fails (`auth.ts` L43–58). `hasPermission` returns true for any user with ADMIN (`SR server/lib/permissions.ts` L47–74).
- **Route guards.** `/user`, `/search`, `/discover`, `/request`, `/movie`, `/tv`, `/media` and `/blocklist` need only a signed-in user. `/settings` needs ADMIN (`SR server/routes/index.ts` L112–181).
- **Locale.** `req.locale` is the acting user's `settings.locale`, else the main locale (`auth.ts` L36–38). Acting as the Member therefore gives their language.
- **Request validation.** `express-openapi-validator` validates every request against `seerr-api.yml` and fills in defaults such as `page=1`. Errors go through the generic handler as `{message, errors}` (`SR server/index.ts` L239–244, L271–286).
- **CSRF.** If Seerr's `csrfProtection` setting is on, `csurf` applies to every non-GET request, including API-key calls, so `POST /request` would fail without a token. It is off by default (`SR server/index.ts` L195–214; default in `SR server/lib/settings/index.ts` L619).

## 2. Requests app: discover, search and title pages

All of these routes are under `/api/v1` and need only a signed-in user.

| List | Endpoint | Source |
|---|---|---|
| Trending | `GET /discover/trending?mediaType=movie\|tv\|all&timeWindow=day\|week&page=` | `SR server/routes/discover.ts` L729–803 |
| Popular movies | `GET /discover/movies?page=` (TMDB discover, default `sortBy=popularity.desc`) | L105–191; default sort `SR server/api/themoviedb/index.ts` L680–681 |
| Popular TV | `GET /discover/tv?page=` (same default sort) | L418–503; `themoviedb/index.ts` L769 |
| Upcoming movies | `GET /discover/movies/upcoming?page=` (primary release date ≥ today, server time) | L367–416 |
| Upcoming TV | `GET /discover/tv/upcoming?page=` (first air date ≥ today) | L679–727 |
| Search | `GET /search?query=&page=` (TMDB multi-search; also `tmdb:`, `imdb:`, `tvdb:`, `year:` prefixes) | `SR server/routes/search.ts` L11–61; `SR server/lib/search.ts` L46, L94, L132, L170 |
| Movie page | `GET /movie/{tmdbId}` | `SR server/routes/movie.ts` L16–61 |
| Show page | `GET /tv/{tmdbId}`; episodes: `GET /tv/{tmdbId}/season/{n}` | `SR server/routes/tv.ts` L17–68, L70+ |

**Pagination and shape.** TMDB-backed lists return `{page, totalPages, totalResults, results[]}` and pass TMDB's page size through (20). Each result is `{id (TMDB id), mediaType, title|name, releaseDate|firstAirDate, posterPath, backdropPath, overview, voteAverage, …, mediaInfo?}` (`SR server/models/Search.ts` L10–112). `mediaType=all` on trending and on search also returns `person` and `collection` results (`discover.ts` L751–765). Adult titles are excluded (`include_adult` defaults to false, `themoviedb/index.ts` L206–211, L683).

**Availability (`mediaInfo`).** `mediaInfo` is present only when Seerr has a `Media` row for that TMDB id and type, that is, once someone has requested the title or the media-server sync has seen it. Its main fields:

- `status` and `status4k`: `MediaStatus` (`SR server/constants/media.ts` L14–22): 1 UNKNOWN, 2 PENDING, 3 PROCESSING, 4 PARTIALLY_AVAILABLE, 5 AVAILABLE, 6 BLOCKLISTED, 7 DELETED.
- `seasons[]`: per-season `seasonNumber`, `status` and `status4k`. Eager-loaded, so present on lists too (`SR server/entity/Media.ts` L151–155; `SR server/entity/Season.ts` L18–25).
- `jellyfinMediaId` and `mediaUrl`: a link into the media server's web UI (`Media.ts` L215–219, L292–307).
- `serviceUrl`, `downloadStatus` and related fields: see gotcha 4.

On **lists**, `mediaInfo` does not include the Requests. `getRelatedMedia` joins only the caller's watchlist rows. It adds `hasActiveRequest` only when the main setting `hideRequested` is on and the route asks for it; search does not ask (`Media.ts` L37–96; `search.ts` L36–42). On **title pages**, `Media.getMedia` loads `requests` (every user's) and `issues`. `media.filter(user)` strips emails from `requestedBy`/`modifiedBy` and hides issues from users without issue permissions (`Media.ts` L98–107, L432–459). A show page's own `seasons[]` comes from TMDB; availability per season is in `mediaInfo.seasons` (`SR server/models/Tv.ts` L204, L226).

**What depends on the acting user:**

- **Region and original language** for discover lists: the user's `settings.streamingRegion` (used as the discover region), else the main `discoverRegion`. The user's `settings.originalLanguage`, else the main setting; `'all'` disables the filter (`discover.ts` L31–52). Search and title pages use no region filter.
- **Display language:** `req.locale` from the user's settings (§1). On `/discover/movies` and `/discover/tv`, `req.locale` takes precedence over `?language`, which then becomes the original-language filter (`discover.ts` L116–117, L428–437). Other routes prefer `?language`.
- **Watchlist:** lists join only the acting user's watchlist rows into `mediaInfo.watchlists`. Title pages return `onUserWatchlist` (`Media.ts` L51–58; `movie.ts` L27–41). `GET /discover/watchlist` is the user's own watchlist (`discover.ts` L942–1009).
- **Not user-dependent:** the blocklist is global. A blocklisted title shows `mediaInfo.status = 6`. Seerr's "hide available / hide blocklisted / hide requested" settings are applied **in Seerr's web UI**, not by the API (`SR src/hooks/useDiscover.ts` L125–153). Foyer gets unfiltered lists.

## 3. Requests app: making a Request as a Member

**Body** (`POST /api/v1/request`, `SR seerr-api.yml` request body under `/request` `post`; handler `SR server/routes/request.ts` L313–345):

- Movie: `{"mediaType": "movie", "mediaId": <tmdbId>, "is4k": false}`
- TV: `{"mediaType": "tv", "mediaId": <tmdbId>, "seasons": [1, 2] | "all", "is4k": false}` (optional `tvdbId`). `"all"` means every TMDB season with episodes except season 0. Season 0 is dropped unless `enableSpecialEpisodes` is on (`MediaRequest.ts` L380–392).
- Do not send `userId`, `ignoreQuota`, `serverId`, `profileId`, `rootFolder` or `tags`. They are privileged; see gotcha 3, and `ignoreQuota` without MANAGE_REQUESTS is refused.
- Seerr's `partialRequestsEnabled` setting is not checked by the server; any season list is accepted.

**Order of checks** in `MediaRequest.createRequest` (`SR server/entity/MediaRequest.ts` L74–513). `user` is the acting user; `requestUser` is the same unless body `userId` is set.

1. Body `userId` without MANAGE_USERS or MANAGE_REQUESTS: 403 "You do not have permission to modify the request user." (L86–101)
2. Permission: a movie needs REQUEST or REQUEST_MOVIE; a 4K movie needs REQUEST_4K or REQUEST_4K_MOVIE; TV is the same with the `_TV` variants. Otherwise 403 "You do not have permission to make [4K ]movie|series requests." (L107–139)
3. Quota: `requestUser.getQuota()`. If `restricted`, 403 "Movie Quota exceeded." or "Series Quota exceeded." (L141–167)
4. Blocklist: if a `Media` row exists with status BLOCKLISTED, 403 "This media is blocklisted." (L188–199)
5. Duplicate movie: if the first existing Request for this title and `is4k` from **any user** is not DECLINED or COMPLETED, 409 "Request for this media already exists." An existing auto-request by the same user also gives 409 (L217–262).
6. TV seasons: seasons already in an active Request, or already non-UNKNOWN/non-DELETED in `media.seasons`, are silently removed. If none remain, **202** "No seasons available to request" and nothing is created. If more seasons remain than the TV quota allows, 403 "Series Quota exceeded." (L394–446)
7. Created: **201** with the `MediaRequest`. Status is APPROVED if the **acting user** has AUTO_APPROVE, AUTO_APPROVE_MOVIE/TV (4K: AUTO_APPROVE_4K, AUTO_APPROVE_4K_MOVIE/TV) or MANAGE_REQUESTS; otherwise PENDING. Each season request gets the same status (L336–366, L450–508).

Any other exception gives 500 `{message}`, for example an unknown TMDB id (`request.ts` L340–341). Requests are serialized per user and per title through locks (`MediaRequest.ts` L57–71).

**Permissions** (`SR server/lib/permissions.ts` L1–32): REQUEST 32, AUTO_APPROVE 128, AUTO_APPROVE_MOVIE 256, AUTO_APPROVE_TV 512, REQUEST_4K 1024, REQUEST_4K_MOVIE 2048, REQUEST_4K_TV 4096, REQUEST_ADVANCED 8192, REQUEST_VIEW 16384, AUTO_APPROVE_4K 32768, AUTO_APPROVE_4K_MOVIE 65536, AUTO_APPROVE_4K_TV 131072, REQUEST_MOVIE 262144, REQUEST_TV 524288. ADMIN (2) passes every check. Imported users get `settings.main.defaultPermissions`, which defaults to REQUEST only (`SR server/routes/user/index.ts` L812; `SR server/lib/settings/index.ts` L415).

**Quota** (`GET /api/v1/user/{id}/quota`, `SR server/routes/user/index.ts` L832–863). Allowed for the user themselves, or a caller with both MANAGE_USERS and MANAGE_REQUESTS; otherwise 403. Returns `{movie: QuotaStatus, tv: QuotaStatus}` with `QuotaStatus = {days?, limit?, used, remaining?, restricted}` (`SR server/interfaces/api/userInterfaces.ts` L14–25). Logic (`SR server/entity/User.ts` L285–383):

- Limit and days are the user's own `movieQuotaLimit`/`movieQuotaDays` (and `tv…`), else `settings.main.defaultQuotas`. The defaults are empty, so there is no limit unless one is set. Users with MANAGE_USERS get limit 0, meaning unlimited.
- `used` counts the user's non-DECLINED Requests with `ignoreQuota = false` inside the window (all time if `days` is unset). **Movies count Requests; TV counts requested seasons.**
- `remaining` is undefined when there is no limit. `restricted` is true when the limit is reached.

**Finding the Member's Seerr user:**

- `GET /api/v1/user/jellyfin/{jellyfinUserId}` returns the user. It normalizes the input (dashes removed, lower-case, must be 32 hex) and returns 400 for a bad id and 404 if none (`SR server/routes/user/index.ts` L428–452; `SR server/utils/jellyfin.ts` L1–13). Emails are included only for a MANAGE_USERS caller, such as the key without `X-API-User`.
- Users imported from Jellyfin carry `jellyfinUserId = <Jellyfin user Id>` and `jellyfinUsername`. Their email starts as the Jellyfin username until set (`user/index.ts` L806–818). Jellyfin serializes ids in `N` format, 32 lower-case hex (`JF src/Jellyfin.Extensions/Json/Converters/JsonGuidConverter.cs` L24–28), which equals the normalized form. Users created at first Seerr sign-in store the same id (`SR server/routes/auth.ts` L340, L378).
- `GET /api/v1/user?q=` is a case-insensitive **substring** match over username, email, plexUsername and jellyfinUsername, with `take`/`skip` paging (`user/index.ts` L36–167). Exact matching would have to happen client-side. Prefer the Jellyfin-id route.

## 4. Requests app: My requests

- **`GET /api/v1/user/{id}/requests?take=&skip=`** (`SR server/routes/user/index.ts` L454–508). Default `take` is 20. Ordered by Request id, newest first. **No status or type filters.** Allowed for the user themselves or a caller with MANAGE_REQUESTS or REQUEST_VIEW; otherwise 403. Returns `{pageInfo: {pages, pageSize, results, page}, results: MediaRequest[]}`.
- **`GET /api/v1/request`** (`SR server/routes/request.ts` L38–311) supports `take` (default 10), `skip`, `filter`, `sort=added|modified`, `sortDirection`, `mediaType=movie|tv|all` and `requestedBy`. Without MANAGE_REQUESTS or REQUEST_VIEW, the caller always gets only their own Requests, and another `requestedBy` is 403 (L156–176). Filters (L52–113):
  - `pending`: request PENDING.
  - `approved` or `processing`: request APPROVED. `processing` also needs media UNKNOWN, PENDING, PROCESSING or PARTIALLY_AVAILABLE.
  - `unavailable`: request PENDING or APPROVED, with the same media states.
  - `failed`: request FAILED.
  - `available`: request COMPLETED and media AVAILABLE.
  - `deleted`: request COMPLETED and media DELETED.
  - `completed`: request COMPLETED.
  - Media status means `status4k` for 4K Requests. The response adds `profileName` and `serviceErrors`. Building it calls every Radarr and Sonarr server for quality profiles, so it is slower.
- **One Request:** `GET /api/v1/request/{id}`. The owner, MANAGE_REQUESTS or REQUEST_VIEW may read it; otherwise 403; 404 if missing (`request.ts` L438–468). **Cancel:** `DELETE /api/v1/request/{id}` works for the owner only while PENDING; otherwise **401** (`request.ts` L719–752).
- **Each Request carries:** `id`, `status`, `type`, `is4k`, `createdAt`, `updatedAt`, `media` (with `tmdbId`, `status`, `status4k`, `seasons`), `seasons[]` (each `{seasonNumber, status}`), `requestedBy` and `modifiedBy` (full user objects, including email; gotcha 4). `MediaRequest` relations are eager (`SR server/entity/MediaRequest.ts` L521–569).
- **Two enums:**
  - Request status (`MediaRequestStatus`, `SR server/constants/media.ts` L1–7): 1 PENDING, 2 APPROVED, 3 DECLINED, 4 FAILED, 5 COMPLETED. It is the admin decision plus completion.
  - Media status (§2) is where the title stands in the library.
  - A Request becomes COMPLETED when its media (or every requested season) turns AVAILABLE or DELETED (`SR server/subscriber/MediaSubscriber.ts` L63–135), or at creation if the media is already available (`SR server/subscriber/MediaRequestSubscriber.ts` L325–336, L594–607).
  - "Processing" in Seerr's UI is APPROVED with media not yet available. A completed Request with media DELETED means the title was removed later.

## 5. Media server: Your media

**Authentication.** Every API key gets the Administrator role (`JF Jellyfin.Api/Auth/CustomAuthenticationHandler.cs` L53–58), and its own user id is empty. `RequestHelpers.GetUserId` returns the given `userId` when the caller is an Administrator, so an API key may name **any** user (`JF Jellyfin.Api/Helpers/RequestHelpers.cs` L67–84). The default authorization handler succeeds at once for API keys (`JF Jellyfin.Api/Auth/DefaultAuthorizationPolicy/DefaultAuthorizationHandler.cs` L51–56).

**How user access is applied.** `new InternalItemsQuery(user)` calls `SetUser`, which applies the max parental rating, blocked unrated types, and blocked and allowed tags (`JF MediaBrowser.Controller/Entities/InternalItemsQuery.cs` L525–550). Allowed libraries are applied in `LibraryManager.AddUserToQuery`: `TopParentIds` is set to the user's views, but **only when** the query has no `AncestorIds`, `ParentId`, `TopParentIds`, `ItemIds`, `OwnerIds` or channels (`JF Emby.Server.Implementations/Library/LibraryManager.cs` L2090–2121).

| Need | Current route | `userId` with an API key | Source |
|---|---|---|---|
| Continue watching (in progress) | `GET /UserItems/Resume?userId=&limit=&startIndex=&mediaTypes=Video&enableUserData=true` (old `/Users/{userId}/Items/Resume` is obsolete) | Required; without it, 404. Applies libraries (through the user's root children when `LatestItemExcludes` is set, otherwise `TopParentIds`), parental rating and tags. Sorted by `DatePlayed` descending, `IsResumable = true`. | `JF Jellyfin.Api/Controllers/ItemsController.cs` L921–1004, legacy L1027–1031 |
| Next episode | `GET /Shows/NextUp?userId=&limit=&enableResumable=&enableRewatching=&nextUpDateCutoff=` | Required; without it, 404 | `JF Jellyfin.Api/Controllers/TvShowsController.cs` L75–123 |
| Recently watched (finished) | `GET /Items?userId=&recursive=true&isPlayed=true&sortBy=DatePlayed&sortOrder=Descending&includeItemTypes=Movie,Episode&limit=` (`UserData.LastPlayedDate`, `PlayedPercentage` with `enableUserData=true`) | **Must** be passed. Without it, an API key gets the whole server with no user filtering or user data. | `ItemsController.cs` L171–274, L381–392 |
| New on the server | `GET /Items/Latest?userId=&limit=20&groupItems=true&includeItemTypes=` (old `/Users/{userId}/Items/Latest` is obsolete) | Required; without it, 404. Without `parentId` it uses the user's visible libraries minus `LatestItemExcludes`, and honours `HidePlayedInLatest`. Sorted by `DateCreated` descending; TV groups episodes by series (`ChildCount`). | `JF Jellyfin.Api/Controllers/UserLibraryController.cs` L527–605; `JF Emby.Server.Implementations/Library/UserViewManager.cs` L228–420 |
| One item | `GET /Items/{itemId}?userId=` | Required. Returns 404 if the item is not visible to that user (`IsVisibleStandalone`). | `UserLibraryController.cs` L82–108; `LibraryManager.cs` L1725–1738, L4132–4145 |

**Where `userId` does not fully apply:**

- `/Items` with no `userId` and an API key: `user` is null and the result is unfiltered (`ItemsController.cs` L263–274).
- `/Items` with `parentId`: for API keys the "is this library visible to the user" check is skipped explicitly (`ItemsController.cs` L341–349, comment "api keys can always access all folders"). A `parentId` also stops `AddUserToQuery` from adding the user's libraries. Passing `ids` (`ItemIds`) has the same effect. Parental rating and tags still apply.
- `/Items/Latest` with `parentId`: the parent is fetched with `GetItemById(parentId)` and no user check, and the DTOs are built with `skipVisibilityCheck: true` (`UserViewManager.cs` L271–292; `UserLibraryController.cs` L590–591).
- No endpoint checks that the target user is enabled, allowed remote access, or inside their access schedule when the caller is an API key (`DefaultAuthorizationHandler.cs` L51–56). Admin would have to check `Policy.IsDisabled` itself if it matters.

**Response shape.** `/UserItems/Resume`, `/Shows/NextUp` and `/Items` return `QueryResult<BaseItemDto>`, that is `{Items, TotalRecordCount, StartIndex}`, paged by `startIndex`/`limit`. `/Items/Latest` returns a bare array with no paging. A `BaseItemDto` has `Id`, `Name`, `Type`, `SeriesName`/`SeriesId`, `ParentIndexNumber`/`IndexNumber`, `ImageTags`, `SeriesPrimaryImageTag`, `UserData` and `ProviderIds` (TMDB/IMDb/TVDB ids, given `fields=ProviderIds`), which could link to Seerr title pages.

## 6. Posters

| Source | URL | Auth | Caching and sizes |
|---|---|---|---|
| Seerr results (TMDB) | `posterPath`/`backdropPath` is a TMDB path. Seerr's UI builds `https://image.tmdb.org/t/p/w300_and_h450_face{posterPath}` for cards and `w600_and_h900_bestv2` for detail pages (`SR src/components/TitleCard/index.tsx` L382; `SR src/components/TvDetails/index.tsx` L565) | None (public CDN) | Size is the path segment |
| Seerr image cache | `GET /imageproxy/tmdb/t/p/<size>/<file>` (and `/imageproxy/tvdb/…`); the UI rewrites `https://image.tmdb.org/` to `/imageproxy/tmdb/` when caching is on (`SR src/components/Common/CachedImage/index.tsx` L25) | None. Mounted outside `/api/v1`, with no `checkUser`, and cookies cleared (`SR server/index.ts` L266–268) | **404 unless `cacheImages` is on** (default off). Path segments are allow-listed. Sets `Cache-Control: public, max-age=<upstream max-age or 86400>` (`SR server/routes/imageproxy.ts` L44–100; `SR server/lib/imageproxy.ts` L338–343) |
| Jellyfin | `GET /Items/{itemId}/Images/Primary?tag=<ImageTags.Primary>&fillWidth=&fillHeight=&maxWidth=&quality=&format=` (for an episode, also the series poster via `SeriesId` + `SeriesPrimaryImageTag`) | **None.** The controller has no class-level `[Authorize]` and this action has none. The item is looked up with the caller's user id, which is empty for anonymous callers and API keys, so there is no visibility check (`JF Jellyfin.Api/Controllers/ImageController.cs` L42–43, L552–580; `LibraryManager.cs` L1725–1738, L4139–4142) | With `tag`: `Cache-Control: public, max-age=31536000, immutable` plus `ETag`, and 304 on a matching `If-None-Match`. Without `tag`: `public` plus `Last-Modified`. `Content-Disposition: attachment`, `Vary: Accept`. `quality` defaults to 100; the output format follows `format` or `Accept` (`ImageController.cs` L1879–1924, L2000–2070) |

All three can be fetched server-side by a Foyer image proxy without credentials. Item ids are unguessable GUIDs, but anyone with an id can fetch that item's images from Jellyfin regardless of library access. In the current deployment, a server-side fetch of Seerr's `/imageproxy` would pass through the reverse proxy's forward auth, because the bypass covers only `/api/*`. Fetching TMDB directly avoids that.

## Open questions

- Seerr's live settings (`defaultPermissions`, `defaultQuotas`, `cacheImages`, `csrfProtection`, `hideAvailable`, discover region) are not in the infra repo, so the Members' effective permissions and quotas were not confirmed. Imported users get the default permissions, which are REQUEST only unless changed.
- The `/Items` `parentId`/`ids` path was read, not tested. `QueryRecursive` and the item repository may filter further (for example by `IsVisible`). Treat the bypass as possible until it is checked against a live server.
- Whether TMDB's image CDN needs anything beyond a plain GET (rate limits, referrer rules) was not checked; Seerr fetches it with no credentials.
