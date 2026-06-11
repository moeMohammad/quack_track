# Agent handoff: Upstash-backed rate limiting for QuackTrack API

## Goal

Implement **shared rate limiting** for the Go backend (`backend/internal/httpapi`) using **Upstash Redis**, so limits are consistent across **Google Cloud Run** instances (`min=0`, `max=3`, region `europe-west3`).

Today only `POST /api/auth/login` is rate limited, and the limiter is **in-memory per instance**. Most `APP_RATE_LIMIT_*` env vars are already defined in deploy config but **not loaded in Go** and **not applied in `rateLimitFor()`**.

## Infrastructure choice

Use **Upstash Redis** (regional, EU) — not Google Memorystore.

- Cloud Run scale-to-zero friendly (no VPC required)
- Shared state across all Cloud Run instances
- Connect via Redis protocol URL: `rediss://default:...@....upstash.io:6379`
- Go client: `github.com/redis/go-redis/v9`

Store production URL in **Google Secret Manager** as `upstash-redis-url` and inject into Cloud Run (alongside existing secrets in `cloudbuild.yaml`).

## Environment variables

Already defined (wire into `config.go` + `httpapi.ServerConfig`):

```properties
APP_RATE_LIMIT_ENABLED=true
APP_RATE_LIMIT_LOGIN_PERMITS=10
APP_RATE_LIMIT_LOGIN_WINDOW_SECONDS=300
APP_RATE_LIMIT_REGISTER_PERMITS=5
APP_RATE_LIMIT_REGISTER_WINDOW_SECONDS=300
APP_RATE_LIMIT_PASSWORD_PERMITS=5
APP_RATE_LIMIT_PASSWORD_WINDOW_SECONDS=900
APP_RATE_LIMIT_RESEND_VERIFICATION_PERMITS=3
APP_RATE_LIMIT_RESEND_VERIFICATION_WINDOW_SECONDS=900
APP_RATE_LIMIT_WRITE_PERMITS=60
APP_RATE_LIMIT_WRITE_WINDOW_SECONDS=60
APP_RATE_LIMIT_PROFILE_UPLOAD_PERMITS=10
APP_RATE_LIMIT_PROFILE_UPLOAD_WINDOW_SECONDS=300
APP_RATE_LIMIT_ADMIN_PERMITS=120
APP_RATE_LIMIT_ADMIN_WINDOW_SECONDS=60
```

New (added to env examples; implement in config):

```properties
APP_REDIS_ENABLED=true
UPSTASH_REDIS_URL=rediss://default:...@....upstash.io:6379
```

Production: `APP_REDIS_ENABLED=true`, `UPSTASH_REDIS_URL` from Secret Manager.  
Local dev: `APP_REDIS_ENABLED=false`, empty URL → in-memory fallback is fine.

Also ensure production has `APP_TRUST_FORWARDED_HEADERS=true` (already in `cloudbuild.yaml`) so client IP comes from `X-Forwarded-For`.

## Implementation requirements

### 1. Rate limiter interface

Refactor `backend/internal/httpapi/rate_limit.go`:

- `RateLimiter` interface with `TryAcquire(key, permits, window) (allowed bool, retryAfter time.Duration)`
- Keep current in-memory implementation as fallback
- Add Upstash/redis implementation using fixed-window counter:
  - Redis key: `qt:rate:{bucket}:{identity}`
  - Atomic INCR + EXPIRE on first hit (or Lua script)
  - TTL = window duration
- When `APP_REDIS_ENABLED=true` and Redis is reachable → use Redis
- When Redis errors → fall back to in-memory + log/metric at error level

### 2. Identity keys

| Bucket | Identity |
|--------|----------|
| Auth endpoints (unauthenticated) | `ip:{clientIP}` via `clientIP()` |
| Write endpoints (authenticated) | `user:{userID}` from session; fallback to IP if unauthenticated |
| Admin endpoints | `user:{adminUserID}` |
| Profile upload | `user:{userID}` |

### 3. HTTP behavior (unchanged contract)

- Return `429 Too Many Requests`
- Set `Retry-After` header (seconds)
- Set `Cache-Control: no-store`
- Body: `{"message":"Too many requests. Please try again later."}`
- Frontend already handles 429 + `Retry-After` in `frontend/src/api/client.ts`

### 4. Middleware hook

Keep check in `Server.ServeHTTP` before CSRF (`checkRateLimit`). Expand `rateLimitFor(r *http.Request)` to return the correct bucket.

## Endpoints to rate limit

### Bucket: `login` — 10 / 300s — by IP

| Method | Path |
|--------|------|
| POST | `/api/auth/login` |

**Status:** partially implemented today (in-memory only).

### Bucket: `register` — 5 / 300s — by IP

| Method | Path |
|--------|------|
| POST | `/api/auth/register` |

### Bucket: `password` — 5 / 900s — by IP

Covers password reset + email verification token abuse.

| Method | Path |
|--------|------|
| POST | `/api/auth/forgot-password` |
| POST | `/api/auth/reset-password` |
| GET | `/api/auth/verify-email` |

### Bucket: `resend_verification` — 3 / 900s — by IP

| Method | Path |
|--------|------|
| POST | `/api/auth/resend-verification-email` |

### Bucket: `profile_upload` — 10 / 300s — by user (IP fallback)

| Method | Path |
|--------|------|
| POST | `/api/profile-media/upload` |
| POST | `/api/profile-media/complete` |

### Bucket: `admin` — 120 / 60s — by admin user

All routes under `/api/admin/`:

- `GET/POST/PATCH` on `/api/admin/stats`, `/api/admin/report-groups`, `/api/admin/report-groups/action`, `/api/admin/users/lookup`, `/api/admin/users/{userID}/*`, `/api/admin/announcements`, `/api/admin/announcements/{id}`, `/api/admin/announcements/{id}/publish`, `/api/admin/announcements/{id}/unpublish`, `/api/admin/audit-log`

### Bucket: `write` — 60 / 60s — by user (IP fallback)

All authenticated mutating API routes **except** auth, admin, and profile-media (those have dedicated buckets above).

Include any `POST`, `PUT`, `PATCH`, `DELETE` under `/api/` matching:

- `/api/auth/me` (PATCH, DELETE)
- `/api/media/{mediaType}/{tmdbID}/reviews` (PUT)
- `/api/reviews/{reviewID}` (DELETE), `/api/reviews/{reviewID}/vote` (PUT, DELETE)
- `/api/users/{username}/follow` (POST, DELETE)
- `/api/collections` and `/api/collections/{collectionID}/*` (POST, PATCH, DELETE, PUT)
- `/api/notifications/{notificationID}/read`, `/api/notifications/read-all` (PATCH)
- `/api/feed` (POST), `/api/posts/{postID}/*` (DELETE, PUT), `/api/posts/{postID}/comments` (POST)
- `/api/reports` (POST)
- `/api/recommendations/events` (POST)
- All `/api/library/*` mutating routes (PUT, POST, DELETE)

**Exclude from `write` bucket** (handled elsewhere or low risk):

- `POST /api/auth/logout`
- `GET /api/auth/csrf`
- All `/api/admin/*` → `admin` bucket
- All `/api/profile-media/*` → `profile_upload` bucket
- All auth register/login/password/resend/verify → auth buckets

## Endpoints NOT to rate limit (for now)

Public read/catalog routes (TMDB-backed). Protect later via Cloudflare edge cache + optional read bucket if needed:

- `GET /api/search/*`
- `GET /api/media/*` (except review writes)
- `GET /api/people/*`
- `GET /api/users/*`, `GET /api/feed`, `GET /api/posts/*`, `GET /api/library/*`, `GET /api/recommendations/browse`
- SEO: `/robots.txt`, `/sitemap_index.xml`, `/api/seo/render`, `GET /{seoFile}`

## Files to touch

| File | Change |
|------|--------|
| `backend/internal/config/config.go` | Load all `APP_RATE_LIMIT_*` + `APP_REDIS_ENABLED` + `UPSTASH_REDIS_URL` |
| `backend/internal/config/config_test.go` | Tests for new config fields |
| `backend/internal/httpapi/rate_limit.go` | Redis limiter, expand `rateLimitFor`, identity helpers |
| `backend/internal/httpapi/rate_limit_test.go` | Unit tests (memory + redis mock or integration) |
| `backend/internal/httpapi/server.go` | Pass new config fields into `ServerConfig` |
| `backend/cmd/quacktrack/main.go` | Wire config → server |
| `backend/go.mod` | Add `github.com/redis/go-redis/v9` |
| `cloudbuild.yaml` | Add `APP_REDIS_ENABLED=true` to env vars; add `--update-secrets=...,UPSTASH_REDIS_URL=upstash-redis-url:latest` |
| `backend/.env.example` | Already updated |
| `backend/.env.production.example` | Already updated |

## Deployment checklist

1. Create Upstash Redis database (regional, EU).
2. Add secret `upstash-redis-url` in GCP Secret Manager with the `rediss://` URL.
3. Grant Cloud Run service account `roles/secretmanager.secretAccessor` (already needed for other secrets).
4. Deploy with `APP_REDIS_ENABLED=true` and secret wired.
5. Verify: hit login 11 times from one IP → 429 with `Retry-After`; repeat from a second Cloud Run instance (or scale to 2+) → same limit (proves shared store).

## Out of scope for this task

- Cloudflare / Cloud Armor edge rate limits
- Rate limiting public TMDB proxy reads
- Using Upstash for TMDB catalog cache (future work)
