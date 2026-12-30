# Backend HTTP API & Middleware Spec

Authoritative specification for `backend/internal/httpapi/`: middleware pipeline, authentication, CSRF, Upstash Redis rate limiting, security/cache/CORS headers, gzip compression, logging, watch-region resolution, and all 109 HTTP routes.

---

## 1. Middleware Pipeline (`backend/internal/httpapi/server.go`)

`Server.ServeHTTP` executes in this exact order on **every** incoming request:

1. **Request Context & Request ID (`logging.go`)**: `newRequestWriter` mints a 16-hex-char `X-Request-ID` (8 random bytes), sets response header `X-Request-ID`, and records method + sanitized path (query strings stripped; `/api/calendar/*` redacted to `/api/calendar/[token]`).
2. **Panic Recovery (`logging.go`)**: `defer w.recoverPanic()` re-panics `http.ErrAbortHandler`, logs any other panic at `ERROR` with stack trace + `request_id`, and writes `500 {"message":"Unexpected server error"}` if headers were not already sent.
3. **Security Headers (`security.go`)**: Unconditionally sets `X-Content-Type-Options: nosniff`, `Referrer-Policy: strict-origin-when-cross-origin`, `Permissions-Policy`, `Content-Security-Policy`, `X-Frame-Options: DENY`. Sets `Strict-Transport-Security: max-age=<HSTSMaxAgeSeconds>; includeSubDomains` only when `HSTSEnabled` AND (`r.TLS != nil` or trusted `X-Forwarded-Proto: https`).
4. **Default Cache Headers (`security.go`, `/api/*` only)**:
   - Watch providers `GET`/`HEAD` (`/api/media/*/watch-providers`):
     - With explicit non-empty `?region=`: `Cache-Control: public, max-age=60, s-maxage=300, stale-while-revalidate=600`, `Vary: Accept-Encoding`, `Expires: <+1m>`.
     - Without `?region=` (response depends on `CF-IPCountry` / `Accept-Language`): `Cache-Control: private, max-age=60`, `Vary: Accept-Encoding` (never cached in shared CDN caches).
   - Active announcements `GET`/`HEAD` (`/api/announcements/active`):
     `Cache-Control: public, max-age=60, s-maxage=120, stale-while-revalidate=300`, `Vary: Accept-Encoding`.
   - Other public catalog `GET`/`HEAD` (`/api/search/*`, `/api/people/*`, `/api/seo/render`, and `/api/media/*` **excluding** paths containing `/reviews`):
     `Cache-Control: public, max-age=60, s-maxage=300, stale-while-revalidate=600`, `Vary: Accept-Encoding`, `Expires: <+1m>`.
   - All other `/api/*` requests:
     `Cache-Control: no-cache, no-store, max-age=0, must-revalidate`, `Pragma: no-cache`, `Expires: 0`.
   - Individual handlers override where needed (`/api/seo/render` adds `stale-while-revalidate=86400`, `/api/calendar/{file}` sets `private, max-age=3600` + `ETag`, non-`/api/` SEO routes). Every error response replaces these with `Cache-Control: no-store` and no `Expires`.
5. **Origin Secret (`security.go`)**: When `APP_ORIGIN_SECRET` is set (production), a request whose `X-Origin-Secret` header does not match gets `403`, on every path. The Cloudflare Worker `quacktrack-api-proxy` adds the header, so this blocks callers that use the Cloud Run `run.app` URL to skip Cloudflare. Runs before rate limiting, so blocked requests cost no Redis calls. Unset locally, which turns the check off.
6. **CORS (`security.go`, `/api/*` only)**: Exact match of `Origin` against `CORSAllowedOrigins`. When matched, sets `Access-Control-Allow-Origin`, `Access-Control-Allow-Credentials: true`, and appends `Origin` to `Vary`. Matched `OPTIONS` preflights (`Access-Control-Request-Method` present) return `200 OK` immediately (before rate limiting and CSRF) with allowed methods `GET, POST, PUT, PATCH, DELETE, OPTIONS`, headers `Accept, Authorization, Content-Type, X-XSRF-TOKEN`, `Max-Age: 3600`.
7. **Rate Limiting (`rate_limit.go`)**: Checked **before** CSRF so invalid-CSRF floods still consume permits. Short-circuits with `429`.
8. **CSRF Verification (`csrf.go`)**: Checked on all non-safe `/api/*` requests. Short-circuits with `403`.
9. **Response Compression (`gzip.go`)**: When `Accept-Encoding` permits `gzip` (skipping `HEAD`/`OPTIONS`), wraps the response in a `sync.Pool`-backed `gzipResponseWriter` that buffers up to `1024` bytes (`gzipMinBytes`), compresses only compressible media types (`application/json`, `application/xml`, `text/*`, `text/calendar`, `image/svg+xml`, `*+json`, `*+xml`) once `>= 1 KiB`, skips `< 200`/`204`/`304`, appends `Vary: Accept-Encoding`, and weakens strong `ETag` values to `W/"..."`.
10. **Routing (`http.ServeMux`)**: Dispatches via Go 1.22+ method+pattern routing (109 routes).

---

## 2. Authentication, Sessions, Roles & CSRF

### Session Cookies & Sliding Expiry (`server.go`, `auth.go`)
- Cookie: `qt_session` (configurable), `Path=/`, `HttpOnly`, `Secure` (prod: `true`), `SameSite=Lax`, `MaxAge=SessionDays*86400`.
- `requireAuthenticatedUser(w, r)` resolves `App.Me(ctx, token)` and **re-issues `Set-Cookie`** on every authenticated request so browser cookie expiry slides with server-side `TouchSession` (DB writes throttled to once per hour per session). `handleMe` uses it too, so read-only visitors stay signed in.
- *Subtlety*: `handleUpdateMe`, `handleDeleteMe`, and `handleExportMe` pass the cookie token directly to `App.*` rather than calling `requireAuthenticatedUser`; DB sliding still runs, but `UpdateMe`/`ExportMe` do not re-emit `Set-Cookie` (and `DeleteMe` clears the cookie).
- `viewerIDOrNil(r)` resolves optional auth for public routes. Short-circuits immediately (`nil`, zero DB/service work) when the session cookie is missing or blank. Missing/invalid session (`HTTPError`) returns `nil` silently; unexpected non-`HTTPError` lookup errors (excluding `context.Canceled`) are logged at `ERROR` (`"viewer lookup failed"`) and return `nil`.
- **Account status**: Inactive, suspended, or banned accounts fail `App.Me` and `App.Login` with `401`. A suspension whose `suspended_until` has passed is lifted at login.
- **Email verification**: Never write-gated on any route; surfaced as `emailVerified: boolean`. `GET /api/auth/verify-email` redirects `302` to `<EmailVerificationFrontendBaseURL>/?emailVerification={success|failed|error}` (distinguishing bad links `failed` from logged server errors `error`).

### Authorization Helpers (`server.go`)
- `requireAdminUser`: requires `role` in `{"admin", "owner"}`, else `403 "Admin role is required"`. (`moderator` is rejected on `/api/admin/*`.)
- `requireOwnerUser`: requires `role == "owner"`, else `403 "Owner role is required"`. Used on `PATCH /api/admin/users/{userID}/role`.
- `withUser(require, handler)` applies one of the `require*User` helpers in `routes()` and passes the resolved `AuthUser` to the handler.
- `DELETE /api/posts/{postID}` and `DELETE /api/reviews/{reviewID}` use `requireAuthenticatedUser` and delegate author-or-staff (`moderator`, `admin`, `owner`) checks to `moderation.Service`.

### Double-Submit HttpOnly CSRF (`csrf.go`)
- `GET /api/auth/csrf` mints a 32-byte random token (`base64.RawURLEncoding`, 43 chars) — or **reuses** an existing valid 43-char `qt_csrf` cookie so multiple open tabs do not invalidate each other (malformed cookies are never echoed).
- Sets `HttpOnly` cookie `qt_csrf` (`MaxAge=86400`) and returns `{"headerName": "X-XSRF-TOKEN", "token": "<token>"}`.
- `checkCSRF` enforces header == cookie on **every** non-safe (`POST`, `PUT`, `PATCH`, `DELETE`) request under `/api/*` when `CSRFEnabled=true` — **no mutating `/api/*` route is exempt** (including login/register/logout/password reset). Failure returns `403` with `Cache-Control: no-store` and `"CSRF token is missing or invalid"`.

---

## 3. Rate Limiting (`backend/internal/httpapi/rate_limit.go`)

- **Shared Redis backend**: `github.com/redis/go-redis/v9` connecting to `UPSTASH_REDIS_URL` (`rediss://`) with fail-fast timeouts (`Dial: 2s`, `Read: 1s`, `Write: 1s`, `MaxRetries: -1`). Uses an atomic fixed-window Lua script (`INCR` + `PEXPIRE` on 1st hit; re-arms `PEXPIRE` if `PTTL < 0` so keys can never wedge). Closed cleanly via `Server.Close()`.
- **Circuit breaker & bounded fallback**: Three consecutive Redis errors (not counting requests the client cancelled) trip a 20-second `redisCircuitBreaker` so requests skip failing Redis round trips during outages. Any startup URL parse failure, disabled flag, open circuit, or runtime Redis error transparently falls back to an in-memory mutex-guarded fixed-window map capped at `10,000` buckets (`rateLimiterMaxBuckets`), sweeping expired entries every `256` calls and evicting oldest windows under floods.
- **Key format**: `qt:rate:<bucket>:<identity>`.
  - Session-keyed (`bySession: true`): `sess:<first 16 bytes of SHA-256(sessionCookie) as hex>` (avoids DB lookup while throttling; falls back to IP when signed out).
  - IP-keyed: `ip:<clientIP>` (`client_ip.go`; the `RemoteAddr` host unless `TrustForwardedHeaders=true`). `X-Forwarded-For` is read from the right because clients can forge everything left of what the proxies append: the last entry is used, or the one before it when the last is a Cloudflare edge and the request has no `CF-Worker` header (which Cloudflare adds to requests made by a Worker). The Cloudflare ranges are a constant copied from cloudflare.com/ips; update it if they change.
- **429 Contract**: Status `429`, `Retry-After: <ceil seconds, min 1>`, `Cache-Control: no-store`, standard JSON error envelope (`"Too many requests. Please try again later."`).

### Exact Bucket Table (Evaluated Top-to-Bottom in `rateLimitFor`)

`HEAD` counts as `GET`, because `ServeMux` runs the same handler for both.

| Order | Bucket | Identity | Default Limit | Matched Routes |
|---|---|---|---|---|
| 1 | `login` | IP | `10 / 300s` | `POST /api/auth/login` |
| 2 | `register` | IP | `5 / 300s` | `POST /api/auth/register` |
| 3 | `password` | IP | `5 / 900s` | `POST /api/auth/forgot-password`, `POST /api/auth/reset-password`, `GET /api/auth/verify-email` |
| 4 | `resend_verification` | IP | `3 / 900s` | `POST /api/auth/resend-verification-email` |
| 5 | `profile_upload` | Session (IP fallback) | `10 / 300s` | `POST /api/profile-media/*` |
| 6 | `import` | Session (IP fallback) | `30 / 60s` *(const)* | `POST /api/library/import` |
| 7 | `export` | Session (IP fallback) | `5 / 3600s` *(const)* | `GET /api/auth/me/export` |
| 8 | `calendar` | IP | `30 / 60s` *(const)* | `GET /api/calendar/*` |
| 9 | `admin` | Session (IP fallback) | `120 / 60s` | All methods on `/api/admin/*` |
| 10 | `write` | Session (IP fallback) | `60 / 60s` | Any non-safe method (`POST`, `PUT`, `PATCH`, `DELETE`) under `/api/*` except `/api/auth/logout` |
| — | *(unthrottled)* | — | — | `POST /api/auth/logout`, all other `GET`/`HEAD`/`OPTIONS`, non-`/api/` SEO routes |

---

## 4. JSON, Error, Logging & Watch-Region Conventions

- **Body limit**: `maxJSONBodyBytes = 1 << 20` (1 MiB) via `http.MaxBytesReader` -> `413 "Request body is too large"`. Malformed JSON -> `400 "Malformed JSON request"`.
- **Error envelope (`writeError` / `writeHTTPError`)**:
  ```json
  {"status": 400, "error": "Bad Request", "message": "...", "timestamp": "2026-12-04T00:00:00.000000Z"}
  ```
  Accepts `httpapi.HTTPError` or any domain error implementing `interface{ HTTPStatus() int; HTTPMessage() string }`. A malformed UUID in a path or body (Postgres `string_to_uuid` error) maps to `404 "Not found"`, and text Postgres cannot store, such as a NUL byte (`22021`), to `400 "Request contains invalid characters"`. All other errors map to `500 "Unexpected server error"` and are logged via `logServerError` (4xx responses are never logged; `context.Canceled` logs at `INFO`).
- **Watch region resolution (`watch_region.go`)**: Used by `GET /api/media/{mediaType}/{tmdbID}/watch-providers`. Normalizes to uppercase `^[A-Z]{2}$` and rejects Cloudflare pseudo-codes `"XX"` and `"T1"`. Precedence:
  1. `?region=` query param (always takes precedence over IP headers — client-saved region overrides geo even when `TMDB_WATCH_REGION_OVERRIDE=false`).
  2. `CF-IPCountry` header (only when `TrustForwardedHeaders=true`).
  3. `Accept-Language` header region subtag.
  4. `TMDB_WATCH_REGION` config value.
  5. Hardcoded `"US"`.

---

## 5. Complete API Route Inventory (109 Routes)

Auth legend: **Public** | **Public (token)** | **Optional auth** | **Auth** | **Author/Staff** | **Admin** (`admin`|`owner`) | **Owner**. Default response is `200 application/json` unless noted.

### Auth & Account (`auth.go`, `csrf.go`, `account_data.go`)
| Method | Path | Auth | Notes |
|---|---|---|---|
| `GET` | `/api/auth/csrf` | Public | Sets HttpOnly `qt_csrf` cookie, returns `{headerName, token}` |
| `POST` | `/api/auth/register` | Public | Sets `qt_session`; `409` on duplicate email/username |
| `POST` | `/api/auth/login` | Public | Sets `qt_session` |
| `POST` | `/api/auth/logout` | Public | `204`; clears `qt_session`; exempt from rate limit |
| `POST` | `/api/auth/forgot-password` | Public | `204` (silent on unknown email) |
| `POST` | `/api/auth/reset-password` | Public (token) | `204`; revokes all user sessions |
| `POST` | `/api/auth/resend-verification-email` | Auth | `204`; `400` if already verified |
| `GET` | `/api/auth/verify-email` | Public (`?token=`) | `302` to frontend `/?emailVerification={success\|failed\|error}` |
| `GET` | `/api/auth/me` | Auth | Slides `qt_session` cookie |
| `PATCH` | `/api/auth/me` | Auth | Updates bio (`<= 280` chars) |
| `DELETE` | `/api/auth/me` | Auth + password | `204`; deletes R2 media then DB user, clears `qt_session` |
| `GET` | `/api/auth/me/export` | Auth | JSON download (`Content-Disposition: attachment; filename="quacktrack-export-YYYY-MM-DD.json"`) |

### Catalog (`catalog.go`) — Public catalog `Cache-Control`
| Method | Path | Auth | Query Params / Notes |
|---|---|---|---|
| `GET` | `/api/search/multi` | Public | `?q=&page=1` |
| `GET` | `/api/media/trending` | Public | `?type=all` (`all`->`movie`), `window=week` (`day` or `week`, else `400`), `page=1` |
| `GET` | `/api/media/discover` | Public | `?type=&sort=popularity.desc&genre=&year=&page=1` |
| `GET` | `/api/media/{mediaType}/{tmdbID}/watch-providers` | Public | `?region=` optional; validates `movie`\|`tv` |
| `GET` | `/api/media/{mediaType}/{tmdbID}` | Public | Enriched with QuackTrack community ratings & movie `nextMovie` |
| `GET` | `/api/media/tv/{tmdbID}/specials` | Public | Season 0 detail |
| `GET` | `/api/media/{mediaType}/{tmdbID}/episodes` | Public | `?season=0` |
| `GET` | `/api/media/{mediaType}/{tmdbID}/seasons/{seasonNumber}/episodes/{episodeNumber}` | Public | Single episode detail |
| `GET` | `/api/people/{personID}` | Public | Person biography & combined credits |

### Library & Calendar (`library.go`, `account_data.go`)
| Method | Path | Auth | Query Params / Notes |
|---|---|---|---|
| `GET` | `/api/users/{username}/library` | Public | `?mediaType=&status=&inProgress=true` (`inProgress=true` returns `watching` entries and entries with an active season rewatch pass) |
| `GET` | `/api/users/{username}/library/counts` | Public | `?mediaType=` (required) |
| `GET` | `/api/users/{username}/library/page` | Public | `?mediaType=&status=&sort=default&direction=desc&page=0&size=50` |
| `GET` | `/api/library/airing-soon` | Auth | Next upcoming episode per `watching` TV show |
| `POST` | `/api/library/import` | Auth | Batch import (max 25 items / 3000 episodes) |
| `GET` | `/api/library/calendar-feed` | Auth | `{enabled, createdAt}` |
| `POST` | `/api/library/calendar-feed` | Auth | Creates/rotates token; returns `{path: "/api/calendar/<token>.ics"}` |
| `DELETE` | `/api/library/calendar-feed` | Auth | `204`; disables feed |
| `GET` | `/api/calendar/{file}` | Public (`<token>.ics`) | `text/calendar; charset=utf-8`, `Cache-Control: private, max-age=3600`, `ETag` (`304` on `If-None-Match`) |
| `GET` | `/api/library/{mediaType}/{tmdbID}` | Auth | `?variant=main` |
| `GET` | `/api/library/{mediaType}/{tmdbID}/following` | Auth | Followed active public users' statuses and nullable scores for this title (`?variant=main`, max 50) |
| `PUT` | `/api/library/{mediaType}/{tmdbID}` | Auth | `?variant=main` |
| `DELETE` | `/api/library/{mediaType}/{tmdbID}` | Auth | `204`; `?variant=main` |
| `POST` | `/api/library/{mediaType}/{tmdbID}/favorite` | Auth | `?variant=main`; creates `planning` entry if absent |
| `POST` | `/api/library/{mediaType}/{tmdbID}/rewatches` | Auth | Movie-only completed rewatch pass |
| `POST` | `/api/library/{mediaType}/{tmdbID}/mark-next-episode` | Auth | `?variant=main`; `200` if marked, `204` if nothing unwatched |
| `GET` | `/api/library/{mediaType}/{tmdbID}/next-episode` | Auth | `?variant=main` |
| `GET` | `/api/library/{mediaType}/{tmdbID}/episodes` | Auth | `?season=0&variant=main` |
| `PUT` | `/api/library/{mediaType}/{tmdbID}/episodes/{seasonNumber}` | Auth | Batch watch toggle (`?variant=main`) |
| `PUT` | `/api/library/{mediaType}/{tmdbID}/episodes/{seasonNumber}/{episodeNumber}` | Auth | Single episode watch toggle (`?variant=main`) |
| `GET` | `/api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}` | Auth | `?variant=main` |
| `PUT` | `/api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}` | Auth | Upsert season status/score/override dates (`?variant=main`) |
| `GET` | `/api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}/rewatch` | Auth | `?variant=main` |
| `POST` | `/api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}/rewatch/start` | Auth | `?variant=main` |
| `PUT` | `/api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}/rewatch/episodes/{episodeNumber}` | Auth | `?variant=main` |
| `PUT` | `/api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}/rewatch/episodes` | Auth | Batch rewatch toggle (`?variant=main`) |

### Reviews (`reviews.go`)
| Method | Path | Auth | Notes |
|---|---|---|---|
| `GET` | `/api/media/{mediaType}/{tmdbID}/reviews` | Optional auth | `?variant=main&target=media&season=&episode=&sort=top&page=0&size=20` (`no-store`); `mine=true` returns only the signed-in viewer's own review of the target, as a page of 0 or 1 |
| `PUT` | `/api/media/{mediaType}/{tmdbID}/reviews` | Auth | Upsert own review (`?variant=main&target=media&season=&episode=`) |
| `GET` | `/api/reviews/{reviewID}` | Optional auth | Single review detail |
| `DELETE` | `/api/reviews/{reviewID}` | Author/Staff | `204`; JSON body required, both fields of `{reason, warnUser}` optional (`{}` is enough); `403` when `warnUser` targets someone the actor does not outrank |
| `PUT` | `/api/reviews/{reviewID}/vote` | Auth | `{vote: "upvote" \| "downvote"}` |
| `DELETE` | `/api/reviews/{reviewID}/vote` | Auth | `204` |
| `GET` | `/api/users/{username}/reviews` | Optional auth | `?page=0&size=20` |

### Users, Social, Feed & Notifications (`users.go`, `feed.go`, `notifications.go`)
| Method | Path | Auth | Notes |
|---|---|---|---|
| `GET` | `/api/users` | Public | `?q=` (min 2 chars, max 12 results) |
| `GET` | `/api/users/{username}` | Optional auth | Profile + stats + `isFollowing`/`isSelf` |
| `GET` | `/api/users/{username}/following` | Public | Up to 12 summaries |
| `GET` | `/api/users/{username}/followers` | Public | Up to 12 summaries |
| `POST` | `/api/users/{username}/follow` | Auth | Idempotent |
| `DELETE` | `/api/users/{username}/follow` | Auth | Idempotent |
| `GET` | `/api/feed` | Optional auth | `?scope=following\|global&page=0&size=20&types=status,review,post`; no `types` means all, an empty one means none |
| `POST` | `/api/feed` | Auth | `201 Created`; manual post (`<= 280` runes) |
| `GET` | `/api/posts/{postID}` | Optional auth | Single post |
| `DELETE` | `/api/posts/{postID}` | Author/Staff | `204`; same JSON body as review deletion; rejects generated activity posts |
| `PUT` | `/api/posts/{postID}/like` | Auth | Idempotent; triggers one `post_liked` notification per user and post, even after unliking |
| `DELETE` | `/api/posts/{postID}/like` | Auth | Idempotent |
| `GET` | `/api/posts/{postID}/comments` | Public | `?page=0&size=20&sort=oldest\|recent` |
| `POST` | `/api/posts/{postID}/comments` | Auth | `201 Created`; optional `parentCommentId` |
| `GET` | `/api/notifications` | Auth | `?page=0&size=10` (includes `unreadCount`) |
| `GET` | `/api/notifications/unread-count` | Auth | `{unreadCount}` |
| `PATCH` | `/api/notifications/{notificationID}/read` | Auth | `204` |
| `PATCH` | `/api/notifications/read-all` | Auth | `204` |

### Collections, Profile Media, Recommendations, Reports & Announcements
| Method | Path | Auth | Notes |
|---|---|---|---|
| `GET` | `/api/users/{username}/collections` | Optional auth | User's collections |
| `GET` | `/api/users/{username}/collections/{slug}` | Optional auth | Collection detail |
| `GET` | `/api/collections` | Auth | Viewer's collections (`?mediaType=&tmdbId=&mediaVariant=main`) |
| `POST` | `/api/collections` | Auth | `201 Created` |
| `PATCH` | `/api/collections/{collectionID}` | Auth | Update name/description (recomputes slug) |
| `DELETE` | `/api/collections/{collectionID}` | Auth | `204` |
| `POST` | `/api/collections/{collectionID}/items` | Auth | Adds item + ensures `planning` library entry |
| `DELETE` | `/api/collections/{collectionID}/items/{itemID}` | Auth | `204` |
| `PUT` | `/api/collections/{collectionID}/items/order` | Auth | Exact permutation `{itemIds: [...]}` |
| `POST` | `/api/profile-media/upload` | Auth | Presigned R2 PUT URL for `avatar` or `banner` |
| `POST` | `/api/profile-media/complete` | Auth | Verifies R2 HEAD metadata, updates URL, deletes old object |
| `GET` | `/api/recommendations/browse` | Auth | `{generatedAt, recommendedForYou, peopleYouFollowWatched}` |
| `POST` | `/api/recommendations/events` | Auth | `204`; single telemetry event |
| `POST` | `/api/recommendations/events/batch` | Auth | `204`; batched telemetry events (`{events: [...]}` up to 50 items) |
| `POST` | `/api/reports` | Auth | `204`; report `post`, `review`, `comment`, or `user` |
| `GET` | `/api/announcements/active` | Public | `?placement=home\|social`; `public, max-age=60, s-maxage=120` |

### Admin (`admin.go`, `announcements.go`)
| Method | Path | Auth | Notes |
|---|---|---|---|
| `GET` | `/api/admin/stats` | Admin | `?period=lifetime\|365d\|30d\|7d` |
| `GET` | `/api/admin/report-groups` | Admin | `?status=&targetType=&page=0&size=20` |
| `POST` | `/api/admin/report-groups/action` | Admin | `204` |
| `GET` | `/api/admin/users/lookup` | Admin | `?identifier=` (email or username) |
| `POST` | `/api/admin/users/{userID}/warn` | Admin | `204` |
| `POST` | `/api/admin/users/{userID}/suspend` | Admin | `204`; optional future `suspendedUntil` |
| `POST` | `/api/admin/users/{userID}/ban` | Admin | `204` |
| `POST` | `/api/admin/users/{userID}/clear-restriction` | Admin | `204` |
| `POST` | `/api/admin/users/{userID}/anonymize-after-ban` | Admin | `204`; banned accounts only |
| `PATCH` | `/api/admin/users/{userID}/role` | **Owner** | `204`; target role `user`\|`moderator`\|`admin` |
| `GET` | `/api/admin/announcements` | Admin | All statuses |
| `POST` | `/api/admin/announcements` | Admin | `201 Created`; `scheduled` requires `startsAt` |
| `PATCH` | `/api/admin/announcements/{announcementID}` | Admin | Partial update |
| `POST` | `/api/admin/announcements/{announcementID}/publish` | Admin | Sets `status=published`, clears `unpublishedAt` |
| `POST` | `/api/admin/announcements/{announcementID}/unpublish` | Admin | Sets `status=unpublished` |
| `GET` | `/api/admin/audit-log` | Admin | `?actionType=&targetType=&page=0&size=25` |
| `POST` | `/api/admin/recommendations/refresh-neighbors` | Admin | Calls `public.refresh_recommendation_item_neighbors()` |

### SEO & Sitemaps (`seo.go`)
| Method | Path | Auth | Notes |
|---|---|---|---|
| `GET` | `/api/seo/render` | Public | `?path=`; JSON + `ETag` (`304` on match); `s-maxage=<SEOCacheSeconds>, stale-while-revalidate=86400` |
| `GET` | `/robots.txt` | Public | `text/plain` + `ETag` (`304`) |
| `GET` | `/sitemap_index.xml` | Public | `application/xml` + `ETag` (`304`) |
| `GET` | `/{seoFile}` | Public | `sitemap.xml`, `sitemap_pages.xml`, `sitemap_{movies,tv,users,reviews,collections}_<N>.xml`; else `404` |
