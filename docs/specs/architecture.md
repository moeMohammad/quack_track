# Architecture, Configuration, Deployment & Ops Spec

Authoritative reference for QuackTrack's runtime topology, Go backend startup wiring, environment configuration, CI/CD pipelines, and nightly database backup/restore operations.

---

## 1. System Topology

QuackTrack is a three-layer monorepo with a strict single-backend data boundary:

```text
Browser / Search Crawler
   │
   ▼
Cloudflare Pages (quacktrack.tv)
   ├── Static React 19 SPA (frontend/dist)
   └── Pages Functions Middleware (frontend/functions/_middleware.js)
         ├── Adds security headers + per-request nonce Report-Only CSP to HTML
         ├── Proxies /robots.txt & /sitemap*.xml -> Go API
         └── Serves edge-cached crawler HTML snapshots via GET /api/seo/render
   │
   │  HTTPS + HttpOnly cookies (qt_session, qt_csrf) + X-XSRF-TOKEN
   ▼
Google Cloud Run — Go 1.27 API (quacktrack-api, europe-west3, 512Mi / 1 CPU / cpu-boost / HTTP/2 / concurrency 80 / max 3)
   ├── Supabase PostgreSQL 17 (direct connection, port 5432; pgxpool)
   ├── Upstash Redis (EU regional, rediss://; shared Lua rate limiting, memory fallback)
   ├── TMDB API v3 (catalog metadata, search, watch providers, import matching)
   ├── Cloudflare R2 (S3-compatible SigV4 presigned PUT/HEAD/DELETE for avatars/banners)
   └── Resend REST API (verification, password reset, moderation emails)
```

### Core Boundary Rules
- **No client-side Supabase**: The browser never talks to Supabase Auth, PostgREST, Realtime, or Storage. All Supabase Data API roles (`anon`, `authenticated`) are revoked at the database level.
- **Direct browser-to-R2 uploads**: Profile avatars and banners are cropped to WebP in the browser, authorized via presigned URL from the Go API, uploaded straight to R2, and verified via R2 `HEAD` before persisting the CDN URL (`https://cdn.quacktrack.tv/...`).

---

## 2. Backend Entrypoint & Startup Wiring (`backend/cmd/quacktrack/main.go`)

1. **Structured logging**: `slog.SetDefault(httpapi.NewLogger(os.Stderr))` — JSON formatted with Cloud Logging attribute remapping (`level` -> `severity`, `WARN` -> `WARNING`, `msg` -> `message`).
2. **Configuration**: `config.Load(".env", "backend/.env", "../backend/.env")`. Exits fatally (`os.Exit(1)`) on file read error (ignoring missing files) or empty `DATABASE_URL`.
3. **Signal handling**: `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)`.
4. **Database pool**: `postgres.Connect(ctx, cfg.DatabaseURL, cfg.DatabaseMaxConns)` -> `store := postgres.New(pool)` (`defer pool.Close()`). Applies Cloud Run-safe defaults unless overridden in `DATABASE_URL`: `MaxConnIdleTime=5m`, `MaxConnLifetime=30m`, `MaxConnLifetimeJitter=2m`, `HealthCheckPeriod=30s`, `ConnectTimeout=5s`, `statement_timeout=15000` (ms), and `idle_in_transaction_session_timeout=30000` (ms). One `*postgres.Store` satisfies all 16 domain store interfaces.
5. **Optional integrations**:
   - **Resend (`internal/email`)**: Enabled iff both `RESEND_API_KEY` and `RESEND_FROM_EMAIL` are non-blank. Otherwise `app`, `moderation`, and `admin` receive `NoopEmailSender{}`.
   - **Cloudflare R2 (`internal/profilemedia`)**: Enabled iff `ENDPOINT`, `BUCKET`, `ACCESS_KEY_ID`, and `SECRET_ACCESS_KEY` are all non-blank (fatally exits if endpoint URL is malformed). Otherwise `DisabledStorage{}` returns HTTP `503`.
   - **TMDB (`internal/catalog`)**: Always instantiated; missing `TMDB_READ_ACCESS_TOKEN` fails per-request at call time.
   - **Upstash Redis (`internal/httpapi`)**: Enabled iff `APP_REDIS_ENABLED=true` and `UPSTASH_REDIS_URL` is non-blank. Invalid URL or runtime outage logs an error and falls back to the in-memory limiter.
6. **Service graph**:
   - `profileMediaService` -> injected into `app.Service` (for R2 cleanup on self-delete/ban-purge), `admin.Service` (R2 cleanup on anonymization) and `httpapi.Server`.
   - `catalogService` -> configured with `WithCommunityStats(store)` and `WithMediaCacheRefresher(store)`; injected into `library`, `reviews`, `collections`, `recommendations` (`NewCatalogCandidateProvider`), and `seo`.
   - `calendar.NewService(store, libraryService, cfg.SEOSiteURL)`.
   - `seoService` -> receives `Catalog`, `seoProfileProvider{service}`, `Reviews`, `Collections`.
7. **HTTP server**: `apiServer := httpapi.NewServer(...)` (`defer apiServer.Close()` closes the Redis client on shutdown) wrapped in `&http.Server{Addr: cfg.Addr, Handler: apiServer, Protocols: h1+h2c, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 120 * time.Second}` using Go 1.27's native `http.Protocols` (`SetHTTP1(true)` + `SetUnencryptedHTTP2(true)` for Cloud Run `--use-http2`).
8. **Background jobs**:
   - **Suspension expiry**: the same hourly run first calls `service.LiftExpiredSuspensions`, which reactivates accounts whose `suspended_until` has passed.
   - **Expired-ban purge**: `go runPeriodically(ctx, time.Minute, time.Hour, ...)` calls `service.PurgeExpiredBans(ctx, time.Now().UTC())` with a `2 * time.Minute` timeout. Runs 1 minute after boot (designed for Cloud Run freeze/restart lifecycles) and hourly thereafter; overlapping runs across instances are safe because the purge (before deleting R2 media) and `DeleteBannedUser` recheck `account_status = 'banned' AND ban_delete_after <= now`.
   - **Stale media metadata refresh**: when `TMDB_READ_ACCESS_TOKEN` is configured, `go runPeriodically(ctx, 2*time.Minute, 30*time.Minute, ...)` calls `catalogService.RefreshStaleMedia(ctx, store, 7*24*time.Hour, 40)` with a `2 * time.Minute` timeout so posters and display metadata in `public.media` (and user libraries) stay current even for titles nobody opens directly.
9. **Graceful shutdown**: On `SIGINT`/`SIGTERM`, runs `server.Shutdown` with a 10-second timeout, then closes `apiServer` (Redis) and the DB pool.

---

## 3. Configuration Reference

### Backend Loading Rules (`backend/internal/config/config.go`)
- Loads `.env` files in order (`.env`, `backend/.env`, `../backend/.env`); later files override earlier ones; `os.Environ()` overrides all files.
- `parseProperties` skips blank lines and `#` comments, splits on first `=`, trims whitespace, and does **not** strip quotes or `export ` prefixes.
- `normalizeDatabaseURL` splits on the **last** `@` and re-escapes username/password via `url.UserPassword` so raw special characters work.
- Legacy `SPRING_DATASOURCE_URL` (`jdbc:postgresql://...`) + `_USERNAME`/`_PASSWORD` fallback still exists if `DATABASE_URL` is empty.
- A true/false or number setting that cannot be parsed stops startup with an error naming it; an empty one uses the default. Values themselves are not checked: production security flags rely on `cloudbuild.yaml`.

### Backend Environment Variables

| Variable(s) | Default | Production (`cloudbuild.yaml`) | Notes |
|---|---|---|---|
| `PORT` / `SERVER_PORT` | `8080` | `8080` (Cloud Run) | `PORT` wins over `SERVER_PORT` |
| `DATABASE_URL` | `""` (**required**) | Secret `supabase-db-url` | Direct PG 17 URL (`sslmode=require` in prod, `disable` locally) |
| `APP_DB_MAX_CONNS` | `10` | `10` | Ignored if URL specifies `pool_max_conns` |
| `GOMEMLIMIT` | *(Go runtime)* | `400MiB` | ~78% of Cloud Run `512Mi` container memory |
| `APP_AUTH_PASSWORD_PEPPER` | `""` | Secret `app-auth-password-pepper` | Combined with SHA-256 prehash before bcrypt |
| `APP_AUTH_COOKIE_NAME` | `qt_session` | `qt_session` | HttpOnly session cookie |
| `APP_AUTH_COOKIE_SECURE` | `false` | `true` | Must be `true` over HTTPS |
| `APP_AUTH_COOKIE_SAME_SITE` | `Lax` | `Lax` | `Lax`, `Strict`, or `None` |
| `APP_AUTH_SESSION_DAYS` | `7` | `7` | Sliding session lifetime (`app.NewService` & `httpapi.NewServer` default `0` to `14`; `.env.example` and `.env.development.example` show `14`) |
| `APP_CSRF_ENABLED` | `true` | `true` | Double-submit HttpOnly cookie CSRF |
| `APP_CSRF_COOKIE_NAME` | `qt_csrf` | `qt_csrf` | |
| `APP_CSRF_HEADER_NAME` | `X-XSRF-TOKEN` | `X-XSRF-TOKEN` | |
| `APP_CSRF_COOKIE_SECURE` | `false` | `true` | |
| `APP_CSRF_COOKIE_SAME_SITE` | `Lax` | `Lax` | |
| `APP_RATE_LIMIT_ENABLED` | `true` | `true` | |
| `APP_RATE_LIMIT_LOGIN_{PERMITS,WINDOW_SECONDS}` | `10` / `300` | `10` / `300` | IP-keyed |
| `APP_RATE_LIMIT_REGISTER_{PERMITS,WINDOW_SECONDS}` | `5` / `300` | `5` / `300` | IP-keyed |
| `APP_RATE_LIMIT_PASSWORD_{PERMITS,WINDOW_SECONDS}` | `5` / `900` | `5` / `900` | IP-keyed (forgot/reset/verify-email) |
| `APP_RATE_LIMIT_RESEND_VERIFICATION_{PERMITS,WINDOW_SECONDS}` | `3` / `900` | `3` / `900` | IP-keyed |
| `APP_RATE_LIMIT_WRITE_{PERMITS,WINDOW_SECONDS}` | `60` / `60` | `60` / `60` | Session-keyed (IP fallback) |
| `APP_RATE_LIMIT_PROFILE_UPLOAD_{PERMITS,WINDOW_SECONDS}` | `10` / `300` | `10` / `300` | Session-keyed (IP fallback) |
| `APP_RATE_LIMIT_ADMIN_{PERMITS,WINDOW_SECONDS}` | `120` / `60` | `120` / `60` | Session-keyed (IP fallback); all `/api/admin/*` methods |
| `APP_REDIS_ENABLED` | `false` | `true` | Enables shared Redis rate limiter |
| `UPSTASH_REDIS_URL` | `""` | Secret `upstash-redis-url` | `rediss://...` Redis protocol URL |
| `APP_TRUST_FORWARDED_HEADERS` | `false` | `true` | Trusts `X-Forwarded-For` (rightmost entries only), `X-Forwarded-Proto`, `CF-IPCountry` |
| `APP_ORIGIN_SECRET` | `""` (check off) | Secret `cloudflare-origin-secret` | Must match the `X-Origin-Secret` header, which the Cloudflare Worker `quacktrack-api-proxy` adds, on every request; otherwise `403` |
| `APP_HSTS_ENABLED` / `APP_HSTS_MAX_AGE_SECONDS` | `false` / `31536000` | `true` / `31536000` | Emitted only on TLS or trusted `X-Forwarded-Proto: https` |
| `APP_CONTENT_SECURITY_POLICY` | Restrictive self policy | Same | Applied to API responses |
| `APP_PERMISSIONS_POLICY` | `camera=(), ...` | Same | Applied to API responses |
| `APP_CORS_ALLOWED_ORIGINS` | Local Vite ports (`5173`, `4173`) | `https://quacktrack.tv,https://www.quacktrack.tv` | Exact-match comma-separated list |
| `APP_PASSWORD_RESET_FRONTEND_BASE_URL` | `http://localhost:5173` | `https://quacktrack.tv` | Target for `/reset-password?token=...` |
| `APP_PASSWORD_RESET_TOKEN_MINUTES` | `30` | `5` | |
| `APP_EMAIL_VERIFICATION_FRONTEND_BASE_URL` | `http://localhost:5173` | `https://quacktrack.tv` | Redirect target after verify |
| `APP_EMAIL_VERIFICATION_BACKEND_BASE_URL` | `http://localhost:8080` | `https://api.quacktrack.tv` | Link target in verification email |
| `APP_EMAIL_VERIFICATION_TOKEN_MINUTES` | `60` | `60` | |
| `RESEND_API_KEY` | `""` | Secret `resend-api-key` | Optional locally |
| `RESEND_FROM_EMAIL` | `""` | `QuackTrack <noreply@mail.quacktrack.tv>` | Must be non-blank with `RESEND_API_KEY` to enable email |
| `APP_PUBLIC_SITE_URL` | `http://localhost:5173` | `https://quacktrack.tv` | Used by `seo` and `calendar` |
| `APP_SEO_SITEMAP_PAGE_SIZE` | `5000` | `5000` | URLs per sitemap XML shard |
| `APP_SEO_CACHE_SECONDS` | `3600` | `3600` | `s-maxage` / `max-age` for SEO responses |
| `PROFILE_MEDIA_R2_{ENDPOINT,REGION,BUCKET}` | `""` / `auto` / `""` | R2 endpoint / `auto` / `quacktrack` | Optional locally |
| `PROFILE_MEDIA_R2_{ACCESS_KEY_ID,SECRET_ACCESS_KEY}` | `""` | Secrets `profile-media-r2-*` | |
| `PROFILE_MEDIA_PUBLIC_BASE_URL` | `""` | `https://cdn.quacktrack.tv` | Public CDN prefix |
| `PROFILE_MEDIA_UPLOAD_EXPIRY_SECONDS` | `600` | `600` | Presigned PUT lifetime |
| `PROFILE_MEDIA_{AVATAR,BANNER}_MAX_BYTES` | `2097152` / `5242880` | `2 MiB` / `5 MiB` | Enforced on upload & HEAD verification |
| `TMDB_READ_ACCESS_TOKEN` (fallback `TMDB_API_KEY`) | `""` | Secret `tmdb-api-key` | Bearer token for TMDB v3 |
| `TMDB_BASE_URL` / `TMDB_LANGUAGE` | `https://api.themoviedb.org/3` / `en-US` | Same | |
| `TMDB_WATCH_REGION` / `TMDB_WATCH_REGION_OVERRIDE` | `US` / `false` | `US` / `false` (default) | Fallback watch-provider region |
| `APP_MODERATION_{SUSPENSION_DAYS,BAN_APPEAL_DAYS,SUPPORT_EMAIL}` | `7` / `30` / `support@quacktrack.tv` | `7` / `30` / `support@quacktrack.tv` | Used by `moderation.Service` (`SupportEmail` also used by `admin.Service`) |

### Frontend Environment Variables
- `VITE_API_BASE_URL`: Public Go API base URL (e.g., `http://localhost:8080` locally, `https://api.quacktrack.tv` in prod). When unset, the app calls same-origin `/api`, which the Vite dev server proxies to `http://localhost:8080`.
- `VITE_PUBLIC_SITE_URL`: Canonical site origin used for Open Graph, canonical `<link>`, and JSON-LD URLs (`http://localhost:5173` locally, `https://quacktrack.tv` in prod).
- `SEO_BACKEND_ORIGIN` (Cloudflare Pages runtime env, not `VITE_*`): Upstream Go API origin for `frontend/functions/_middleware.js` (defaults to `https://api.quacktrack.tv`). Do not point it at the `run.app` URL: requests that skip the Worker lack `X-Origin-Secret` and get `403`.
- `VITE_TEST_ENABLE_CSRF` (Vitest only): Opts in to CSRF enforcement inside `apiFetch` during unit tests.

---

## 4. CI/CD & Container Builds

- **GitHub Actions (`.github/workflows/ci.yml`)**: Runs on PRs, pushes to `main`, and `workflow_dispatch`. New commits cancel older runs of the same PR; pushes to `main` never cancel each other, because each run only covers its own push:
  - `changes` job: Pure-git path filter on PRs (diff against the base branch) and pushes to `main` (diff against the previous tip) (`frontend/` or `.github/workflows/ci.yml` -> `frontend`; `backend/` or `.github/workflows/ci.yml` -> `backend`). Runs both stacks on `workflow_dispatch` and when the previous tip is unknown (e.g. after a force push).
  - `frontend` job (Node 24): `npm ci --prefer-offline --no-audit --no-fund` -> `npm run lint` -> `npm test` -> `npm run build` -> uploads `frontend/dist/` (7-day retention on `workflow_dispatch` only).
  - `backend` job (Go version from `backend/go.mod`, i.e., 1.27): restores the newest Go module/build cache saved by `main` (keyed per commit, since `setup-go`'s own cache only refreshes when `go.sum` changes) -> `go test -race ./...` -> `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/quacktrack ./cmd/quacktrack` -> uploads binary (7-day retention on `workflow_dispatch` only).
- **Backend Docker (`backend/Dockerfile` & `backend/.dockerignore`)**: Multi-stage build from `golang:1.27-alpine` (`CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH}`) into `gcr.io/distroless/static-debian13:nonroot`, exposing port `8080`. `.dockerignore` excludes local `.env*`, `dist/`, tests, and IDE/OS junk from the build context.
- **Cloud Build (`cloudbuild.yaml`)**: Builds the Docker image (no `--cache-from`: the pushed image holds only the final stage, so it cannot supply the Go build layers) tagged `:$COMMIT_SHA` and `:latest`, pushes `:$COMMIT_SHA` (`Push`) and `:latest` (`Push-Latest`, running in parallel with `Deploy` once `Push` completes) to `europe-west3-docker.pkg.dev/quacktrack-495916/cloud-run-source-deploy/$REPO_NAME/quacktrack-api`, then deploys to Cloud Run (`--memory=512Mi --cpu=1 --cpu-boost --concurrency=80 --timeout=150 --max-instances=3 --use-http2 --allow-unauthenticated`, `GOMEMLIMIT=400MiB`) with 7 GCP Secret Manager bindings.
- **Root dev runner (`npm run backend`)**: Builds `backend/dist/quacktrack` and runs it in place of the shell, so stop signals reach the server directly.
- **Deploy trigger connection**: The trigger starts on pushes to `main` only while the Google Cloud Build GitHub App has access to this repository and the repository is connected under Cloud Build > Triggers (region `global`). Renaming or recreating the repository breaks this silently: manual runs still work, but pushes start no build.
- **Deploy trigger paths**: `ops/cloud-build/set-trigger-paths.sh` limits the trigger to pushes touching `backend/**` or `cloudbuild.yaml` (the filter is stored on the trigger in GCP, so it must be run once by a project admin, with `jq` installed). It re-imports the whole trigger config because the API rejects a partial update. Skipped pushes do not deploy, so use "Run trigger" in Cloud Build to redeploy without a backend change, e.g. to pick up a rotated secret.

---

## 5. Database Backup & Restore Ops (`ops/db-backup/`)

Independent nightly logical backup of Supabase PostgreSQL 17 (since Supabase Free does not include automated backups). Does **not** back up Supabase-managed schemas (`auth`, `storage`, `vault`, `realtime`) or Cloudflare R2 profile images.

- **Schedule & Runtime**: Cloud Run Job `quacktrack-db-backup` (`europe-west3`, `1Gi`, `1` CPU, `max-retries=1`, `task-timeout=20m`) triggered by Cloud Scheduler `quacktrack-db-backup-nightly` at **`05:00 UTC` daily** — intentionally after the `03:30 UTC` recommendation neighbor refresh and `04:15 UTC` expired auth purge `pg_cron` jobs.
- **Storage & Retention**: Streams `.dump` (`pg_dump --format=custom --lock-wait-timeout=30000`) and `.cron.sql` (`cron.schedule` exports collected in a single `psql` connection via `\gset`/`\if`) directly to `gs://quacktrack-495916-db-backups/quacktrack/YYYY/MM/` via GCS resumable upload (`curl -T`, O(1) memory) using `ifGenerationMatch=0` (create-only; service account has `roles/storage.objectCreator` only). New buckets default to `NEARLINE` storage class; `lifecycle.json` deletes after **30 days**, followed by **7-day bucket soft delete**.
- **Critical Operational Constraints**:
  1. **PostgreSQL major version lock**: `ops/db-backup/Dockerfile` pins `postgresql17-client` on `alpine:3.24`. When upgrading Supabase past Postgres 17, update the client package and redeploy `ops/db-backup/deploy.sh`.
  2. **Port 5432 required (no port 6543)**: `backup.sh` explicitly fails if `DATABASE_URL` targets Supabase's transaction pooler on port `:6543` (`pg_dump` requires a direct or session-pooler connection on port `5432`), and enforces `PGCONNECT_TIMEOUT=15` plus curl connect/max-time timeouts.
  3. **Integrity verification**: `backup.sh` enforces dump size `>= 20,000` bytes (`BACKUP_MIN_BYTES`), verifies `pg_restore --list` contains `TABLE DATA` rows, and validates both GCS uploaded byte count and base64 MD5 checksum (`md5Hash`).
  4. **Safe atomic restore (`restore.sh`)**: Refuses to run unless `public`, `private`, and `supabase_migrations` contain zero tables. Creates `quacktrack_app`/`service_role`/`extensions`/`pg_trgm`, strips superuser-only `DEFAULT ACL ... supabase_admin` and `SCHEMA - public` from TOC, restores inside `--single-transaction --exit-on-error`, and executes `lock_out_api_roles()` both before and after restore to strip default `anon`/`authenticated` grants on new Supabase projects.
  5. **Missing-backup alert (`setup_alert.py`)**: Cloud Monitoring policy `"QuackTrack database backup missing"` triggers if `completed_execution_count{job_name="quacktrack-db-backup", result="succeeded"} < 1` over a 25-hour window (`evaluationMissingData = ACTIVE`, daily renotification).
