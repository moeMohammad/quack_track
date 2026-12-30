# QuackTrack Agent Guide

QuackTrack (`https://quacktrack.tv`) is a movie and TV tracking application with social features, reviews, collections, personalized recommendations, history imports/exports, private iCal feeds, moderation/admin tooling, and crawler-ready SEO.

This file is the primary orientation guide for AI coding agents working in this repository. Detailed subsystem specifications live under `docs/specs/`.

> **Source-of-truth note:** `docs/superpowers/` (historical Spring Boot / early design notes) and `docs/design-reference/` (initial static JSX prototype) are **legacy reference material** and diverge from the current Go 1.27 / Cloudflare R2 / React 19 implementation. Always treat the live code and `docs/specs/` as authoritative.

---

## 1. Spec Index (Read Before Modifying a Subsystem)

Read only the spec(s) relevant to your task before planning or editing:

| Spec File | When to Read |
|---|---|
| [`docs/specs/architecture.md`](docs/specs/architecture.md) | System topology, `main.go` wiring, environment variables, CI/CD, Cloud Run deploy, nightly DB backups & restore ops |
| [`docs/specs/backend-api.md`](docs/specs/backend-api.md) | HTTP routes (109 endpoints), `ServeHTTP` middleware chain, auth cookies, CSRF, Redis/in-memory rate limiting, CORS, gzip, logging, `watch_region` |
| [`docs/specs/backend-domains.md`](docs/specs/backend-domains.md) | Go domain services (`backend/internal/*` — 17 domain packages + `postgres` + `paging` + `testutil` + `timefmt` + `ttlcache`), business rules, algorithms (recommendations, TMDB search, imports, rewatches, moderation), `postgres.Store` patterns, Go testing |
| [`docs/specs/database.md`](docs/specs/database.md) | Effective PostgreSQL 17 schema (all 31 tables, 13 enums, 2 views, 14 functions, 25 triggers, 2 `pg_cron` jobs), backend-owned security posture, migration authoring checklist |
| [`docs/specs/frontend.md`](docs/specs/frontend.md) | React 19 app shell, client routes & guards, `apiFetch` (CSRF/429/Cloudflare challenge recovery), TanStack Query keys/optimistic batching, feature modules, CSS design system, Vitest conventions |
| [`docs/specs/seo-and-edge.md`](docs/specs/seo-and-edge.md) | Cloudflare Pages `functions/_middleware.js`, `_routes.json`, `_headers`, dual CSP/nonce strategy, crawler HTML snapshots, 3-way SEO indexing parity, sitemaps, JSON-LD |

---

## 2. Repository Map

```text
quack_track/
├── AGENTS.md                   # This file (primary agent guide)
├── CLAUDE.md                   # Pointer to AGENTS.md
├── README.md                   # Human setup & deployment guide
├── package.json                # Root dev helper (`npm run backend`)
├── cloudbuild.yaml             # Cloud Build -> Artifact Registry -> Cloud Run deploy
├── .github/workflows/ci.yml    # CI: frontend lint/test/build + backend test/build
├── backend/                    # Go 1.27 stdlib HTTP API (module: quacktrack/backend)
│   ├── cmd/quacktrack/         # Entrypoint, DI wiring, hourly suspension-expiry and expired-ban purge loop
│   ├── internal/
│   │   ├── config/             # .env + os.Environ loader (`DATABASE_URL` normalization)
│   │   ├── httpapi/            # HTTP server, middleware, 109 routes, gzip, Redis/mem rate limiter
│   │   ├── postgres/           # Single `*postgres.Store` (pgxpool) implementing all 16 store interfaces
│   │   ├── auth/               # `{qt-sha256-bcrypt}` peppered password hashing, opaque token generation/hashing
│   │   ├── app/                # Registration, login, sessions, reset, verification, export, follows
│   │   ├── catalog/            # TMDB client, query rewriting/reranking, import matching, watch providers
│   │   ├── library/            # Watchlists, progress, seasons, specials, rewatches, airing soon, imports
│   │   ├── reviews/            # Media/season/episode reviews, votes, Wilson ranking
│   │   ├── collections/        # Named, ordered collections + auto-planning integration
│   │   ├── feed/               # Activity feed, manual posts, likes, comments
│   │   ├── paging/             # Shared JSON page envelope, clamping, and windowing
│   │   ├── notifications/      # Inbox, unread counts, mark-read
│   │   ├── profilemedia/       # Hand-rolled AWS SigV4 presigned Cloudflare R2 uploads
│   │   ├── recommendations/    # Hybrid v1 recommender, 12h cache, telemetry events
│   │   ├── reports/            # Abuse report submission
│   │   ├── moderation/         # Self/staff deletion + 3-warn suspend / 5-warn ban ladder
│   │   ├── admin/              # Staff stats, report queue, user sanctions, audit log, neighbor refresh
│   │   ├── announcements/      # Site banners (`home`, `social`)
│   │   ├── calendar/           # Private hashed-token RFC 5545 iCal (`.ics`) feed
│   │   ├── email/              # Resend REST HTML/text email sender
│   │   ├── seo/                # Crawler snapshot payloads, JSON-LD, robots.txt, XML sitemaps
│   │   ├── testutil/           # Assertions shared by the domain packages' tests
│   │   ├── timefmt/            # UTC RFC 3339 timestamps for API responses
│   │   └── ttlcache/           # Bounded TTL + singleflight cache shared by catalog, recommendations and seo
│   └── Dockerfile              # Multi-stage distroless static Linux binary
├── frontend/                   # React 19, TypeScript 6, Vite 8, TanStack Query 5, React Router 7
│   ├── index.html              # Static metadata, Bunny Fonts, `/assets/` icons & manifest
│   ├── public/                 # `_routes.json`, `_headers`, `/assets/` icons/PWA manifest, `/favicon.svg` probe
│   ├── functions/_middleware.js# Cloudflare Pages Functions edge proxy, crawler SSR & CSP headers
│   └── src/                    # Feature-modular SPA (`api/`, `pages/`, `components/`, domain dirs)
├── supabase/
│   ├── config.toml             # Local Supabase CLI config (PostgreSQL 17, port 54322)
│   └── migrations/             # 44 sequential SQL migrations (source of truth for DB schema)
├── ops/cloud-build/            # Path filter for the production Cloud Build trigger
├── ops/db-backup/              # Nightly Cloud Run Job `pg_dump` to GCS, atomic restore, alert script
└── docs/
    ├── specs/                  # Authoritative current-state technical specifications
    ├── superpowers/            # Historical planning/spec archives (legacy Spring Boot era)
    └── design-reference/       # Historical static JSX UI prototype
```

---

## 3. Development & Verification Commands

### Local Development
```bash
# 1. Start local Supabase PostgreSQL 17 (requires Docker)
npx supabase start
npx supabase db reset            # Wipe local DB and cleanly reapply all migrations

# 2. Run Go backend (port 8080; reads backend/.env)
npm run backend                  # or: cd backend && go run ./cmd/quacktrack

# 3. Run Vite frontend dev server (port 5173; proxies /api -> http://localhost:8080)
cd frontend && npm run dev
```

### Required Verification Gates (Match `.github/workflows/ci.yml`)
Run these before concluding any change that touches the corresponding layer:

```bash
# Backend (runs 100% offline — uses MemoryStore, inline fakes, and miniredis)
cd backend && go test -race ./...
cd backend && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/quacktrack ./cmd/quacktrack

# Frontend (ESLint + Vitest/jsdom + tsc -b && vite build)
cd frontend && npm run lint
cd frontend && npm test
cd frontend && npm run build
```

### Keeping Verification Cheap
The gates above are required **once per finished change**. While iterating, run only what the edit can affect:

- **Scope test runs**: `npx vitest run src/<dir>/<file>.test.tsx` or `npx vitest related --run <changed files>` in `frontend/`, and `go test ./internal/<pkg>/...` in `backend/`. A full frontend run costs roughly 55 CPU-seconds; a scoped one costs a few.
- **Gate only the layers you touched**: a frontend-only change does not need the Go gates, and the reverse. Docs-only changes need neither.
- **Do not repeat a gate on an unchanged tree**: if nothing was edited since a full run passed, cite that run.
- **Start Docker/Supabase only for SQL or migration work** (see the caveat below), start it once, and reuse it for the rest of the session. A cold Docker Desktop start takes about two minutes.

> **Important testing caveat:** Most `backend/internal/postgres/*_test.go` tests only cover pool config and row-scanner error mapping — **they do not execute SQL against Postgres**. Whenever you change SQL in `backend/internal/postgres/` or add a migration in `supabase/migrations/`, verify the migration cleanly applies (`npx supabase db reset`) and run the live local Postgres smoke suite (`QUACKTRACK_LOCAL_PG_URL="postgresql://postgres:postgres@127.0.0.1:54322/postgres" go test -v -run TestLocalPostgresSmoke ./internal/postgres`) plus any affected query paths when Docker is available.

---

## 4. Non-Negotiable Architectural Invariants

Violating any of these will cause silent security regressions, SEO de-indexing, or production outages:

1. **Backend-Owned Auth & Database Boundary**
   - The frontend communicates **only** with the Go backend over HTTP (`credentials: 'include'`). Never add a browser-side Supabase client or Supabase Auth dependency.
   - All database tables live in `public` (domain data) or `private` (credentials, sessions, tokens, reports, warnings, audit log, calendar feed hashes).
   - **Never** grant `anon`, `authenticated`, or `PUBLIC` access to app tables, sequences, views, or functions. Every new table MUST enable Row Level Security (`ALTER TABLE ... ENABLE ROW LEVEL SECURITY`), explicitly revoke `PUBLIC`/`anon`/`authenticated`, and add a `quacktrack_app` policy. Every new SQL function MUST set `set search_path = ''`.

2. **Exact HTTP Middleware Order (`backend/internal/httpapi/server.go`)**
   - `ServeHTTP` runs in strict order: `newRequestWriter` + `defer recoverPanic` -> `applySecurityHeaders` -> `applyCacheHeaders` -> `checkOriginSecret` (403 for requests that skipped Cloudflare) -> `handleCORS` (preflight short-circuit) -> `checkRateLimit` -> `checkCSRF` -> pooled stdlib `gzipResponseWriter` (when client accepts gzip) -> `mux.ServeHTTP`.
   - Never expose raw internal errors in HTTP responses: domain errors must implement `HTTPStatus() int` and `HTTPMessage() string` (or use `httpapi.NewHTTPError`); everything else becomes HTTP 500 and is logged with `X-Request-ID`.
   - Distinguish **missing records** (`ErrUserNotFound`, `ErrSessionNotFound`, `pgx.ErrNoRows`) from **DB/infrastructure errors** so outages return `500` and get logged rather than masquerading as `401`/`400`/`404`.
   - Never log raw tokens, passwords, query strings, or calendar feed paths (`/api/calendar/*` is redacted to `/api/calendar/[token]` in `logging.go`).

3. **Three-Way Route & SEO Parity**
   - Public routes, canonical slugs, and indexing thresholds are enforced in **three** places that MUST stay in sync:
     1. `frontend/src/App.tsx` + `frontend/src/seo/robots.ts` + `frontend/src/routing/seoUrls.ts`
     2. `frontend/functions/_middleware.js` (`KNOWN_SPA_ROUTE_PATTERNS`, `PUBLIC_SEO_PATH_PATTERN`, `NOINDEX_APP_PATH_PATTERN`)
     3. `backend/internal/seo/service.go` + `backend/internal/postgres/seo.go`
   - Adding a frontend route without adding it to `KNOWN_SPA_ROUTE_PATTERNS` in `_middleware.js` causes Cloudflare Pages to serve that route with **HTTP 404 + `x-robots-tag: noindex`**!
   - **Review-backed media indexing**: Movie, TV, specials, and episode pages are `index,follow` **only** when they have at least one live public community review; otherwise `noindex,follow`. Person pages are **always** `noindex,follow` with plain-text (unlinked) credits to prevent TMDB crawl traps. `SyncMedia` must **never** insert new `public.media` rows on crawler/catalog visits.

4. **Cloudflare Edge & Browser Resilience**
   - Keep `frontend/functions/_middleware.js`'s enforced `content-security-policy` free of `script-src` and `default-src` until the per-request nonce `content-security-policy-report-only` policy is proven clean against Cloudflare Bot Fight Mode's injected inline script.
   - Keep favicons and PWA assets under `/assets/` (excluded from `_routes.json` and Cloudflare page challenges), and keep `/favicon.svg` at root (used by `frontend/src/api/challengeRecovery.ts` to probe `cf-mitigated: challenge` when `cf_clearance` expires mid-session).
   - Keep `useMe()` in `frontend/src/auth/queryHooks.ts` configured with `retry: false` and `retryOnMount: false`. Changing `retryOnMount` causes an infinite unmount/remount refetch loop whenever the API is unreachable.
   - Do **not** store `Vary: User-Agent` in Cloudflare's `caches.default` (Cloudflare refuses to cache it); crawler snapshot cache entries must store `Vary: Accept-Encoding` under the synthetic crawler-only cache key.

5. **Domain & Data Integrity Rules**
   - **Media variants**: TV specials are modeled as a separate `public.media` row with `media_variant = 'specials'`, `parent_media_id`, and `variant_season_number = 0`. Library, review, collection, and SEO code must preserve `variant` (`main` vs `specials`) and force specials season numbers to `0`.
   - **Account deletion & ban purge ordering**: Always delete R2 profile media (`ProfileMedia.DeleteUserMedia`) **before** deleting the `public.users` row so object-storage errors leave the DB row intact for retry.
   - **Secret tokens**: Session cookies, password reset tokens, email verification tokens, and calendar feed tokens are 32 random bytes (`base64.RawURLEncoding`) stored **only as SHA-256 hashes** (`base64.RawURLEncoding(sha256(token))`).
   - **Styling**: No Tailwind or CSS-in-JS. Use semantic CSS custom properties from `frontend/src/index.css` (`--bg`, `--bg-card`, `--text`, `--accent`, etc.) supporting both dark (default) and `[data-theme='light']`. Note that desktop viewports (`> 1024px`) set `:root { zoom: 1.25; }`.

6. **Minimal Dependencies — Prefer In-House Implementations Over Third-Party Libraries**
   - Only add a new third-party library when it is a genuine **MUST** (e.g., low-level cryptographic primitives, database/Redis wire drivers, or complex binary codecs).
   - Whenever a feature can be reliably implemented in-house with the Go standard library, native Web APIs, or focused project code, **write our own implementation** — even if it takes more effort — to minimize supply-chain/exploit exposure and keep full control over the system.
   - Follow the existing precedent across this repo: hand-rolled AWS SigV4 R2 client (`backend/internal/profilemedia/r2.go`), stdlib `net/http` server & middleware (including pooled `compress/gzip` compression in `backend/internal/httpapi/gzip.go` and the bounded singleflight TTL cache in `backend/internal/ttlcache` used by `catalog`/`seo`), custom RFC 5545 `.ics` generator (`backend/internal/calendar/ics.go`), custom CSV parser (`frontend/src/imports/csv.ts`), native `<canvas>` cropper (`frontend/src/profile/cropImage.ts`), and zero CSS/UI-kit/mocking frameworks.
   - Do not add packages to `backend/go.mod` or `frontend/package.json` without a clear necessity that cannot be cleanly solved in-house.

7. **Documentation Must Stay in Sync With Code Changes**
   - Whenever you make changes that affect documented architecture, HTTP routes, middleware, caching, domain services/algorithms, database schema/migrations/triggers/indexes/RLS, frontend routing/data patterns/styling, Cloudflare edge rules/SEO, deployment/CI/backup ops, or known quirks, you **MUST** update the affected documentation (`docs/specs/*.md`, `AGENTS.md`, and `README.md` if impacted) in the same change before finishing or committing.
   - Treat `docs/specs/` and `AGENTS.md` as live engineering contracts: do not leave stale counts, outdated invariants, or resolved quirks behind after modifying a subsystem.

---

## 5. Common Change Playbooks

### Adding a Backend Endpoint or Domain Feature
1. Define/update domain types, validation, sentinel/HTTP errors (`errors.go` with `HTTPStatus()`/`HTTPMessage()`), and `Store` interface in `backend/internal/<domain>/`.
2. Implement the store method(s) in **both** `backend/internal/<domain>/memory_store.go` (for unit tests) and `backend/internal/postgres/<domain>.go` (for production).
3. Wire any new service or interface into `backend/cmd/quacktrack/main.go` and `backend/internal/httpapi/server.go` (`ServerConfig`, `routes()`).
4. Add handler + request/response DTOs in `backend/internal/httpapi/<domain>.go`, and declare access on the route with `withUser(s.requireAuthenticatedUser|requireAdminUser|requireOwnerUser, handler)` (public handlers use `viewerIDOrNil`).
5. Check `rateLimitFor()` in `backend/internal/httpapi/rate_limit.go` and `applyCacheHeaders()` in `backend/internal/httpapi/security.go` to ensure the new route gets the intended rate-limit bucket and `Cache-Control` header.
6. Add unit tests in both `backend/internal/<domain>/*_test.go` and `backend/internal/httpapi/*_test.go`; run `cd backend && go test -race ./...`.
7. Update `docs/specs/backend-api.md`, `docs/specs/backend-domains.md`, and `AGENTS.md` (if route counts, middleware, or invariants changed).

### Adding a Database Migration
1. Create `supabase/migrations/<YYYYMMDDHHMMSS>_<snake_case_name>.sql` (14-digit UTC timestamp).
2. Follow the defensive DDL + security checklist in [`docs/specs/database.md`](docs/specs/database.md#5-migration-authoring-checklist): idempotent clauses, explicit FK & partial indexes, `ENABLE ROW LEVEL SECURITY`, `REVOKE ALL` from `PUBLIC`/`anon`/`authenticated`, `quacktrack_app` policy/grants, `set search_path = ''` on functions, and safe `pg_cron` availability/privilege guards.
3. Avoid referencing newly added enum values directly in the same transaction without `::text` casts.
4. Update `backend/internal/postgres/export.go` if the new table stores user-owned personal data that belongs in account exports.
5. Verify with `npx supabase db reset` (and `TestLocalPostgresSmoke` when SQL store queries also changed).
6. Update `docs/specs/database.md` (and `AGENTS.md` counts/notes) to reflect the new migration, tables, indexes, functions, triggers, or policies.

### Adding a Frontend Route, Feature, or Mutation
1. Add typed API calls in `frontend/src/<domain>/api.ts` using `apiFetch` (never raw `fetch` against `/api/`, except direct R2 presigned `PUT` uploads).
2. Add TanStack Query hooks in `frontend/src/<domain>/queryHooks.ts` with consistent query keys and targeted cache invalidation (or rollback-safe optimistic updates), forwarding `AbortSignal` on read queries.
3. If adding a page/route:
   - Lazy-load it in `frontend/src/App.tsx`, update `pageForPath()` / `frontend/src/routes.ts` if needed, and add `<Seo ... />` (plus `<JsonLd ... />` on public pages).
   - Update `KNOWN_SPA_ROUTE_PATTERNS` (and `NOINDEX_APP_PATH_PATTERN` / `PUBLIC_SEO_PATH_PATTERN`) in `frontend/functions/_middleware.js`.
   - If the route is a public indexable page, also add crawler snapshot support in `backend/internal/seo/service.go` and test parity in `frontend/src/seo/cloudflareSeoProxy.test.ts` and `backend/internal/seo/service_test.go`.
4. Respect strict TypeScript settings (`verbatimModuleSyntax: true`, `erasableSyntaxOnly: true`, `noUnusedLocals: true`, `noUnusedParameters: true`) and ESLint React Hooks v7 rules.
5. Add Vitest tests (`*.test.ts(x)`) mocking `fetch` via `vi.stubGlobal('fetch', ...)` (CSRF is skipped in test mode unless `VITE_TEST_ENABLE_CSRF=true`). Run `npm run lint && npm test && npm run build`.
6. Update `docs/specs/frontend.md` (and `docs/specs/seo-and-edge.md` / `AGENTS.md` if routes, edge headers, or SEO behavior changed).

---

## 6. Known Quirks & Subtle Details to Watch Out For

- **Email verification is informational, not write-gated**: `emailVerified` displays a badge and a synthetic notification prompt (`frontend/src/notifications/emailVerification.ts`), but no backend route rejects unverified users.
- **The critic badge is not a role**: `public.users.is_critic` only shows `CriticBadge.tsx` beside the username and grants no permissions. There is no endpoint or admin control for it; grant or revoke it with a SQL update.
- **Release-date gating scope**: `library/service.go` enforces release/air dates on ratings, completions, and episode progress; `MediaPage.tsx` and `EpisodePage.tsx` also disable/hide review composers for unreleased targets, while `reviews/service.go` validates TMDB target existence without checking release dates.
- **`admin` vs `moderation` sanction defaults**: `moderation.Service` reads `APP_MODERATION_SUSPENSION_DAYS` / `APP_MODERATION_BAN_APPEAL_DAYS` and auto-escalates at 3 warnings (suspend) and 5 warnings (ban). `admin.Service` hardcodes default 7d suspend / 30d ban durations and `admin.WarnUser` does not auto-escalate.
- **Announcement title prefix typo**: `frontend/src/announcements/format.ts` intentionally uses `'Announcment: '` (missing the second `e`, asserted by tests) — do not rename casually without checking UI tests.
