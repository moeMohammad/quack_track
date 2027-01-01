# SEO, Crawler Snapshots & Cloudflare Pages Edge Proxy Spec

Authoritative specification for QuackTrack's edge middleware (`frontend/functions/_middleware.js`), Cloudflare routing & static caching (`frontend/public/_routes.json`, `frontend/public/_headers`), backend SEO engine (`backend/internal/seo/`, `backend/internal/postgres/seo.go`), and client-side SEO parity (`frontend/src/seo/`).

---

## 1. Cloudflare Pages Edge Architecture

### Static Asset Exclusions & Caching (`frontend/public/_routes.json`, `frontend/public/_headers`)
```json
{
  "version": 1,
  "include": ["/*"],
  "exclude": ["/assets/*", "/favicon.ico", "/favicon.svg"]
}
```
- All favicons, OG default image (`/assets/og-default.png`), and PWA assets live under `/assets/` so Cloudflare challenges and Functions middleware do not interfere with them.
- Root `/favicon.svg` stays excluded from Functions so `frontend/src/api/challengeRecovery.ts` can probe `HEAD /favicon.svg` directly against Cloudflare's edge for `cf-mitigated: challenge`.
- Cloudflare zone rules (dashboard-only, not in this repo; the free plan's 5 custom rules are all in use) send a Managed Challenge before any Worker runs:
  - **`quacktrack.tv`** page loads outside `/assets/`, except verified bots (`cf.client.bot`) whose user agent is on an allowlist, and verified bots fetching `/robots.txt`. The allowlist mirrors `CRAWLER_USER_AGENT_PATTERN`, minus Applebot, Baiduspider and ClaudeBot, which the AI Crawl Control rule blocks, so add a new crawler in both places. Do not go back to exempting every verified bot: on 2027-01-01 Exa's verified crawler ran the whole app on every catalog page and used over 90% of the daily 100,000 Workers requests.
  - **`api.quacktrack.tv`**, with no general bot exemption, because crawlers get snapshots and never need the JSON API. Exempt: `OPTIONS`, `/api/seo/*`, `/sitemap_*`, `/robots.txt`, and verified bots on `/api/calendar/*`.
  - How often a visitor is re-verified is set by **Security > Settings > Challenge passage**, which is `1 week` (raised from `30 minutes` on 2026-12-26, when expiry kept reloading open tabs).
- Zone rules do not cover `*.workers.dev` or `*.pages.dev`, so both production addresses are closed in the dashboard; keep them that way. The `workers.dev` address of `quacktrack-api-proxy` is turned off, and the account Bulk Redirect list `quacktrack_pages_dev` sends `quacktrack-frontend.pages.dev` to `https://quacktrack.tv` (`301`, keeping path and query). Subdomains are left out of the redirect, so preview deployments (`<branch or hash>.quacktrack-frontend.pages.dev`) still open and are not protected.
- `frontend/public/assets/404.html` makes Pages answer a missing `/assets/*` file with **HTTP 404** and `cache-control: no-store`. Without it Pages falls back to the app's `index.html` with HTTP 200, and the `_headers` rules below mark that HTML `immutable` for a year. That happens for a few minutes after every deploy, while some Cloudflare locations do not have the new files yet, and it left visitors with a blank page that reloading could not fix. Do not add a top-level `404.html`: that turns off the SPA fallback.
- `frontend/public/_headers` sets non-overlapping static caching headers: `public, max-age=31536000, immutable` on `/assets/*.js` and `/assets/*.css`, and `public, max-age=86400, stale-while-revalidate=604800` on `/assets/*.png`, `/assets/*.svg`, `/assets/*.ico`, and `/assets/pwa/manifest.webmanifest` (all with `X-Content-Type-Options: nosniff`).

### Middleware Request Pipeline (`frontend/functions/_middleware.js`)
Every matched request runs `withSecurityHeaders(await routeRequest(context))`. Upstream API origin resolves from `context.env?.SEO_BACKEND_ORIGIN || 'https://api.quacktrack.tv'`, with an `8000ms` `AbortSignal.timeout` on upstream fetches.

1. **SEO Asset Proxying** (`SEO_ASSET_PATH_PATTERN`):
   - Matches `/robots.txt`, `/sitemap.xml`, and `/sitemap_(index|pages|movies_\d+|tv_\d+|users_\d+|reviews_\d+|collections_\d+).xml`.
   - `GET`/`HEAD` only (`405` otherwise); strips arbitrary query strings, checks `caches.default` under synthetic key `https://seo-asset.quacktrack.internal/v4${pathname}` (returning cached `200` on hit, body-stripped for `HEAD`), and otherwise proxies to the Go backend forwarding `accept`, `accept-language`, `if-modified-since`, `if-none-match`, `user-agent`. Caches `200` responses via `context.waitUntil` with `vary: Accept-Encoding`; returns `503` (`retry-after: 300`, `cache-control: no-store`) on upstream failure/timeout.
2. **Trailing-Slash Normalization**:
   - Non-root `GET`/`HEAD` paths ending with `/` return `301` to the trimmed path (preserving query string) with `cache-control: public, max-age=3600`.
3. **Malformed Media ID Guard**:
   - `/movie/<seg>` or `/tv/<seg>` where `<seg>` does not start with digits (`/^\d+(?:-.*)?$/`) immediately returns the SPA fallback with **HTTP `404`** and `x-robots-tag: noindex` without calling the backend.
4. **Crawler Snapshot Rendering**:
   - Applies to `PUBLIC_SEO_PATH_PATTERN` (`/movie/*`, `/tv/*`, `/people/*`, `/media/*`, `/reviews/*`, `/user/*`, `/u/*`) and `STATIC_SEO_PATH_PATTERN` (`/`, `/browse`, `/about`, `/contact`, `/privacy`, `/terms`) when `Accept` allows HTML (`""`, `text/html`, or `*/*`) AND `User-Agent` matches `CRAWLER_USER_AGENT_PATTERN` (major search, AI search, and social preview bots: Googlebot, Bingbot, DuckDuckBot, Applebot, OAI-SearchBot, ChatGPT-User, PerplexityBot, ClaudeBot, Facebook/Twitter/LinkedIn/Slack/Discord/WhatsApp/Telegram/etc.).
   - **Canonical query normalization (`canonicalSnapshotPath`)**: Strips arbitrary query strings (e.g., `?utm_*`, `?fbclid=`) before cache lookup and upstream fetch so cache keys cannot be fragmented, preserving only positive integer `?page=N` (`N > 1`) on `/user/*/reviews` and `/u/*/reviews`.
   - **Edge Cache (`caches.default`)**:
     - Synthetic key: `https://seo-snapshot.quacktrack.internal/v4${canonicalPath}` (`SNAPSHOT_CACHE_VERSION = 'v4'`).
     - Response returned to crawler has `cache-control: public, max-age=3600, s-maxage=86400, stale-while-revalidate=86400` and `vary: Accept, User-Agent` (restored on every cache HIT alongside fresh security/nonce headers for HTML).
     - **Critical Cloudflare invariant**: Stored cache copy overwrites `vary: Accept-Encoding` because Cloudflare's Cache API refuses to store responses with `Vary: User-Agent` (safe because the synthetic cache key is crawler-only).
   - **Backend call**: `GET ${backend}/api/seo/render?path=${encodeURIComponent(canonicalPath)}` (8s timeout).
     - Upstream `404`/`410` -> returns minimal semantic `CRAWLER_NOT_FOUND_HTML` (`404`, `x-robots-tag: noindex`, `cache-control: public, max-age=60, s-maxage=300`) directly without calling `context.next()`, and caches it in `caches.default`.
     - Upstream error/timeout -> HTTP `503` (`retry-after: 300`, `cache-control: no-store`).
     - `payload.redirectPath` -> HTTP `301` (`location`, `cache-control: public, max-age=3600, s-maxage=86400`, `vary: Accept, User-Agent`), also cached in `caches.default`.
     - `200` -> `renderSeoHtml(payload, url.origin)`: full semantic HTML (`<header>`, `<main>`, `<footer>`, facts, sections, community reviews, links, canonical, OG/Twitter, absolutized JSON-LD) + `x-robots-tag` matching `payload.robots`.
5. **SPA Pass-Through & Soft-404 Prevention**:
   - Calls `context.next()`; non-HTML passes through untouched.
   - App HTML (including the 404 fallbacks) is sent with `cache-control: no-store` (`serveApp`). Browsers may reuse stored HTML for restored tabs even with `must-revalidate`; the app would then boot without `cf_clearance`, have its API calls challenged, and reload into the page challenge. Crawler snapshots keep their own cache headers.
   - Any path not matching `KNOWN_SPA_ROUTE_PATTERNS` is rewritten to **HTTP `404`** + `x-robots-tag: noindex`.
   - App-only routes matching `NOINDEX_APP_PATH_PATTERN` (`/login`, `/signup`, `/forgot-password`, `/reset-password`, `/notifications`, `/settings/*`, `/admin/*`, `/profile/*`, `/search`) receive `x-robots-tag: noindex, nofollow`.

---

## 2. Edge Security Headers & Dual CSP Strategy

`withSecurityHeaders` stamps **every `text/html` response** (SPA, 404s, and crawler snapshots):

- **Enforced headers (`SECURITY_HEADERS`)**:
  - `content-security-policy`: `base-uri 'self'; form-action 'self'; frame-ancestors 'none'; object-src 'none'`
  - `permissions-policy`: `camera=(), microphone=(), geolocation=(), payment=(), usb=()`
  - `referrer-policy`: `strict-origin-when-cross-origin`
  - `strict-transport-security`: `max-age=2592000; includeSubDomains`
  - `x-content-type-options`: `nosniff`
  - `x-frame-options`: `DENY`
- **Report-Only CSP (`content-security-policy-report-only`)**: Generated per request with a fresh 16-byte base64 nonce (`crypto.getRandomValues`):
  - `default-src 'self'`
  - `script-src 'self' 'nonce-<nonce>' https://static.cloudflareinsights.com`
  - `style-src 'self' 'unsafe-inline' https://fonts.bunny.net`
  - `font-src 'self' https://fonts.bunny.net https://cdn.jsdelivr.net` (Bunny CSS loads font binaries from jsDelivr)
  - `img-src 'self' data: blob: https://image.tmdb.org https://cdn.quacktrack.tv`
  - `connect-src 'self' https://api.quacktrack.tv https://*.r2.cloudflarestorage.com https://cloudflareinsights.com`
  - `worker-src 'self' blob:`

> **Critical production constraint:** Do **not** add `script-src` or `default-src` to the enforced `content-security-policy` until the Report-Only policy is confirmed violation-free in production. Cloudflare Bot Fight Mode injects an inline script on production (`quacktrack.tv`) that does **not** run on `pages.dev` previews; blocking it silently degrades bot protection.

---

## 3. Three-Way SEO Indexing Parity Matrix

Indexing rules **must stay identical** across:
1. **SPA `<Seo>`**: `frontend/src/seo/robots.ts`
2. **Backend Crawler Renderer**: `backend/internal/seo/service.go`
3. **Database Sitemap Queries**: `backend/internal/postgres/seo.go`

| Page / Entity | Canonical URL | `index,follow` Condition | Otherwise | Included in Sitemap? |
|---|---|---|---|---|
| Home & Static | `/`, `/browse`, `/about`, `/contact`, `/privacy`, `/terms` | Always | — | Yes (`sitemap_pages.xml`) |
| Movie / TV / Specials / Episode | `/movie/:id-:slug`, `/tv/:id-:slug`, `/tv/:id-:slug/specials`, `/tv/:id-:slug/season/:s/episode/:e-:slug`, `/tv/:id-:slug/specials/episode/:e-:slug` | **At least 1** live, public, non-empty community review (`reviewedRobots` / `reviewedMediaRobots`) | `noindex,follow` | Movies & TV main/specials with `target_type='media'` public review (`sitemap_movies_N.xml`, `sitemap_tv_N.xml`; `lastmod` = `greatest(media.updated_at, max(review.updated_at))`) |
| Standalone Review | `/reviews/:uuid` | Public visibility AND trimmed body `>= 100` Unicode runes (`MinIndexableReviewChars`) AND active author | `noindex,follow` | Yes (`sitemap_reviews_N.xml`) |
| Collection | `/user/:username/collection/:slug` | Public collection + public active owner profile AND `itemCount >= 3` (`MinIndexableCollectionItems`) | `noindex,follow` | Yes (`sitemap_collections_N.xml`; `lastmod` = `greatest(collection.updated_at, max(item.added_at))`) |
| User Profile | `/user/:username` | Active, public visibility, `totalMovies + totalShows >= 5`, AND `reviewsWritten > 0` | `noindex,follow` | Yes (`sitemap_users_N.xml`; `lastmod` = `greatest(user.updated_at, max(review.updated_at))`) |
| User Profile Tabs (`/user/:username/:tab`) | `/user/:username` (no redirect), except `/user/:username/reviews`, which is its own canonical | Same as User Profile; `/user/:username/reviews?page=N` only for `page <= 5` | `noindex,follow` | No |
| Person | `/people/:id-:slug` | **Never** (prevents unbounded TMDB graph crawl trap; snapshot credits are plain text, never `<a>` links) | `noindex,follow` | No |
| Posts / Social / Search | `/posts/:id`, `/social`, `/search` | **Never** | `noindex,follow` (edge adds `noindex,nofollow` on `/search`) | No |
| Private / Auth / Admin | `/login`, `/signup`, `/forgot-password`, `/reset-password`, `/notifications`, `/settings/*`, `/admin/*`, `/profile/*` | **Never** | `noindex,nofollow` (SPA + edge header + `robots.txt` Disallow) | No |
| Not Found / Error | `*`, missing resources | **Never** | `noindex,noarchive` (SPA) / HTTP `404` + `x-robots-tag: noindex` (edge) | No |

### Additional SEO Invariants
- **Canonical redirects**: Backend `RenderForPath` populates `RedirectPath` (emitting HTTP `301` at edge) for legacy paths (`/media/:type/:id`, `/media/tv/:id/seasons/:s/episodes/:e`, `/u/:username`, `/u/:username/:tab`, `/u/:username/collections/:slug`), mismatched/missing slugs, and non-root trailing slashes.
- **No media-row bloat on crawls**: `store.SyncMedia` updates existing `public.media` rows only and **never inserts** new rows when crawlers visit untracked titles.
- **No degraded snapshots**: if reviews, popular titles, or collection links cannot be loaded, `RenderForPath` returns the error, so crawlers get an uncached `503` instead of a cached `noindex` or empty page.
- **Internal link equity**: `/` links top 12 popular reviewed movies & TV shows + 6 recent indexable reviews; `/browse` links up to 100 reviewed movies & TV shows (`browseMediaLimit = 100`).
- **JSON-LD (`backend/internal/seo/service.go`, `frontend/src/seo/jsonLd.ts`)**:
  - `Movie` / `TVSeries` `aggregateRating` uses **only** QuackTrack's `CommunityRating10` / `CommunityRatingCount` (never TMDB averages).
  - Home emits `WebSite` + `Organization` (with Discord `sameAs`); inner pages emit entity schema + `BreadcrumbList`.
  - Both SPA (`serializeJsonLd`) and edge (`escapeJsonForHtml`) escape `<`, `>`, `&`, `\u2028`, `\u2029`.
- **`robots.txt` & sitemaps (`backend/internal/seo/service.go`)**:
  - `robots.txt` allows `/`, disallows `/api/`, `/admin`, `/settings/`, `/notifications`, `/profile`, `/login`, `/signup`, `/forgot-password`, `/reset-password`, `/search`; blocks `User-agent: meta-externalagent` (`Disallow: /`); advertises `Sitemap: <SiteURL>/sitemap_index.xml`.
  - Sitemaps omit legacy `<changefreq>` and `<priority>` tags (keeping `<loc>` and `<lastmod>`), batch sitemap index counts in 1 Postgres round trip (`CountSitemapIndexCtx`), and propagate request `ctx`.
  - Backend SEO responses are backed by bounded in-memory TTL + singleflight caches (`backend/internal/ttlcache/`: `sitemapCache` 10m / 64 entries, `renderCache` 5m / 512 entries) and use `MediaDetailWithoutCollection` on media snapshots to avoid unnecessary TMDB collection fetches.
- **Cache invalidation**: Whenever changing `renderSeoHtml` structure or snapshot payload fields in `_middleware.js`, bump `SNAPSHOT_CACHE_VERSION` (currently `'v4'`).
