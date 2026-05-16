package httpapi

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]rateBucket
}

type rateBucket struct {
	count   int
	resetAt time.Time
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{buckets: map[string]rateBucket{}}
}

func (s *Server) checkRateLimit(w http.ResponseWriter, r *http.Request) bool {
	if !s.config.RateLimitEnabled {
		return true
	}
	limit, ok := s.rateLimitFor(r)
	if !ok {
		return true
	}
	identity := "ip:" + s.clientIP(r)
	allowed, retryAfter := s.limits.tryAcquire(limit.name+":"+identity, limit.permits, limit.window)
	if allowed {
		return true
	}
	w.Header().Set("Retry-After", strconv.FormatInt(int64(retryAfter.Seconds()), 10))
	w.Header().Set("Cache-Control", "no-store")
	writeError(w, NewHTTPError(http.StatusTooManyRequests, "Too many requests. Please try again later."))
	return false
}

type requestRateLimit struct {
	name    string
	permits int
	window  time.Duration
}

func (s *Server) rateLimitFor(r *http.Request) (requestRateLimit, bool) {
	if r.Method == http.MethodPost && r.URL.Path == "/api/auth/login" {
		return requestRateLimit{
			name:    "login",
			permits: s.config.RateLimitLoginPermits,
			window:  time.Duration(s.config.RateLimitLoginWindowSeconds) * time.Second,
		}, true
	}
	return requestRateLimit{}, false
}

func (l *rateLimiter) tryAcquire(key string, permits int, window time.Duration) (bool, time.Duration) {
	if permits <= 0 {
		permits = 1
	}
	if window <= 0 {
		window = time.Minute
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	bucket := l.buckets[key]
	if bucket.resetAt.IsZero() || !now.Before(bucket.resetAt) {
		bucket = rateBucket{resetAt: now.Add(window)}
	}
	if bucket.count >= permits {
		l.buckets[key] = bucket
		return false, time.Until(bucket.resetAt).Round(time.Second)
	}
	bucket.count++
	l.buckets[key] = bucket
	return true, 0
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
