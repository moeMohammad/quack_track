# Cloud Run Performance and Redis Roadmap

**Save target:** `/Users/mohammad/coding/quack_track/docs/superpowers/plans/2026-05-13-cloud-run-performance-redis-roadmap.md`

**Status:** save this Markdown when execution mode is available. Plan Mode prevents repo file writes right now.

## Summary
QuackTrack runs the backend on Cloud Run with `min=1` and `max=3`. One warm instance helps cold starts, but up to three instances means in-memory cache and rate-limit state are not globally reliable.

Use Redis or Valkey for backend shared state only:
- Shared rate limiting across Cloud Run instances.
- Shared short-lived TMDB/catalog cache.
- Refresh locks to prevent duplicate TMDB calls.

Do **not** add new frontend dependencies. Keep the existing frontend stack and current `@tanstack/react-query` usage only.

## Current Findings
- Public catalog responses set cache headers, but production still returns `cf-cache-status: DYNAMIC`.
- Spring cache is per-instance, so each Cloud Run instance can separately warm and duplicate TMDB calls.
- Browse loads several TMDB-backed shelves immediately.
- Home/library enrichment can call TMDB per tracked TV item.
- The repo already warns that in-memory rate limits are globally correct only with one Cloud Run instance.

## Target Architecture
Browser -> Cloudflare Pages -> Cloudflare Cache Rules for public API GETs -> Cloud Run backend.

Inside Cloud Run:
- Spring backend owns auth, user data, catalog APIs, and TMDB refresh orchestration.
- Redis/Valkey is shared by all backend instances.
- Supabase Postgres stores durable user data and durable TMDB snapshots.
- TMDB becomes an upstream refresh source, not a normal request-time dependency.

Recommended Redis service:
- Start with Google Cloud Memorystore for Redis Basic tier, same region as Cloud Run.
- Upgrade to Standard tier only if Redis downtime creates unacceptable auth/write degradation or cache churn.
- Prefer Direct VPC egress from Cloud Run to Memorystore.

## Phase 0: Baseline
- Measure backend p50/p95/p99, TMDB calls per request, DB latency, cache hit/miss, Cloud Run instance count, and Cloudflare cache status.
- Use Cloud Logging, Cloud Monitoring, Micrometer, Cloudflare Web Analytics, Lighthouse/PageSpeed Insights, Supabase Query Performance, `pg_stat_statements`, and `supabase inspect db`.
- Targets: public catalog warm p95 under 300ms, media detail warm p95 under 500ms, Home without per-show request-time TMDB calls.

## Phase 1: Backend Quick Wins
- Add TMDB connect/read timeouts and safe retry with jittered backoff.
- Replace global 900s cache clearing with per-cache TTLs.
- Cache TMDB genres and collections separately.
- Make episode detail reuse cached season episodes.
- Add Caffeine locally only if useful before Redis lands; backend dependency changes are acceptable.

## Phase 2: Redis for Cloud Run Correctness
- Add a `RateLimiter` interface.
- Keep current in-memory limiter as fallback.
- Add Redis-backed fixed-window limiter using atomic Redis operations or Lua.
- Use keys like `qt:rate:{bucket}:{identity}` with TTL equal to the bucket window.
- On Redis outage, fall back to in-memory limits and emit high-priority logs/metrics.
- Add backend config: `APP_REDIS_ENABLED`, `SPRING_DATA_REDIS_HOST`, `SPRING_DATA_REDIS_PORT`, optional TLS/auth.

## Phase 3: Redis Shared Catalog Cache
- Move catalog `@Cacheable` storage from per-instance maps to Redis with per-cache TTLs.
- Cache only public, non-user-specific catalog data.
- Use versioned key namespaces like `qt:v1:catalogTrending::movie:week:1`.
- Add Redis refresh locks for TMDB cache misses: `qt:lock:tmdb:{endpoint}:{key}`, TTL 15-30s.
- Do not cache personalized data at the edge or in shared public cache keys.

## Phase 4: Durable TMDB Snapshots
- Extend `public.media` into durable snapshots for summaries, details, TV seasons, TV episodes, and genres.
- Store `fetched_at`, `expires_at`, normalized display fields, and useful raw TMDB JSON.
- Serve Postgres snapshot first. If stale, return stale data and enqueue refresh.
- Use Redis for hot short-lived copies and locks; use Postgres as durable cache truth.

## Phase 5: Remove Request-Time Fan-Out
- Add `/api/browse/shelves` so Browse gets all anonymous shelves from one cached backend response.
- Add a lightweight Home/library summary endpoint using local DB/snapshot data only.
- Rework airing soon, next aired episode, season counts, and rewatch summaries to read stored snapshots.
- Move recommendations off the request path by building global candidate pools on schedule.

## Phase 6: Cloudflare Edge Cache
- Add Cloudflare Cache Rules for safe public GETs only: `/api/media/*`, `/api/search/*`, `/api/people/*`.
- Include full query string in cache keys.
- Never edge-cache authenticated endpoints, library endpoints, reviews, profile data, or cookie-bearing responses.
- Verify with Cloudflare Trace and `cf-cache-status`.

## Phase 7: Frontend Without New Dependencies
- Add no new frontend packages.
- Keep current React Query setup; do not add TanStack persistence or extra frontend caching libraries.
- Improve existing code only: `srcSet`/`sizes` for TMDB images, preconnect hints, existing lazy routes, stable skeleton sizing, and optional prefetch using the already-installed React Query client.
- Do not add Workbox or a service-worker package.
- Defer custom browser-cache code unless backend/edge work is complete and measurements still show a frontend-side repeat-load problem.

## Phase 8: Scaling and Upgrades
- Keep Cloud Run `min=1`.
- Keep `max=3` until Redis rate limiting and shared catalog cache are live.
- Increase Cloud Run max only after TMDB fan-out is removed.
- Upgrade Supabase compute only if DB metrics show CPU, memory, IO, connection pressure, or cache-hit problems after query/cache fixes.
- Upgrade Cloudflare only if Cache Rules or Workers Free limits become a measured bottleneck.
- TMDB Free should remain enough once request-time fan-out is removed.

## Test Plan
- Unit-test Redis rate limiter allow/deny/retry-after/TTL behavior.
- Integration-test Redis outage fallback.
- Integration-test catalog caching with a fake `TmdbGateway` counting calls.
- Test Home/library and airing-soon warm paths to prove they do not call raw TMDB.
- Load-test logged-out Browse, logged-in Home, search, media detail, TMDB degraded, Redis unavailable, cold cache, and warm cache.

## Assumptions
- No new frontend dependencies are allowed.
- Backend dependencies are allowed when they materially improve Cloud Run correctness or performance.
- Supabase remains the durable data store.
- Redis/Valkey is short-lived infrastructure state, not source-of-truth storage.

## References
- Google Cloud Run autoscaling: https://docs.cloud.google.com/run/docs/about-instance-autoscaling
- Cloud Run Direct VPC egress: https://docs.cloud.google.com/run/docs/configuring/connecting-vpc
- Cloud Run session affinity caveat: https://docs.cloud.google.com/run/docs/configuring/session-affinity
- Memorystore Redis from Cloud Run: https://docs.cloud.google.com/memorystore/docs/redis/connect-redis-instance-cloud-run
- Spring Redis cache: https://docs.spring.io/spring-data/redis/reference/redis/redis-cache.html
- Cloudflare Cache Rules: https://developers.cloudflare.com/cache/how-to/cache-rules/
- Supabase monitoring: https://supabase.com/docs/guides/database/inspect
