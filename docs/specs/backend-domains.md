# Backend Domain Services & Postgres Store Spec

Authoritative reference for the 22 Go packages under `backend/internal/` outside `config` and `httpapi` (17 domain/integration packages + `postgres` + the shared `paging`, `timefmt`, and `ttlcache` helpers + the test-only `testutil` helper; `config` and `httpapi` are documented in [`architecture.md`](architecture.md) and [`backend-api.md`](backend-api.md)): domain invariants, algorithms, `*postgres.Store` patterns, and Go test conventions.

---

## 1. Cross-Package Architecture Patterns

- **Dependency direction**: `httpapi` imports domain packages (`library`, `reviews`, `collections`, etc.); domain packages do **not** import `httpapi` (except `app`, which uses `httpapi` request/response DTOs and `httpapi.NewHTTPError`).
- **Package-local HTTP errors**: 12 domain packages (`library`, `reviews`, `collections`, `feed`, `notifications`, `profilemedia`, `recommendations`, `reports`, `moderation`, `admin`, `announcements`, `seo`) define `HTTPError{Status, Message}` in `errors.go` implementing `HTTPStatus() int` and `HTTPMessage() string` so `httpapi.writeError` maps them automatically without circular imports. `catalog` uses `APIError` and `NotFoundError` with the same interface; `calendar` exposes sentinel `ErrFeedNotFound`.
- **Shared paging (`paging/`)**: `Page[T]` JSON envelope (aliased as each package's `PagedResponse`), `Clamp` (caps the page at `1,000,000` so offsets cannot overflow), `New`, and `Window`. Per-package default/max sizes stay with the callers.
- **Unified Postgres store + in-memory test doubles**:
  - Production wires a single `*postgres.Store` (`backend/internal/postgres/`) satisfying all **16** domain store interfaces structurally.
  - 11 domain packages (`app`, `library`, `reviews`, `collections`, `feed`, `notifications`, `recommendations`, `reports`, `moderation`, `admin`, `announcements`) ship thread-safe `memory_store.go` implementations for zero-infra unit tests. The remaining packages (`calendar`, `profilemedia`, `seo`, `catalog`, `email`) use inline fakes or custom `http.RoundTripper` doubles in `*_test.go`.

---

## 2. Domain Packages

### `internal/auth/` (`password.go`, `token.go`)
- `HashPassword(password, pepper)`: computes `base64.RawURLEncoding(SHA-256(pepper || 0x00 || password))` to avoid bcrypt's 72-byte truncation limit, hashes with `bcrypt.DefaultCost`, and prefixes with `"{qt-sha256-bcrypt}"`.
- `CheckPassword(password, storedHash, pepper)`: verifies `{qt-sha256-bcrypt}` hashes against the SHA-256 prehash; falls back to legacy unprefixed `bcrypt(password + pepper)`.
- `NewToken()` / `HashToken(token)`: the opaque-token format (32 random bytes, `base64.RawURLEncoding`; stored as `base64.RawURLEncoding(SHA-256(token))`) shared by session, reset, verification, calendar feed, and CSRF tokens (CSRF tokens are not stored).

### `internal/app/` (`service.go`, `memory_store.go`)
- **Sentinel errors** (preserve 500 on DB outage instead of 401/400/404): `ErrUserNotFound`, `ErrSessionNotFound`, `ErrCredentialNotFound`, `ErrPasswordResetTokenNotFound`, `ErrEmailVerificationTokenNotFound`.
- **Registration**: normalizes email (lowercase/trim) and username (collapses internal whitespace, `3..30` characters from `[A-Za-z0-9_. ]`), and rejects a bad username or email format with `400` using the signup page's patterns; requires `AgeConfirmed == true`, `AcceptedTerms == true`, and strong password (`8..120` characters with upper, lower, digit, and non-alnum symbol); creates `role="user"`, `account_status="active"`, `profile_visibility="public"`; runs verification-token creation + best-effort email send (`_ = ...`) and initial session creation concurrently after user insert.
- **Login & Sessions**: rejects password length `< 8 || > 120`, missing user, `!IsActive || AccountStatus != "active"`, or mismatch with `401 "Invalid credentials"`. Session tokens are 32 random bytes (`base64.RawURLEncoding`) stored as `base64.RawURLEncoding(SHA-256(token))`. `FindUserBySessionHash` returns `last_seen_at` so `authenticatedUser` skips the `TouchSession` write entirely when `last_seen_at` is `< 1h` old (throttling sliding DB writes to once per hour per session without an extra query).
- **Password Reset**: `RequestPasswordReset` silently returns `nil` on unknown email (no user enumeration) and propagates `EmailSender` errors. `ResetPassword` validates password match/strength, unused & unexpired token, upserts credential, marks all user reset tokens used, and revokes all user sessions.
- **Email Verification**: `VerifyEmail` is idempotent (returns `nil` immediately if already verified before checking token expiry/use), marks user verified, and marks all user verification tokens used. `ResendVerificationEmail` rejects already-verified users with `400`.
- **Profile & Social**: bio trimmed (`<= 280` characters); user search matches the text literally and requires `>= 2` chars (limit `12`); follower/following lists cap at `12`; self-follow rejected (`400`); `toProfileResponse` fetches `ProfileStats` and `IsFollowing` concurrently.
- **Critic badge**: `users.is_critic` is returned as `isCritic` on the signed-in user, profiles, review authors, and feed and comment actors. It is cosmetic, separate from `role`, and has no write endpoint.
- **Export (`ExportMe`)**: wraps `store.ExportUserData` sections with `{"format":"quacktrack-export","version":1,"exportedAt":...}`.
- **Deletion & Ban Purge Order Invariant**: `DeleteMe` (requires password confirmation) and `PurgeExpiredBans` (batch size `50`) pass `ctx` into `ProfileMedia.DeleteUserMedia` and delete R2 profile media **before** deleting the `public.users` row so object-storage failures remain retryable.

### `internal/catalog/` (`client.go`, `service.go`, `media_refresh.go`, `search.go`, `match.go`, `watch_providers.go`)
- **TMDB Gateway (`client.go`)**: 10s HTTP timeout, pooled transport (`MaxIdleConnsPerHost: 32`), manual gzip handling, Bearer auth. Maps TMDB 404 -> 404; 401/403/429/5xx -> 502 with a generic message; other 4xx -> 400. Unsupported media types and trending windows are rejected with 400 before any TMDB call. Bounded in-memory TTL + singleflight caches (`internal/ttlcache/`, shared with `recommendations` and `seo`, coalescing concurrent identical lookups) cache detail/season/episode/trending/discover/search/person/watch-provider/collection payloads with short TTLs; optional `WithCommunityStats` enriches QuackTrack ratings and `WithMediaCacheRefresher` best-effort syncs existing `public.media` rows (`title`, `release_date`, `release_year`, `poster_path`, `backdrop_path`, `rating_10`, `vote_count`, `runtime_minutes`, `is_adult`, `genres`) on detail/specials fetches (deduplicated 15m in memory) plus batched `poster_path`/`backdrop_path` updates on `Trending`/`Discover`/`SearchMulti`.
- **Stale-media background refresh (`media_refresh.go`)**: `RefreshStaleMedia` refreshes up to `40` `public.media` rows whose `metadata_synced_at` is `NULL` or older than `7d`, or whose `vote_count` is `NULL` (rows stored before votes, runtime, and the adult flag were saved; every refresh sets it, so each counts as stale once), via bounded concurrency (`4`) using lightweight `MediaMetadata`/`SpecialsMetadata`, updating posters/metadata in place (`SyncMediaAndMarkChecked`), marking 404 titles checked (`MarkMediaMetadataSynced`), and halting early on TMDB `429`.
- **Lighter detail variants**: `MediaMetadata` skips credits/recommendations/collection fetches (used by `library` release-date & airing checks, including `NextEpisodeToAir.AirDate`); `MediaDetailWithoutCollection` skips collection fetches (used by `seo` snapshots); full `MediaDetail` fetches community stats and movie collection parts concurrently.
- **Discover guards**: `vote_average.*` enforces `vote_count.gte=200` and `<release_date>.lte=<today UTC>`; release-date desc sorts enforce `<= today UTC`.
- **Multi-search rewriting & reranking (`search.go`)**: Page 1 fans out up to `4` concurrent variants (literal, abbreviation expansions like `dr`/`st`/`vs`, space-collapsed, contractions, NFD-normalized). Deduplicates `movie`/`tv`/`person`; keeps primary hits + variant hits with similarity `>= 0.3` (exact match `1.0`, else max of bigram Dice and prefix/substring length-ratio floors); ranks by `similarity + 0.15 * log1p(popularity)/log1p(maxPopularity)` and keeps every primary hit plus at most `20` variant hits. Pages `> 1` pass through unmodified.
- **Import matching (`match.go`)**: `FindByIMDbID` prefers `movie_results[0]` then `tv_results[0]`. `MatchTitle` requires a **unique** exact normalized title match (`len == 1`, year tolerance `±1`), retrying without year filter if empty.
- **Specials & Sequels (`service.go`)**: `MediaDetail` strips Season 0 from `Seasons` and exposes it on `Specials`, extracts deduplicated `Director` crew credits into `Directors` (capped at `12`), caps cast at `12`, prefers `US` certification, and sets movie `NextMovie` from TMDB collection parts. `SpecialsDetail` returns `404` if Season 0 is absent and constructs `<ParentTitle>: Specials` (`MediaVariant: "specials"`, `SeasonCount: 1`). `PersonDetail` merges deduplicated `Director` crew credits with cast credits (placing directed credits first when `KnownForDepartment == "Directing"`).
- **Watch providers (`watch_providers.go`)**: Returns sorted `flatrate` providers for the resolved region. Includes a Middle East Disney+ supplement for 12 regions (`AE, BH, EG, IQ, JO, KW, LB, OM, PS, QA, SA, YE`) drawing from reference regions when absent in TMDB's regional payload.

### `internal/library/` (`service.go`, `batch.go`, `import.go`)
- **Valid states**: `status` in `{"watching","completed","planning","paused","dropped"}`; movies forbid `"watching"`. `variant`: `"main"` or `"specials"` (TV-only; maps season numbers to `0`). Scores are rounded to 1 decimal; anything outside `0..10` is a `400` (the importer drops it instead). A season's explicit status decides whether it is complete; the watched episode count only counts for seasons without a status.
- **Batched reads & writes (`batch.go`, `postgres/library_batch.go`)**: `library.Store` includes set-based methods, which `MemoryStore` also implements so offline tests run the production service path: SQL `GROUP BY` status counts (`CountEntriesByStatus`), joined `ListEntriesWithMedia` (supporting `?inProgress=true` for `watching` + active rewatch passes), SQL-sorted/paginated `PageEntriesWithMedia`, 1-round-trip `pgx.Batch` `BatchEnrichEntries` (eliminating per-entry season/episode/rewatch N+1 queries), and bulk `unnest` writes for batch episode progress (`SaveEpisodeProgressBatch`) and rewatch episodes (`SaveRewatchEpisodeProgressBatch`).
- **Status inference**: When `UpsertItem` omits `status` and supplies `score`, movies default to `"completed"` and TV defaults to existing status or `"watching"`.
- **Release-date gating (UTC today)**:
  - **Rating**: movies/TV require `ReleaseDate <= todayUTC`; specials/seasons require `season.AirDate <= todayUTC` or at least one aired episode. Catalog errors propagate.
  - **Completing**: movies require `ReleaseDate <= todayUTC`; TV requires status `"ended"` or `"canceled"`; seasons require every episode in the season to have aired. Catalog errors gracefully skip the check.
  - **Marking episodes**: rejects blank/future `AirDate` (`400` on single toggle; appended to `RejectedEpisodeNumbers` on batch endpoints). The entry moves to `watching` only when an episode actually changes, and unwatching an episode moves its completed season back to `watching`.
- **Editable watch dates**: `UpsertItem` auto-fills `StartedAt` on `watching` and `CompletedAt` on `completed` (clamping `StartedAt <= CompletedAt`), clearing `CompletedAt` on non-completed statuses. `UpsertSeasonEntry` supports `StartedAtOverride` / `CompletedAtOverride` overriding episode-derived dates (clamping `StartedAtOverride <= CompletedAtOverride`).
- **Auto-completion cascades**: Moving a TV entry to `completed` silently marks every episode of every season `> 0` (or season `0` for `specials`) watched without spamming activity posts; episodes that were already watched keep their dates. Completing a season cascades to `maybeCompleteShow` if the show has ended and all seasons `> 0` are complete (or season `0` for `specials`).
- **Activity coalescing**: `createEpisodeRangeActivity` merges `episode_watched`/`episode_rewatched` posts for the same entry & season within **2 minutes** via `store.UpsertEpisodeRangeActivity` (serialized in Postgres with `pg_advisory_xact_lock`). Single-episode watch suppresses the episode post if that episode triggers season completion; batch watch emits the episode range post first. A range list that would exceed the 280-character post limit becomes an episode count.
- **Rewatch passes**:
  - Movies: `LogMovieRewatch` requires `status == "completed"`, creates completed `scope="movie"` pass + `movie_rewatched` activity.
  - TV Seasons: `StartSeasonRewatch` requires completed season, reuses or creates active `scope="season"` pass. When all aired episodes of the season are marked watched on the active pass, auto-completes the pass, emits `season_rewatched`, and emits `show_rewatched` when the show-wide rewatch count (`min` completed pass count across seasons `> 0`) advances.
  - Library lists and the item endpoint report a TV show's `rewatches` as the sum over its seasons.
- **Airing soon vs Calendar**: Loads only `watching` TV rows (`ListWatchingTVMedia`), leaves out specials entries, concurrently inspects up to `8` shows using `MediaMetadata`, skips ended/canceled shows, and uses `NextEpisodeToAir.AirDate` as a fast path for `AiringSoon` (skipping full season fetches when the next episode's date is already known). `AiringSoon` collects `1` upcoming episode per show; `UpcomingEpisodes` (for iCal) collects up to `30` per show.
- **Batch import (`import.go`)**: Limits `25` items and `3000` episodes per request. Resolves up to `4` items concurrently against TMDB while applying DB mutations in input order. Never emits feed activities; never overwrites existing entries, except that a non-completed TV show gains missing episodes and a `watching` one can become completed. Entry, season and episode dates use the item's `watchedAt`. Resolution order: `(MediaType + TMDBID)` -> `IMDbID` -> `(MediaType + Title + Year)`. Unreleased titles forced to `"planning"`; Season 0 episodes skipped on main show import.

### `internal/reviews/` (`service.go`)
- One live review per `(user, media, targetType, season, episode)` via upsert. `maxReviewLength = 5000` characters; optional `sentiment` (`bad`, `meh`, `good`).
- `TargetType`: `"media"` (default), `"season"` (TV-only, `season >= 0`), `"episode"` (TV-only, `season >= 0`, `episode > 0`). For `variant == "specials"`, non-nil `seasonNumber` is forced to `0`. Media rows are created through `library.ResolveOrCreateMedia`, which rejects movie specials with `400`.
- `validateTargetExists` checks TMDB target existence (returns `404` if missing) — **does not** check release dates (frontend disables/hides composers for unreleased targets; backend release gating lives in `library`).
- Ranking & pagination: `"recent"` sorts by `UpdatedAt` desc; default `"top"` sorts by 95% **Wilson lower bound** (`z = 1.96`), tie-broken by `UpvoteCount` desc then `UpdatedAt` desc. Postgres executes both Wilson ranking and `LIMIT/OFFSET` pagination directly in SQL (`ListReviewPageByTarget`, `ListReviewPageByUser`) instead of loading all reviews into Go.
- Voting: `"upvote"` / `"downvote"`, self-voting forbidden (`400`); Postgres persists votes atomically in a single CTE statement (`SetReviewVote`).
- `review_published` activity is created **only on initial creation**, not edits.

### `internal/collections/` (`service.go`)
- Name `<= 80` runes, description `<= 500` runes, `slugify` (NFD + lowercase ASCII hyphenated, plus a short name hash when the name has no Latin letters; unique per user -> `409` on conflict; recomputed only when the name changes), `previewLimit = 3`.
- Ownership check returns `404` if missing, `403` if owned by someone else.
- List endpoints load only the first `previewLimit` media rows per collection instead of every item across all collections; Postgres batch lookups use sargable `= any($1::uuid[])` predicates.
- **Side effect on `AddItem`**: if the user has no library entry for that title, automatically creates a `"planning"` library entry and emits a `status_changed` activity (1-statement CTE).
- `ReorderItems`: requires `itemIds` to be an exact permutation of the collection's items (`0..n-1`); persisted in one `UPDATE ... FROM unnest(...)` query.

### `internal/feed/` & `internal/notifications/`
- **Feed (`feed/service.go`)**: Manual posts `<= 280` runes; comments `<= 1000` runes; previews `<= 160` runes (`…`, dropping a `||spoiler||` cut short). Type filter tokens: `all`, `status`, `review`, `post` (none recognized = empty page without querying the DB; the HTTP handler passes `all` when the parameter is missing). Signed-out `scope=following` returns an empty page without querying the DB. Feed paging avoids `COUNT(*)` (`Last = len(items) < size`) and pushes `LIMIT/OFFSET` inside a CTE before joining actor/media/counts so only the visible page is enriched.
- **Notifications**: Likes emit `post_liked` only when newly inserted and the same notification does not already exist. Comments emit `post_commented` (to post author unless author is commenter or already the reply target) and `comment_replied` (to parent comment author unless self). A failed insert is logged and never fails the like or comment. `ListNotifications` defaults to `size=10` (max `50`) and embeds `UnreadCount`.

### `internal/profilemedia/` (`service.go`, `r2.go`)
- Slots: `"avatar"` (default max `2 MiB`), `"banner"` (default max `5 MiB`). Allowed MIME types: `image/webp` (`.webp`), `image/png` (`.png`), `image/jpeg` (`.jpg`).
- Managed object key format: `users/<userID>/profile/<slot>/<uuid>.<ext>`.
- **Hand-rolled AWS SigV4 (`r2.go`)**: dedicated 10s pooled `http.Client`, signs presigned `PUT` (`content-length;content-type;host`, so storage only accepts the declared size and type, `UNSIGNED-PAYLOAD`, path-style `/<bucket>/<key>`), signed `HEAD` (`ObjectMetadata`), and signed `DELETE` (propagating request `ctx`).
- `CompleteUpload`: validates key prefix & UUID, verifies object via R2 `HEAD` (existence, exact MIME match, size bounds), persists `publicBaseURL + "/" + objectKey`, and deletes the previous managed object. An upload that fails the size or type check is deleted too. These deletions survive a client disconnect, and a failure is logged without failing the request. `DeleteUserMedia` removes managed avatar/banner objects concurrently.

### `internal/recommendations/` (`service.go`, `candidate_provider.go`)
- **Cache & coalescing**: 12-hour TTL (`cacheTTL`), keyed by `taste_fingerprint` (library count + max `updated_at`) and `follow_fingerprint` (computed via lateral per-followee index-only scan). When a TMDB fallback request fails, the remaining sources are used and cached for only 10 minutes (`incompleteCacheTTL`). Per-user singleflight in `Browse` (`ttlcache.GetOrLoad` with a TTL of 0 and a 30s limit) coalesces concurrent cold refreshes for the same user, and `globalMean` is cached in memory for 30 minutes. Even on cache hit, dynamically filters out `hide`/`not_interested` events from the last **180 days** (the 500-row history limit applies to impressions only).
- **Hybrid v1 pipeline**:
  1. **Taste weights**: `LoadRecommendationTasteAndLibrary` loads taste profile + excluded library keys in one query; sums `scoreSignal` (`>=9:+4`, `>=7:+2.5`, `>=6:+1`, `<=4:-3`, `<=5.5:-1`), `statusSignal` (`completed:+1.5`, `watching:+1`, `planning:+0.5`, `dropped:-2`), and `Favorite:+4.0` per genre (clamped `>= 0`). Any genre from a `dropped` or `score <= 4` item enters `suppressedGenres`; candidates whose genres are **all** suppressed are excluded.
  2. **Candidate pools (personal)**:
     - Content: up to `320` local catalog items matching top `5` genres (or top `80` popular items for cold-start users), backed by dedicated partial rank and GIN genre indexes.
     - Collaborative: up to `80` item-KNN neighbors from `public.recommendation_item_neighbors` seeded via a static `unnest($1::text[], $2::bigint[])` join on `(media_type, tmdb_id)` (library + positive telemetry events `open`, `add_to_library`, `favorite`), excluding the user's own and rejected titles in SQL.
     - TMDB fallback: triggered when `len(personalPool) < 18`; discovers across top 3 genres × `{movie, tv}` (or popular if cold-start), tagging every 6th item as `exploration: true`.
  3. **Social pool (`followed_watched`)**: positively engaged `main` entries from followed users, normalized to `min(1, rawSocialScore/600)`.
  4. **Hybrid score**:
     ```text
     100 * (0.38*taste + 0.27*collaborative + 0.17*quality + 0.10*social + 0.05*freshness + 0.03*exploration)
     - lowConfidencePenalty - impressionFatiguePenalty
     ```
     - Bayesian quality: `(v/(v+250))*rating10 + (250/(v+250))*globalMean` divided by 10.
     - Low-confidence penalty: `<=0` votes `-7`, `<25` `-4`, `<75` `-2`.
     - Impression fatigue (30d window): first `2` impressions free, then `-1.5` each up to `-6.0` (waived if user engaged).
  5. **Diversity reranking (top 10)**: deterministic tie-break `(score desc, MediaType asc, TMDBID asc)`; Pass 1 enforces max `3`/primary genre, max `7`/media type (when mixed), max `6`/source type; Pass 2 relaxes to primary genre cap; Pass 3 fills remainder; guarantees at least 1 `exploration` item if one scores `>= 0.85 * cutoff`. Persisted via 1-batch `ReplaceRecommendationCache` (`unnest` bulk insert inside a transaction).
- **Events (`RecordEvent`, `RecordEventsBatch`)**: validates `eventType` (`impression`, `open`, `add_to_library`, `favorite`, `hide`, `not_interested`), `tmdbId > 0`, `rank > 0`; `RecordEventsBatch` accepts up to `50` events per request and bulk-inserts via `unnest` (`SaveRecommendationEventsBatch`); deduplicates `impression` events sharing `(user_id, request_id, media_type, media_variant, tmdb_id, rank)`. A `requestId` that is not a UUID is dropped and the event is kept.

### `internal/reports/`, `internal/moderation/`, `internal/admin/`, `internal/announcements/`
- **Reports**: targets `post`, `review`, `comment`, `user`; reason `1..1000` runes; forbids self-reports and reporting generated activity posts; duplicate open reports deduplicated in Postgres.
- **Moderation (`moderation/service.go`)**:
  - Handles post & review soft-deletions (`DELETE /api/posts/{id}`, `DELETE /api/reviews/{id}`). Generated posts cannot be deleted.
  - **Self-delete**: reason optional (`<= 1000` characters), no notification, no warning/escalation.
  - **Staff delete** (`moderator`, `admin`, `owner`): `warnUser` requires outranking the author (`RoleRank`), checked before anything is deleted; reason required (`1..1000` characters); always creates `post_deleted`/`review_deleted` notification; if `warnUser == true`, records warning, best-effort emails user (failures are only logged), and **auto-escalates** (the deletion, notification, warning and sanction commit in one `ModerationTx`; emails go out afterwards):
    - `>= 3` warnings -> suspend for `ModerationSuspensionDays` (default 7d) + revoke sessions + email, unless the user is already banned or suspended for longer.
    - `>= 5` warnings -> ban with `ModerationBanAppealDays` (default 30d) deletion deadline + revoke sessions + email.
- **Admin (`admin/service.go`)**:
  - Role hierarchy `roleRank`: `owner (3) > admin (2) > moderator (1) > user (0)`. `ensureCanAct` strictly requires `actorRank > targetRank`. `ChangeRole` requires `owner` and only assigns `user`/`moderator`/`admin`.
  - *Differences from `moderation.Service`*: `admin.SuspendUser` defaults to hardcoded 7d (accepts custom future `SuspendedUntil`), `admin.BanUser` hardcodes 30d, and `admin.WarnUser` does **not** auto-escalate.
  - `AnonymizeAfterBan`: requires `account_status == "banned"`, deletes the avatar and banner from R2 (stopping if that fails), replaces username/email with `deleted_<prefix>` / `deleted-<uuid>@quacktrack.local`, clears profile fields, deactivates account, revokes sessions.
  - `RefreshRecommendationNeighbors`: requires `admin`/`owner`, calls `public.refresh_recommendation_item_neighbors()`, logs an audit event without a target ID.
  - Report groups: a group shows `open` while any of its reports is open. An action updates the open reports, or changes the decision on the closed ones when none are open.
- **Announcements**: placements `home`, `social` (default both on create); statuses `draft`, `scheduled`, `published`, `unpublished`; title `<= 120` characters, body `<= 3000` characters; `expiresAt > startsAt`; `scheduled` requires `startsAt`. Active query requires `status='published'`, or `status='scheduled'` with a start time that has passed, within window, `unpublished_at IS NULL`, and is cached in memory per placement for `60s` (`activeCacheTTL`, invalidated on any admin write).

### `internal/calendar/` & `internal/email/`
- **Calendar (`calendar/service.go`, `ics.go`)**: 32-byte random token stored as SHA-256 hash in `private.calendar_feeds` (rotating overwrites prior hash). Renders RFC 5545 CRLF `.ics` with `PT6H` refresh interval, all-day `TRANSPARENT` events, stable `UID:<tmdbId>-s<SS>e<EE>@quacktrack.tv`, a `DTSTAMP` rounded down to the day (so an unchanged feed keeps its `ETag`), and the show URL (`/tv/<tmdbId>`); HTTP handler emits strong `ETag` and `304 Not Modified` on `If-None-Match`.
- **Email (`email/resend.go`)**: Resend REST `POST /emails` over a dedicated 10s pooled `http.Client` with 5 dark-themed HTML + plain-text templates (password reset, email verification, warning, suspension, ban), escaping all user strings with `html.EscapeString`. The logo is the hosted `https://quacktrack.tv/assets/favicon-96x96.png`, because Gmail and Outlook strip inline SVG.

### `internal/seo/`
Documented in full in [`docs/specs/seo-and-edge.md`](seo-and-edge.md).

---

## 3. Postgres Store Architecture (`backend/internal/postgres/`)

- **Connection pool (`store.go`)**: `pgxpool.NewWithConfig` applying `APP_DB_MAX_CONNS` (default `10`) and Cloud Run-safe defaults unless overridden in `DATABASE_URL`: `MaxConnIdleTime=5m`, `MaxConnLifetime=30m`, `MaxConnLifetimeJitter=2m`, `HealthCheckPeriod=30s`, `ConnectTimeout=5s`, `statement_timeout=15000` (ms), and `idle_in_transaction_session_timeout=30000` (ms).
- **Error mapping**:
  - `23505` unique violations mapped in `mapCreateUserError` (`users.go`): `users_email_lower_unique_idx` -> `409`, `users_username_lower_unique_idx` -> `409`. Other upserts/idempotent writes rely on `ON CONFLICT`.
  - `22021` invalid text encoding (e.g., NUL bytes) treated as lookup miss (`ErrUserNotFound`) in `users.go`, and as not found in `findActor` (`feed.go`), so malformed identifiers return 404/401 instead of 500.
  - `pgx.ErrNoRows` mapped to domain sentinels (`app.Err*`, `calendar.ErrFeedNotFound`) or `(zero, false, nil)`.
- **Transactions (5 total) & atomic single-statement writes**:
  - Explicit transactions: `UpsertEpisodeRangeActivity` (serializes coalescing with `pg_advisory_xact_lock(hashtextextended($1, 0))`), `ReplaceRecommendationCache` (upserts the run row first to serialize rebuilds per user, then deletes + `unnest` bulk insert), `RefreshRecommendationItemNeighbors` (sets `SET LOCAL statement_timeout = '120s'` before calling the rebuild function), `ModerationTx` (staff deletions), and `ExportUserData` (`pgx.ReadOnly` snapshot transaction).
  - Single-statement atomic CTE / `unnest` writes (no transaction round-trip overhead): `CreateUser`, `CreateLibraryActivity`, `SetReviewVote`, `PersistCollectionItems`, `CreateCollectionActivity`, `CreateModerationWarning`.
- **Batching (`pgx.Batch`)**: Used to collapse multi-query reads into single network round trips in `AdminStats` (1 batch), `ProfileStats` (1 batch), `ExportUserData` (16 queries -> 1 read-only batch), `BatchEnrichEntries` (TV seasons/episodes/rewatches + movie rewatches -> 1 batch), and `CountSitemapIndexCtx` (5 sitemap counts -> 1 batch). Report group queries use sargable `target_type` / target FK filters and `BatchListReportEntries`.
- **Pagination**: `LIMIT / OFFSET` pushed into SQL across `feed` (CTE-paginated before enrichment), `library` (`PageEntriesWithMedia`), `reviews` (SQL Wilson lower-bound ranking in `ListReviewPageByTarget` and `ListReviewPageByUser`), and `admin`.
- **Soft vs Hard Delete**:
  - Soft-deleted (`deleted_at`, `deleted_by`, `deletion_reason`): `posts`, `reviews`, `comments`. All public queries filter `deleted_at IS NULL`.
  - Hard-deleted: `users` (cascades), `follows`, `library_entries`, `collections`, `collection_items`, `reactions`, `calendar_feeds`, `recommendation_cache_items`.
- **Account export (`export.go`)**: Runs 16 queries (`profile` + 15 `json_agg` arrays) inside a single `pgx.ReadOnly` transaction batch, explicitly enumerating safe columns to exclude password hashes, token hashes, and moderation actor identities.
- **Known Invariants**:
  - `seo.go`: `CountSitemapIndexCtx` and `ListSitemap*Ctx` propagate request `ctx` and keep `ListSitemapReviewsCtx` lean (selecting only `id`, `updated_at`, `created_at`).
  - `media.go`: `SyncMedia`, `SyncMediaArtworkBatch`, `SyncMediaAndMarkChecked`, and `MarkMediaMetadataSynced` intentionally `UPDATE` existing rows only (`WHERE ... IS DISTINCT FROM ...` on passive syncs to avoid no-op write amplification) and never `INSERT` on crawls/visits.

---

## 4. Backend Testing Conventions

- **100% offline default suite**: `cd backend && go test -race ./...` requires no Postgres, Redis, R2, Resend, or TMDB connectivity.
- **White-box tests**: Tests share the package (`package library`, `package httpapi`, etc.) to inspect internals and override test seams (`MemoryStore.SetNow`, `SetNextID`, `service.newID`).
- **HTTP & Redis mocking**: `httpapi/*_test.go` uses `httptest.NewRequest`/`NewRecorder` with per-domain fake structs; `rate_limit_test.go` uses `github.com/alicebob/miniredis/v2` (`miniredis.RunT(t)`) + unreachable-port fallback test; `catalog`, `email`, and `profilemedia/r2` inject custom `http.RoundTripper` fakes.
- **Live Postgres smoke test (`postgres/local_smoke_test.go`)**: Most `postgres/*_test.go` tests only exercise `poolConfig` and row-scanner error-mapping fakes. `TestLocalPostgresSmoke` (gated on `QUACKTRACK_LOCAL_PG_URL`, skipped offline) exercises real SQL paths (CTEs, `pgx.Batch`, Wilson reviews, sitemaps, recommendations, statement-level triggers, calendar RLS) against local Supabase PostgreSQL 17. Always verify SQL/migration changes with `npx supabase db reset` and `TestLocalPostgresSmoke`.
