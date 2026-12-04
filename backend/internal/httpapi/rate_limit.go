package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

// Each of these routes costs far more than an ordinary request: an import batch
// and a calendar feed make many TMDB calls, and an export reads a whole account.
const (
	importPermits         = 30
	importWindowSeconds   = 60
	exportPermits         = 5
	exportWindowSeconds   = 3600
	calendarPermits       = 30
	calendarWindowSeconds = 60
)

// RateLimiter decides whether the request identified by key may proceed.
// Implementations return how long the caller should wait when denied.
type RateLimiter interface {
	TryAcquire(ctx context.Context, key string, permits int, window time.Duration) (allowed bool, retryAfter time.Duration, err error)
}

const (
	rateLimiterMaxBuckets        = 10000
	rateLimiterSweepInterval     = 256
	redisCircuitFailureThreshold = 3
	redisCircuitOpenDuration     = 20 * time.Second
)

type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]rateBucket
	ops     int
}

type rateBucket struct {
	count   int
	resetAt time.Time
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{buckets: map[string]rateBucket{}}
}

func (l *rateLimiter) TryAcquire(_ context.Context, key string, permits int, window time.Duration) (bool, time.Duration, error) {
	if permits <= 0 {
		permits = 1
	}
	if window <= 0 {
		window = time.Minute
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	l.ops++
	if l.ops%rateLimiterSweepInterval == 0 || len(l.buckets) >= rateLimiterMaxBuckets {
		l.sweepExpiredLocked(now)
	}

	bucket := l.buckets[key]
	if bucket.resetAt.IsZero() || !now.Before(bucket.resetAt) {
		bucket = rateBucket{resetAt: now.Add(window)}
	}
	if bucket.count >= permits {
		l.buckets[key] = bucket
		return false, ceilSeconds(time.Until(bucket.resetAt)), nil
	}
	bucket.count++
	l.buckets[key] = bucket
	return true, 0, nil
}

func (l *rateLimiter) sweepExpiredLocked(now time.Time) {
	for key, bucket := range l.buckets {
		if !now.Before(bucket.resetAt) {
			delete(l.buckets, key)
		}
	}
	// Hard cap: if the map is still full under a flood, drop oldest windows so
	// memory cannot grow unbounded inside the container.
	for len(l.buckets) >= rateLimiterMaxBuckets {
		var oldestKey string
		var oldestReset time.Time
		for key, bucket := range l.buckets {
			if oldestKey == "" || bucket.resetAt.Before(oldestReset) {
				oldestKey = key
				oldestReset = bucket.resetAt
			}
		}
		if oldestKey == "" {
			break
		}
		delete(l.buckets, oldestKey)
	}
}

type redisCircuitBreaker struct {
	consecutiveFailures atomic.Int32
	openUntilUnixNano   atomic.Int64
}

func (c *redisCircuitBreaker) allow(now time.Time) bool {
	openUntil := c.openUntilUnixNano.Load()
	return openUntil == 0 || now.UnixNano() >= openUntil
}

func (c *redisCircuitBreaker) recordSuccess() {
	c.consecutiveFailures.Store(0)
	c.openUntilUnixNano.Store(0)
}

func (c *redisCircuitBreaker) recordFailure(now time.Time) {
	if c.consecutiveFailures.Add(1) >= redisCircuitFailureThreshold {
		c.openUntilUnixNano.Store(now.Add(redisCircuitOpenDuration).UnixNano())
	}
}

// rateLimitScript implements an atomic fixed-window counter: the first hit
// sets the TTL, and a denied hit reports the remaining window. PTTL can be
// negative if the key lost its TTL (e.g. flushed mid-window); re-arm it so
// the bucket cannot get stuck denying forever.
var rateLimitScript = redis.NewScript(`
local current = redis.call('INCR', KEYS[1])
if current == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
if current > tonumber(ARGV[2]) then
  local ttl = redis.call('PTTL', KEYS[1])
  if ttl < 0 then
    redis.call('PEXPIRE', KEYS[1], ARGV[1])
    ttl = tonumber(ARGV[1])
  end
  return {0, ttl}
end
return {1, 0}
`)

type redisRateLimiter struct {
	client redis.Scripter
	closer func() error
}

func newRedisRateLimiter(rawURL string) (*redisRateLimiter, error) {
	options, err := redis.ParseURL(rawURL)
	if err != nil {
		return nil, err
	}
	// A slow limiter is worse than a permissive one: keep timeouts short so a
	// Redis outage degrades to the in-memory fallback instead of stalling requests.
	options.DialTimeout = 2 * time.Second
	options.ReadTimeout = time.Second
	options.WriteTimeout = time.Second
	options.MaxRetries = -1
	client := redis.NewClient(options)
	return &redisRateLimiter{client: client, closer: client.Close}, nil
}

func (l *redisRateLimiter) Close() error {
	if l.closer != nil {
		return l.closer()
	}
	return nil
}

func (l *redisRateLimiter) TryAcquire(ctx context.Context, key string, permits int, window time.Duration) (bool, time.Duration, error) {
	if permits <= 0 {
		permits = 1
	}
	if window <= 0 {
		window = time.Minute
	}
	result, err := rateLimitScript.Run(ctx, l.client, []string{key}, window.Milliseconds(), permits).Int64Slice()
	if err != nil {
		return false, 0, err
	}
	if len(result) != 2 {
		return false, 0, fmt.Errorf("rate limit script returned %d values, want 2", len(result))
	}
	if result[0] == 1 {
		return true, 0, nil
	}
	return false, ceilSeconds(time.Duration(result[1]) * time.Millisecond), nil
}

func (s *Server) checkRateLimit(w http.ResponseWriter, r *http.Request) bool {
	if !s.config.RateLimitEnabled {
		return true
	}
	limit, ok := s.rateLimitFor(r)
	if !ok {
		return true
	}
	key := "qt:rate:" + limit.name + ":" + s.rateLimitIdentity(r, limit.bySession)
	allowed, retryAfter := s.acquireRateLimit(r.Context(), key, limit.permits, limit.window)
	if allowed {
		return true
	}
	w.Header().Set("Retry-After", strconv.FormatInt(int64(retryAfter.Seconds()), 10))
	w.Header().Set("Cache-Control", "no-store")
	writeError(w, NewHTTPError(http.StatusTooManyRequests, "Too many requests. Please try again later."))
	return false
}

func (s *Server) acquireRateLimit(ctx context.Context, key string, permits int, window time.Duration) (bool, time.Duration) {
	if s.redisLimits != nil && s.redisCircuit.allow(time.Now()) {
		allowed, retryAfter, err := s.redisLimits.TryAcquire(ctx, key, permits, window)
		if err == nil {
			s.redisCircuit.recordSuccess()
			return allowed, retryAfter
		}
		s.redisCircuit.recordFailure(time.Now())
		slog.Error("redis unavailable, falling back to in-memory rate limiter", "error", err)
	}
	allowed, retryAfter, _ := s.limits.TryAcquire(ctx, key, permits, window)
	return allowed, retryAfter
}

// rateLimitIdentity keys session-scoped buckets by a digest of the session
// cookie rather than the user ID: resolving the user would cost a database
// lookup per request even while a client is being throttled. Opening extra
// sessions to widen the limit is already gated by the login/register buckets.
func (s *Server) rateLimitIdentity(r *http.Request, bySession bool) string {
	if bySession {
		if token := s.readSessionCookie(r); token != "" {
			digest := sha256.Sum256([]byte(token))
			return "sess:" + hex.EncodeToString(digest[:16])
		}
	}
	return "ip:" + s.clientIP(r)
}

type requestRateLimit struct {
	name      string
	permits   int
	window    time.Duration
	bySession bool
}

func (s *Server) rateLimitFor(r *http.Request) (requestRateLimit, bool) {
	path := r.URL.Path
	method := r.Method
	switch {
	case method == http.MethodPost && path == "/api/auth/login":
		return s.namedRateLimit("login", s.config.RateLimitLoginPermits, s.config.RateLimitLoginWindowSeconds, false), true
	case method == http.MethodPost && path == "/api/auth/register":
		return s.namedRateLimit("register", s.config.RateLimitRegisterPermits, s.config.RateLimitRegisterWindowSeconds, false), true
	case method == http.MethodPost && (path == "/api/auth/forgot-password" || path == "/api/auth/reset-password"),
		method == http.MethodGet && path == "/api/auth/verify-email":
		return s.namedRateLimit("password", s.config.RateLimitPasswordPermits, s.config.RateLimitPasswordWindowSeconds, false), true
	case method == http.MethodPost && path == "/api/auth/resend-verification-email":
		return s.namedRateLimit("resend_verification", s.config.RateLimitResendVerificationPermits, s.config.RateLimitResendVerificationWindowSeconds, false), true
	case method == http.MethodPost && strings.HasPrefix(path, "/api/profile-media/"):
		return s.namedRateLimit("profile_upload", s.config.RateLimitProfileUploadPermits, s.config.RateLimitProfileUploadWindowSeconds, true), true
	case method == http.MethodPost && path == "/api/library/import":
		return s.namedRateLimit("import", importPermits, importWindowSeconds, true), true
	case method == http.MethodGet && path == "/api/auth/me/export":
		return s.namedRateLimit("export", exportPermits, exportWindowSeconds, true), true
	case method == http.MethodGet && strings.HasPrefix(path, calendarFeedPrefix):
		return s.namedRateLimit("calendar", calendarPermits, calendarWindowSeconds, false), true
	case strings.HasPrefix(path, "/api/admin/"):
		return s.namedRateLimit("admin", s.config.RateLimitAdminPermits, s.config.RateLimitAdminWindowSeconds, true), true
	case isMutatingRateLimitMethod(method) && strings.HasPrefix(path, "/api/") && path != "/api/auth/logout":
		return s.namedRateLimit("write", s.config.RateLimitWritePermits, s.config.RateLimitWriteWindowSeconds, true), true
	}
	return requestRateLimit{}, false
}

func (s *Server) namedRateLimit(name string, permits int, windowSeconds int, bySession bool) requestRateLimit {
	return requestRateLimit{
		name:      name,
		permits:   permits,
		window:    time.Duration(windowSeconds) * time.Second,
		bySession: bySession,
	}
}

func isMutatingRateLimitMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

func ceilSeconds(value time.Duration) time.Duration {
	if value <= 0 {
		return time.Second
	}
	return ((value + time.Second - 1) / time.Second) * time.Second
}

func (s *Server) clientIP(r *http.Request) string {
	if s.config.TrustForwardedHeaders {
		if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
			ip, _, _ := strings.Cut(forwarded, ",")
			if trimmed := strings.TrimSpace(ip); trimmed != "" {
				return trimmed
			}
		}
		if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
			return realIP
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
