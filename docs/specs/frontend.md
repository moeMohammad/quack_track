# Frontend Architecture, Routing, Data Layer & Design System Spec

Authoritative specification for `frontend/`: React 19 / TypeScript 6 / Vite 8 SPA bootstrap, routing, `apiFetch` resilience, TanStack Query conventions, feature modules (`src/*`), CSS design system, and Vitest test patterns.

*(Cloudflare Pages edge proxy `functions/_middleware.js`, `_routes.json`, and SEO parity rules are covered in [`docs/specs/seo-and-edge.md`](seo-and-edge.md).)*

---

## 1. App Bootstrap & Runtime Resilience

- **`frontend/index.html`**:
  - Favicons and PWA assets (`favicon.ico`, `favicon-48x48.png`, `favicon-96x96.png`, `favicon.svg`, `pwa/icon-192.png`, `pwa/apple-touch-icon.png`, `pwa/manifest.webmanifest`) live under `/assets/` so Cloudflare's page challenge cannot block them.
  - Pre-populates static homepage `<title>`, `description`, Open Graph (`og:image` = `/assets/og-default.png`, `1200×630`), and Twitter tags.
  - Preconnects to `fonts.bunny.net`, `cdn.jsdelivr.net` (`crossorigin`), `image.tmdb.org`, and `api.quacktrack.tv`, plus `dns-prefetch` to `cdn.quacktrack.tv`. Loads **Geist** and **Geist Mono** from Bunny Fonts (never Google Fonts).
  - The `preloadSession` plugin in `vite.config.ts` adds `<link rel="preload" as="fetch" crossorigin="use-credentials">` for `GET ${VITE_API_BASE_URL}/api/auth/me`, so the session check runs while the bundle downloads. `getMe()` reuses that response; keep its URL and credentials mode identical or the request is sent twice.
- **`frontend/vite.config.ts` chunks**: `codeSplitting` puts React, React Router and TanStack Query in a `vendor` chunk whose hash does not change with app code, so returning visitors keep it cached across deploys.
- **`frontend/src/main.tsx`**:
  - **Stale-chunk reload recovery**: Listens for `vite:preloadError`, prevents default, and reloads once (60s `sessionStorage['chunk-reload-at']` cooldown) when a post-deploy dynamic import hits a deleted hashed asset.
  - **QueryClient defaults**: `retry: 1`, `refetchOnWindowFocus: false`, `staleTime: 30_000`, `gcTime: 10 * 60_000`.
  - **Build stamp**: `markClientBuild()` (`src/buildInfo.ts`) writes `data-qt-client-build="pages-asset-refresh-20260511"` on `<html>` (also stamped on `ReviewSection` and `ReviewPage`).
  - **Provider tree**: `StrictMode` -> outer `ErrorBoundary` -> `QueryClientProvider` -> `BrowserRouter` -> `App` (`Navbar` + `EmailVerificationStatusBanner` + inner `ErrorBoundary resetKey={location.pathname}` + `Suspense` + `Routes` + `footer`).
- **`frontend/src/App.tsx`**:
  - All 23 routed views are code-split with `lazyPage()` (`src/routing/lazyPage.ts`), a `React.lazy` wrapper with `preload()`. React keeps a Suspense fallback up for at least 300ms, and a page's queries start only once it mounts, so the first page of a visit swaps in through state, and an already loaded page renders at once. Later navigations suspend inside React Router's transition, which keeps the previous page visible.
  - `<RouteFallback />` reserves `minHeight: '70vh'` to prevent footer CLS during chunk loads, and `RootRoute` preloads both the `BrowsePage` and `HomePage` chunks in parallel while `useMe()` resolves.
  - `BrowseRoute` and `MediaRoute` start the page's main catalog requests during render (`usePrefetchBrowseCatalog`, `usePrefetchMediaDetail` in `src/catalog/queryHooks.ts`), in parallel with the page chunk. Their arguments must match what `BrowsePage` and `MediaPage` request.
  - Scroll resets to `(0, 0)` on `location.pathname` change.
  - Theme (`'dark'` default, `'light'` optional) persists in `localStorage['qt-theme']` and toggles `data-theme` on `<html>`; OKLCH `--accent` and `--accent-soft` tokens live directly in `index.css` (no JS inline-style writes).
  - Schedules an idle `warmCsrfToken()` call (`requestIdleCallback` / `setTimeout`) when signed in so the first user mutation avoids a cold CSRF round trip.
  - Reads `?emailVerification=success|failed|error` to display a status banner.
- **`frontend/src/components/ErrorBoundary.tsx`**: Class component resetting on `resetKey` change; fallback avoids Router/Query hooks and offers `Reload page` + `<a href="/">Go home</a>`.

---

## 2. Routing, Guards & Canonical Slugs

### Guards (`frontend/src/App.tsx`)
- `RootRoute`: returns `<RouteFallback />` (and preloads `BrowsePage`/`HomePage` chunks) while `me.isLoading`; renders `HomePage` if signed in, else `BrowsePage`.
- `RequireAuth`: returns `<RouteFallback />` while loading; redirects `!me.data` -> `/browse`.
- `RequireAdmin`: redirects `!me.data` -> `/browse`, non-`admin`/`owner` -> `/`. (Inside `AdminShell`, `/admin/owner-settings` further restricts to `role === 'owner'`, redirecting others to `/admin`.)

### Complete Client Route Table (`frontend/src/App.tsx`, `frontend/src/admin/AdminShell.tsx`)
- `/` -> `RootRoute` (`HomePage` or `BrowsePage`)
- `/profile`, `/profile/:tab` -> `RequireAuth` -> `ProfilePage` (tabs: `overview`, `shows`, `movies`, `collections`, `stats`, `social`, `reviews`)
- `/user/:username`, `/user/:username/:tab` -> `ProfilePage` (public)
- `/user/:username/collection/:collectionSlug` -> `CollectionPage` *(must precede `/user/:username/:tab`)*
- Legacy redirects: `/u/:username`, `/u/:username/:tab`, `/u/:username/collections/:collectionSlug`, `/shows` (`/profile/shows`), `/movies` (`/profile/movies`)
- `/browse` (`?format=movie|tv&genre=`), `/search` (`?q=&page=`), `/social`, `/posts/:postId` (`#comment-<id>`), `/reviews/:reviewId`
- `/notifications`, `/settings/account` -> `RequireAuth`
- `/admin/*` -> `RequireAdmin` -> `AdminShell` (`/admin`, `/admin/reports`, `/admin/users`, `/admin/announcements`, `/admin/audit`, `/admin/owner-settings`)
- Canonical catalog routes (all self-canonicalize wrong/legacy slugs via `useCanonicalRedirect`, `replace: true`):
  - `/movie/:mediaSlug` -> `MediaPage` (`movie`)
  - `/tv/:mediaSlug` -> `MediaPage` (`tv`; supports `?season=` & `#review-<id>`)
  - `/tv/:mediaSlug/specials` -> `MediaPage` (`tv`, `specials`)
  - `/tv/:mediaSlug/season/:seasonNumber/episode/:episodeSlug` -> `EpisodePage` (`seasonNumber=0` redirects to specials episode URL)
  - `/tv/:mediaSlug/specials/episode/:episodeSlug` -> `EpisodePage` (`tv`, `specials`, season `0`)
  - `/people/:personId` -> `PersonPage`
  - Legacy `/media/:mediaType/:tmdbId` & `/media/:mediaType/:tmdbId/seasons/:seasonNumber/episodes/:episodeNumber`
- Auth & legal: `/login`, `/signup`, `/forgot-password`, `/reset-password` (`?token=`), `/about`, `/contact`, `/privacy`, `/terms`
- `*` -> `NotFoundPage`

> **Sync invariant**: Any new or changed route in `App.tsx` MUST also be reflected in `KNOWN_SPA_ROUTE_PATTERNS` (and `NOINDEX_APP_PATH_PATTERN` / `PUBLIC_SEO_PATH_PATTERN` where applicable) in `frontend/functions/_middleware.js` and `pageForPath()` / `src/routes.ts`.

### Slug Helpers (`frontend/src/routing/seoUrls.ts`)
- `slugify`: NFD diacritic strip, `&` -> ` and `, lowercase, non-`[a-z0-9]` -> `-`, fallback `'untitled'` (mirrors Go `seo.slugify`).
- `parseIdSlug`, `buildIdSlug`, `buildMediaHref`, `buildMediaHrefFromTmdb`, `buildSpecialsHref`, `buildSpecialEpisodeHref`, `buildTvEpisodeHref`, `buildEntryHref`, `buildReviewTargetHref`, `buildUserHref`, `buildUserTabHref`, `buildCollectionHref`.

---

## 3. API Client, Resilience & TanStack Query Conventions

### `apiFetch` (`frontend/src/api/client.ts`)
- Prepends `VITE_API_BASE_URL`; always passes `credentials: 'include'` and `Accept: 'application/json'`; auto-sets `Content-Type: application/json` for string bodies.
- **CSRF**: Attached on non-safe `/api/*` requests when `MODE !== 'test' || VITE_TEST_ENABLE_CSRF === 'true'`. Caches `{ headerName, token }` from `GET /api/auth/csrf` (deduplicated promise). On a `403` whose JSON `message` includes `'csrf'`, clears the cache and **retries once** (`attempt === 0`).
- **Errors & 429**: Throws `ApiError(message, status, retryAfter?)`, parsing JSON `message`/`error` and `Retry-After` integer seconds.
- **Cloudflare clearance recovery (`frontend/src/api/challengeRecovery.ts`)**: When `fetch()` rejects with a `TypeError` (expired `cf_clearance` causes CORS-less challenge failures), sends a deduplicated same-origin `HEAD /favicon.svg` (`cache: 'no-store'`). If `cf-mitigated === 'challenge'`, reloads the page **only** when no text field on the page has content (`!hasUnsavedInput()`) and outside a 60s `sessionStorage['challenge-reload-at']` cooldown, then throws `ApiError(..., 403)`. Requests passed `background: true` (the unread-count poll) skip the probe and reload, so an idle tab stays put until the visitor does something that needs the API.

### `useMe` Anti-Loop Invariant (`frontend/src/auth/queryHooks.ts`)
- `getMe()` maps HTTP `401` to `null` and lets 5xx/network errors propagate.
- `useMe()` **MUST** keep `staleTime: Infinity`, `retry: false`, and **`retryOnMount: false`**. Because route guards gate on `me.isLoading` and mount child components that call `useMe()`, allowing `retryOnMount` causes an infinite unmount/remount loop whenever the backend is unreachable.

### Query Key & Cache Patterns Across Domains
- **`AbortSignal` forwarding**: Read queries across catalog, library, reviews, collections, feed, users, notifications, recommendations, announcements, and admin pass TanStack Query's `signal` into `apiFetch` so abandoned navigations cancel in-flight HTTP requests.
- **Auth**: `['auth', 'me']` (`Infinity`). Login, register, logout, and account deletion all go through `switchAccount`: it sets `['auth', 'me']`, removes cached recommendations, and invalidates every non-`me` query (preventing a redundant post-logout `401 GET /api/auth/me`). When the account request fails, `App` shows a `LoadError` with a retry button and `RequireAuth` renders nothing instead of redirecting; `useUpdateMe` patches `['auth', 'me']` and matching `['user-profile']`.
- **Catalog**: `['catalog', 'search'|'trending'|'discover'|'detail'|'watch-providers'|'episodes'|'episode'|'person', ...]` (`15m` detail / `10m` trending & discover / `30s` search staleTime; watch providers isolated in `catalog/watchProviders.ts` so `countries-and-timezones` stays out of the entry bundle). `useMediaDetail` and `useSpecialsDetail` compare loaded `posterPath`/`title` against cached `['user-library']` and `['airing-soon']` entries and invalidate those (plus `['collections']`, `['feed']`, `['reviews']`) only when a poster or title mismatch is detected.
- **Library**:
  - Keys: `['library', mediaType, tmdbId, variant]`, `['library-following', mediaType, tmdbId, variant]` (invalidated on follow/unfollow), `['library-episodes', ...]`, `['library-season', ...]`, `['library-season-rewatch', ...]`, `['library-next-episode', ...]` (`60s`), `['airing-soon']` (`5m`), `['user-library', usernameLower, ...]` (paged infinite list size `50`, plus `inProgress: true` scoped query for `HomePage`).
  - **Hover/touch & local release-date gating**: `PosterGrid.tsx` defers `/next-episode` queries until hover/touch interaction (and checks local `releaseDate` for `planning` movies instead of firing per-card requests on mount).
  - **Optimistic mutations**: `useUpsertLibraryItem`, `useToggleFavorite`, `useUpsertSeasonEntry` (marks cached season episodes watched when setting season `completed`). A failed save restores the previous cache, or resets the query when nothing was cached. Setting a TV title `completed` also refreshes its episode, season, and next-episode queries, and every library change marks `['airing-soon']` stale for the next Home visit.
  - **600ms debounced episode batching**: `useSetEpisodeWatched` and `useSetRewatchEpisodeWatched` optimistically update the cache immediately, coalesce toggles in a ref per target (`{mediaType, tmdbId, season, variant}`), flush early on target switch or unmount, and roll back on error. Episodes listed in `rejectedEpisodeNumbers` are unticked, and the hooks report `error` and `rejectedEpisodeNumbers` only for the target the last save was for.
- **Reviews**: `['reviews', ...]` and `['user-reviews', usernameLower]` (`InfiniteData`, 20 per page, flattened to `{ content }` by `select`), `['review', id]`, `['review', 'mine', viewerId, ...]` (`GET .../reviews?mine=true`, fills the composer) (`15s`). `ReviewSection` fetches a `#review-<id>` that is not on a loaded page by id. Vote mutations patch review caches in place instead of triggering broad refetches.
- **Collections**: `['collections', 'user'|'detail'|'mine', ...]` (`30s` / `15s`). Mutations also invalidate `['user-library']` and user profile because adding an item can auto-create a `planning` entry.
- **Feed & Posts**: `['feed', scope, 'infinite', typesCsv]` (`15s`, `InfiniteData` only); `['post', id]` (`15s`); `['post-comments', id, size, sort]` (`10s`, infinite; the post page keeps loading pages until a linked or just posted comment is found). `useLikePost`/`useUnlikePost` optimistically update both `['post', id]` and all infinite `['feed']` caches with rollback; feed cache patches go through `mapFeedItems` (`feed/queryHooks.ts`).
- **Users**: `['user-profile', usernameLower]`, `['users', 'search', q]`, `['users', usernameLower, 'following'|'followers']` (`30s`). Follow/unfollow are optimistic with rollback and refresh the target's followers and the viewer's own following list and profile.
- **Notifications**: `['notifications', 'unread-count']` (polls every `60s` when enabled with `background: true`, overrides `refetchOnWindowFocus: true`), `['notifications', 'list', page, size]` (`10s`).
- **Recommendations**: `['recommendations', 'browse', viewerId]` (`5m`, authed only); `recordRecommendationEventsBatch` batches visible rail impressions into a single `POST /api/recommendations/events/batch` request (single clicks use `recordRecommendationEvent`).
- **Announcements / Admin / Settings**: `['announcements', 'active', placement]` (`60s`), `['admin', ...]` (`15s`–`30s`), `['calendar-feed']` (`30s`).

---

## 4. Feature Modules & Key Client Capabilities

- **`src/catalog/`**: `utils.ts` builds TMDB image URLs with fixed dimension tables (preventing CLS) and right-sized srcset/sizes; `watchRegion.ts` + `watchProviders.ts` isolate `countries-and-timezones` out of the main entry chunk (`localStorage['qt_watch_region']` -> IANA timezone -> `navigator.languages`, rejecting `XX`/`T1`), with the selected region held in `useWatchProviders` state and used in both the request and the query key; `episodeTypes.ts` detects season/series finales.
- **`src/library/`**: `airDates.ts` mirrors backend UTC date checks (`isCatalogDateReleased`, `seasonHasPremiered`, `isEpisodeUnaired`, `isTvEndedStatus`) and persists airing horizon in `localStorage['qt-airing-soon-horizon']`. `ShowListTab.tsx` persists own-profile sort in `localStorage['qt-profile-list-sort:<userId>:<shows|movies>']` and hoists `useMediaQuery` above card loops.
- **`src/profile/`**:
  - `ProfilePage.tsx` lazy-loads all tab bodies (`OverviewTab`, `ShowListTab`, `CollectionsTab`, `StatsTab`, `SocialTab`, `ReviewsTab`) and `ProfileMediaEditor` behind lightweight skeletons (`tabSkeletons.tsx`) so visiting a profile loads only the active tab.
  - `ProfileMediaEditor.tsx` + `cropImage.ts`: pointer-capture pan + 1–3x zoom canvas cropper exporting WebP (`0.92` quality; avatar `512×512`, banner `1500×500`), uploaded via 3 steps (`POST /api/profile-media/upload` -> direct raw `PUT` to R2 -> `POST /api/profile-media/complete`) and patched across `me`, `user-profile`, `feed`, and `reviews` caches.
  - `StatsTab.tsx`: client-side top-8 genre bars, 1–10 score histogram, and 17-week (`119`-day) activity heatmap.
- **`src/imports/` & `src/settings/`**:
  - Client-side archive/file parser (`readFiles.ts` dynamically imports `fflate` for `.zip`, ignoring `deleted/`, `orphaned/`, `likes/`, `lists/`; `csv.ts` handles BOM, quotes, embedded newlines).
  - Trakt entries count as watched only with a watch date, play count, or rating; collected and listed titles import as `planning` without episodes.
  - Auto-detects **Trakt** (`.json`), **IMDb** (CSV with `const`), and **Letterboxd** (CSV with `name`+`year`, ordered `watchlist -> watched -> ratings -> diary`, multiplying 5-star scores ×2).
  - `imports/api.ts` splits payloads into batches of `<= 25` items / `<= 3000` episodes (splitting long shows across batches), honors `429 Retry-After` indefinitely without burning retry attempts, and uses linear backoff (`MAX_ATTEMPTS = 3`) on other errors.
  - `settings/`: `ImportSection`, `CalendarSection` (`.ics` + `webcal:` link), `ExportSection` (JSON blob download).
- **`src/notifications/`**: When `me.data?.emailVerified === false`, `emailVerification.ts` prepends a synthetic `email-verification` notification item and adds `+1` to the displayed unread count (capped visually at `9` in Navbar). `NotificationDropdown.tsx` is lazy-loaded from `Navbar.tsx` so `react-markdown`/`remark-gfm` stay out of the main entry chunk.
- **`src/announcements/`**: `format.ts` exports `ANNOUNCEMENT_TITLE_PREFIX = 'Announcment: '` (exact spelling tested in `SocialPage.test.tsx`).
- **`src/pwa/`**: `platform.ts` checks iOS standalone (`navigator.standalone === true`); `HomeScreenBackButton.tsx` shows a back button in `Navbar` when running as an iOS home-screen app with `history.state.idx >= 1`.
- **`src/components/`**:
  - `MarkdownContent.tsx`: `react-markdown` v10 + `remark-gfm` with `skipHtml` and `img: () => null` (blocks raw HTML & images), `safeLinkHref` (only `/`, `#`, `http:`, `https:`, `mailto:`; opens external links `noopener noreferrer`), and interactive `||spoiler||` spans. Live composer previews wrap content in `useDeferredValue`.
  - `LoadError.tsx`: message plus a "Try again" button. Use it with a query's `isLoadingError` (failed with nothing cached) so failed requests never look like empty lists; keep showing cached data when only a refresh failed, and use `isNotFoundError` (`api/client.ts`) before saying something does not exist.
  - `MarkdownToolbar.tsx`: 10 formatting actions respecting `maxLength`; `useAutosizeTextarea` uses progressive CSS `field-sizing: content` with JS fallback.
  - `Navbar.tsx`: persists across route transitions (closing menus via pathname-keyed state instead of remounting), debounces live media search via `useDebouncedValue` (`MAX_DROPDOWN_RESULTS = 6`), and lazy-loads `NotificationDropdown` on demand.
  - `UserRoleTag.tsx` (custom duck SVG badges for `moderator`/`admin`/`owner`), `CriticBadge.tsx` (blue pen nib and the word "Critic", driven by `isCritic`, with a dark backing on profiles because the name overlaps the banner; shown after the role tag on profiles, review cards and feed cards), `VerifiedBadge.tsx`, `ActivityCard.tsx`, `PostCommentsPanel.tsx` (1-level visual reply grouping with cycle guard), `CatalogPosterCard.tsx`, `RetryImage.tsx` (`<img>` that retries a failed load once after 2 seconds, showing its `fallback` while it waits and if the retry fails), `PosterImage.tsx` (lazy TMDB poster on `RetryImage`, `null` without a path; use it for every poster), `PosterFallback.tsx` (hatch box with the title for posters that failed to load; pass `showTitle={false}` to `PosterImage` for small thumbnails), `PosterFrame.tsx` (2:3 poster box with hatch fallback; overlays go in as children), `OverlayIconButton.tsx` (themed poster/list action button), and `useDismiss` (closes a popover on outside press or Escape).

---

## 5. Styling & Design System (`frontend/src/index.css`)

- **No Tailwind or CSS-in-JS**: ~3,000-line `src/index.css` provides design tokens, primitives (`.container`, `.page-shell`, `.card`, `.btn`, `.btn-primary`, `.btn-ghost`, `.pill`, `.section-head`, `.skeleton`, `.md-content`, `.spoiler`, `.admin-*`), responsive grids, and hover/focus states; component-specific spacing/layout often uses inline `style={{ ... }}` referencing CSS custom properties.
- **Themes & Tokens**:
  - Dark (default `:root`): `--accent: oklch(75% 0.15 60)`, `--accent-soft: oklch(87% 0.12 60)`, `--bg: #0f1419`, `--bg-elev: #151b23`, `--bg-card: #1a2029`, `--bg-hover: #202833`, `--border: #242c38`, `--text: #e8edf3`, `--text-dim: #8a96a8`, `--text-mute: #5a6578`, `--danger: #fca5a5`.
  - Light (`[data-theme='light']`): `--accent: oklch(62% 0.15 60)`, `--accent-soft: oklch(74% 0.12 60)`, `--bg: #f6f4ef`, `--bg-elev: #fdfcf8`, `--bg-card: #ffffff`, `--border: #e6e1d6`, `--text: #1a1d22`, `--danger: #b91c1c`.
  - Status dots: watching `#4ade80`, planning `#60a5fa`, completed `var(--accent)`, paused `#f59e0b`, dropped `#ef4444`.
- **Desktop Zoom & Virtualization**:
  - `:root { zoom: 1.25; }` on viewports `> 1024px`, reset to `zoom: 1` at `@media (max-width: 1024px)`.
  - `content-visibility: auto` + `contain-intrinsic-size` on `.catalog-grid > *`, `.poster-grid > *`, `.person-credit-grid > *`, `.collection-grid > *`, `.media-cast-grid > *`, `.episode-row`, `.activity-card-main`, `.review-card`.
- **Breakpoints**: `1024px` (tablet/narrow; keeps desktop nav links visible when `hover: hover` and `pointer: fine`), `860px` (admin rail collapses to top bar), `820px`, `640px` (phone layout, forced grid view in lists), `420px`, `360px` (hides wordmark next to iOS back button), plus `@media (hover: none), (pointer: coarse)` and `prefers-reduced-motion`.

---

## 6. TypeScript, Lint & Testing Conventions

- **Strict TS (`tsconfig.app.json`)**: `target: "es2023"`, `verbatimModuleSyntax: true` (always use `import type` for types), `erasableSyntaxOnly: true` (no `enum`, `namespace`, or parameter properties), `noUnusedLocals: true`, `noUnusedParameters: true`.
- **ESLint (`eslint.config.js`)**: Flat config with `typescript-eslint`, `eslint-plugin-react-hooks` v7 (`flat.recommended`), and `react-refresh`; `functions/**/*.js` gets the plain JS rules with the Workers globals it uses. `npm run lint` keeps a content-hashed cache in the git-ignored `frontend/.eslintcache`, so local re-runs only lint changed files; CI starts without it and lints everything.
- **Vitest (`setupTests.ts` & `*.test.ts(x)`)**:
  - Two Vitest projects (`vite.config.ts`): `shared` reuses workers across files (`isolate: false`, over 40% less CPU), and `isolated` automatically picks up any file calling `vi.mock`/`vi.doMock`. In `shared`, module state, `localStorage` and globals survive into the next file, so set up what a test needs in `beforeEach` rather than relying on a clean worker.
  - Runs under `jsdom`, stubs `window.scrollTo`, cleans up RTL after each test.
  - Mocks `globalThis.fetch` directly via `vi.stubGlobal('fetch', ...)` (no MSW).
  - CSRF is skipped in test mode unless `vi.stubEnv('VITE_TEST_ENABLE_CSRF', 'true')` (call `clearCsrfTokenForTests()` in `beforeEach`).
  - Wrap tested components in a fresh `QueryClient({ defaultOptions: { queries: { retry: false } } })` + `MemoryRouter`.
  - Contract tests directly validate `index.css` rules, `index.html` tags (`Seo.test.tsx`), and `functions/_middleware.js` + `public/_routes.json` (`cloudflareSeoProxy.test.ts`).
