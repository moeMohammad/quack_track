# Redis Rate Limiting Migration

## Current Cloud Run Behavior

The app does not functionally break if Cloud Run is allowed to run more than one backend instance.

The current rate limiter is intentionally in memory:

- `RateLimitFilter` chooses a bucket for login, register, password reset, resend verification, writes, profile uploads, and admin routes.
- `InMemoryRateLimiter` stores counters in a JVM-local `ConcurrentHashMap`.
- The limiter is safe for concurrent requests inside one backend instance.
- With multiple Cloud Run instances, each instance has its own counters.

That means the security behavior becomes approximate:

- A client can receive more total requests than the configured quota if traffic is spread across instances.
- Effective limits can scale roughly with the number of active instances.
- New instances, restarts, and deploys start with empty rate-limit counters.
- `Retry-After` reflects the instance that handled the request, not a global shared window.

Everything else in the hardening pass remains intact: CSRF, browser security headers, RLS/database grants, profile upload verification, password strength checks, and DB-backed login lockout state. The main weakened control is request-rate abuse protection.

Cloud Run can also temporarily run extra instances during deployments, replacements, traffic spikes, or maintenance. Treat `max-instances=1` as a first-rollout simplification, not as a permanent security boundary.

## When To Move

Move to Redis or Valkey before any of these are true:

- Cloud Run `max-instances` is above `1`.
- Traffic is high enough that one backend instance is a bottleneck.
- You are seeing credential stuffing, spam writes, report abuse, upload abuse, or admin probing.
- You need rate-limit decisions to survive deploys and instance restarts.
- You want separate limits per user, per IP, per endpoint, and per sensitive subject such as email address.

## Recommended Architecture

Use a managed Redis-compatible store:

- Google Cloud Memorystore for Redis or Memorystore for Valkey.
- Private connectivity from Cloud Run through a Serverless VPC Access connector or Direct VPC egress, depending on the chosen setup.
- TLS and authentication where supported.
- A short connection timeout so Redis issues fail closed for sensitive buckets.

Keep the existing application shape:

- Leave `RateLimitFilter` as the HTTP enforcement point.
- Replace `InMemoryRateLimiter` with an interface-backed implementation.
- Keep `RateLimitProperties` and the existing env-driven quotas.
- Preserve the existing `429` JSON response and `Retry-After` header.

## Code Changes

1. Add a limiter abstraction:

```java
public interface RateLimiter {
    RateLimitResult tryAcquire(String key, RateLimit limit);
}
```

2. Change `InMemoryRateLimiter` to implement `RateLimiter`.

3. Change `RateLimitFilter` to depend on `RateLimiter` instead of `InMemoryRateLimiter`.

4. Add a Redis implementation, for example `RedisRateLimiter`.

5. Add config to choose the backend:

```properties
app.rate-limit.backend=${APP_RATE_LIMIT_BACKEND:memory}
app.rate-limit.redis.url=${APP_RATE_LIMIT_REDIS_URL:}
app.rate-limit.redis.key-prefix=${APP_RATE_LIMIT_REDIS_KEY_PREFIX:qt:rl}
app.rate-limit.redis.connect-timeout-ms=${APP_RATE_LIMIT_REDIS_CONNECT_TIMEOUT_MS:500}
app.rate-limit.redis.command-timeout-ms=${APP_RATE_LIMIT_REDIS_COMMAND_TIMEOUT_MS:500}
app.rate-limit.redis.fail-closed-sensitive=${APP_RATE_LIMIT_REDIS_FAIL_CLOSED_SENSITIVE:true}
```

6. Add the Spring Redis dependency:

```xml
<dependency>
    <groupId>org.springframework.boot</groupId>
    <artifactId>spring-boot-starter-data-redis</artifactId>
</dependency>
```

7. Use a single atomic Redis operation per request.

Do not implement Redis rate limiting as separate `GET`, `INCR`, and `EXPIRE` calls from Java. Use either a Lua script or Redis transactions so incrementing the counter and setting the expiry are atomic.

## Redis Algorithm

A fixed-window limiter matches the current in-memory behavior and is the lowest-risk migration.

Key format:

```text
qt:rl:{bucket}:{identity}:{windowStartEpochSeconds}
```

Atomic behavior:

1. Increment the key.
2. Set expiry on first increment.
3. Allow when the count is less than or equal to the bucket permit count.
4. Reject when the count is above the bucket permit count.
5. Return TTL so the app can set `Retry-After`.

Lua shape:

```lua
local current = redis.call("INCR", KEYS[1])
if current == 1 then
  redis.call("EXPIRE", KEYS[1], ARGV[1])
end
local ttl = redis.call("TTL", KEYS[1])
return { current, ttl }
```

Java then compares `current` to `permits`.

## Bucket Improvements To Add During Migration

Keep the current buckets, then add these more precise limits:

- Login by IP.
- Login by normalized email or username.
- Register by IP.
- Forgot/reset password by IP.
- Forgot/reset password by normalized email.
- Resend verification by user ID and email.
- Mutating writes by user ID.
- Reports by user ID and target ID.
- Reactions by user ID and media/post/comment target.
- Profile uploads by user ID.
- Admin actions by admin user ID and IP.

For privacy, hash email-based keys with a server secret before storing them in Redis.

Example:

```text
qt:rl:login-email:sha256(serverSecret + normalizedEmail)
```

## Failure Policy

Use a bucket-specific failure policy:

- Fail closed for login, register, password reset, resend verification, reports, profile uploads, and admin actions.
- Fail open for ordinary authenticated writes if you prefer availability over strict spam protection.
- Always log Redis failures with bucket name, route, and failure type.
- Emit a metric for Redis limiter failures.

If Redis is down and a fail-closed bucket is hit, return `503 Service Unavailable` rather than silently allowing abuse traffic.

## Testing Checklist

Backend tests:

- Existing in-memory limiter tests still pass.
- Redis limiter allows requests under quota.
- Redis limiter rejects requests over quota.
- Redis limiter sets `Retry-After` from Redis TTL.
- Multiple limiter instances share the same Redis counter.
- Redis errors fail closed for sensitive buckets.
- Redis errors fail open only for buckets explicitly configured that way.
- Email-based keys are normalized and hashed.

Integration/load tests:

- Run two backend instances against one Redis store.
- Send requests round-robin across both instances.
- Confirm the shared quota is enforced globally.
- Confirm deploy/restart does not reset active Redis counters.

Verification commands:

```bash
cd backend
./mvnw test
```

## Deployment Checklist

1. Create Memorystore Redis or Valkey in the same region as Cloud Run.
2. Configure private network access from Cloud Run.
3. Add Redis URL/auth/TLS env vars as Cloud Run secrets.
4. Deploy with `APP_RATE_LIMIT_BACKEND=redis`.
5. Keep `max-instances=1` for the first Redis deployment smoke test.
6. Verify `429` behavior from two or more backend instances.
7. Raise Cloud Run max instances gradually.
8. Watch Redis CPU, memory, latency, evictions, backend `429`s, backend `503`s, and auth failure metrics.

## Rollback

To rollback application behavior without removing Redis:

```properties
APP_RATE_LIMIT_BACKEND=memory
```

Then redeploy. This returns to per-instance limits, so lower Cloud Run max instances again if abuse traffic is active.

## Useful References

- [Cloud Run maximum instances](https://docs.cloud.google.com/run/docs/configuring/max-instances)
- [Cloud Run instance autoscaling](https://docs.cloud.google.com/run/docs/about-instance-autoscaling)
- [Cloud Run concurrency](https://docs.cloud.google.com/run/docs/about-concurrency)
