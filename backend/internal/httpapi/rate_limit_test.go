package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestLoginRateLimitReturns429AfterPermitIsConsumed(t *testing.T) {
	app := &fakeApp{
		authUser:     AuthUser{ID: "user-id", Email: "duck@example.com", Username: "duck", Role: "user"},
		sessionToken: "session-token",
	}
	server := NewServer(ServerConfig{
		App:                         app,
		RateLimitEnabled:            true,
		RateLimitLoginPermits:       1,
		RateLimitLoginWindowSeconds: 60,
	})

	first := httptest.NewRecorder()
	server.ServeHTTP(first, httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"identifier":"duck","password":"Strong1!"}`)))
	if first.Code != http.StatusOK {
		t.Fatalf("first login status = %d, want %d; body=%s", first.Code, http.StatusOK, first.Body.String())
	}

	second := httptest.NewRecorder()
	server.ServeHTTP(second, httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"identifier":"duck","password":"Strong1!"}`)))
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second login status = %d, want %d; body=%s", second.Code, http.StatusTooManyRequests, second.Body.String())
	}
	if second.Header().Get("Retry-After") == "" {
		t.Fatalf("Retry-After header is empty")
	}
	if !strings.Contains(second.Body.String(), `"message":"Too many requests. Please try again later."`) {
		t.Fatalf("body = %s, want rate-limit error", second.Body.String())
	}
}

func TestRateLimitForRoutesBuckets(t *testing.T) {
	server := NewServer(ServerConfig{App: &fakeApp{}, RateLimitEnabled: true})
	cases := []struct {
		method    string
		path      string
		bucket    string
		bySession bool
		limited   bool
	}{
		{http.MethodPost, "/api/auth/login", "login", false, true},
		{http.MethodPost, "/api/auth/register", "register", false, true},
		{http.MethodPost, "/api/auth/forgot-password", "password", false, true},
		{http.MethodPost, "/api/auth/reset-password", "password", false, true},
		{http.MethodGet, "/api/auth/verify-email", "password", false, true},
		{http.MethodHead, "/api/auth/verify-email", "password", false, true},
		{http.MethodHead, "/api/auth/me/export", "export", true, true},
		{http.MethodHead, "/api/calendar/token.ics", "calendar", false, true},
		{http.MethodPost, "/api/auth/resend-verification-email", "resend_verification", false, true},
		{http.MethodPost, "/api/profile-media/upload", "profile_upload", true, true},
		{http.MethodPost, "/api/profile-media/complete", "profile_upload", true, true},
		{http.MethodGet, "/api/admin/stats", "admin", true, true},
		{http.MethodPost, "/api/admin/report-groups/action", "admin", true, true},
		{http.MethodPatch, "/api/auth/me", "write", true, true},
		{http.MethodDelete, "/api/auth/me", "write", true, true},
		{http.MethodPut, "/api/media/movie/603/reviews", "write", true, true},
		{http.MethodPost, "/api/users/duck/follow", "write", true, true},
		{http.MethodDelete, "/api/library/movie/603", "write", true, true},
		{http.MethodPost, "/api/auth/logout", "", false, false},
		{http.MethodGet, "/api/auth/csrf", "", false, false},
		{http.MethodGet, "/api/search/multi", "", false, false},
		{http.MethodGet, "/api/media/movie/603", "", false, false},
		{http.MethodGet, "/api/feed", "", false, false},
		{http.MethodGet, "/robots.txt", "", false, false},
	}
	for _, testCase := range cases {
		limit, ok := server.rateLimitFor(httptest.NewRequest(testCase.method, testCase.path, nil))
		if ok != testCase.limited {
			t.Fatalf("%s %s limited = %v, want %v", testCase.method, testCase.path, ok, testCase.limited)
		}
		if !testCase.limited {
			continue
		}
		if limit.name != testCase.bucket {
			t.Fatalf("%s %s bucket = %q, want %q", testCase.method, testCase.path, limit.name, testCase.bucket)
		}
		if limit.bySession != testCase.bySession {
			t.Fatalf("%s %s bySession = %v, want %v", testCase.method, testCase.path, limit.bySession, testCase.bySession)
		}
		if limit.permits <= 0 || limit.window <= 0 {
			t.Fatalf("%s %s limit = %+v, want positive permits and window", testCase.method, testCase.path, limit)
		}
	}
}

func TestWriteRateLimitKeysBySessionWithIPFallback(t *testing.T) {
	server := NewServer(ServerConfig{
		App:                         &fakeApp{authUser: AuthUser{ID: "user-id"}},
		RateLimitEnabled:            true,
		RateLimitWritePermits:       1,
		RateLimitWriteWindowSeconds: 60,
	})

	patchMe := func(cookie string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPatch, "/api/auth/me", strings.NewReader(`{"bio":"hi"}`))
		if cookie != "" {
			request.AddCookie(&http.Cookie{Name: "qt_session", Value: cookie})
		}
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, request)
		return recorder
	}

	if got := patchMe("session-a").Code; got != http.StatusOK {
		t.Fatalf("first session-a status = %d, want %d", got, http.StatusOK)
	}
	if got := patchMe("session-a").Code; got != http.StatusTooManyRequests {
		t.Fatalf("second session-a status = %d, want %d", got, http.StatusTooManyRequests)
	}
	if got := patchMe("session-b").Code; got != http.StatusOK {
		t.Fatalf("session-b status = %d, want %d (separate identity)", got, http.StatusOK)
	}
	if got := patchMe("").Code; got != http.StatusOK {
		t.Fatalf("anonymous status = %d, want %d (IP identity)", got, http.StatusOK)
	}
	if got := patchMe("").Code; got != http.StatusTooManyRequests {
		t.Fatalf("second anonymous status = %d, want %d", got, http.StatusTooManyRequests)
	}
}

func TestRedisRateLimiterFixedWindow(t *testing.T) {
	mini := miniredis.RunT(t)
	limiter := &redisRateLimiter{client: redis.NewClient(&redis.Options{Addr: mini.Addr()})}
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		allowed, _, err := limiter.TryAcquire(ctx, "qt:rate:test:ip:1.2.3.4", 2, 10*time.Second)
		if err != nil || !allowed {
			t.Fatalf("acquire %d = %v/%v, want allowed", i+1, allowed, err)
		}
	}
	allowed, retryAfter, err := limiter.TryAcquire(ctx, "qt:rate:test:ip:1.2.3.4", 2, 10*time.Second)
	if err != nil {
		t.Fatalf("TryAcquire() error = %v", err)
	}
	if allowed {
		t.Fatal("third acquire allowed, want denied")
	}
	if retryAfter < time.Second || retryAfter > 10*time.Second {
		t.Fatalf("retryAfter = %v, want within (0s, 10s]", retryAfter)
	}

	mini.FastForward(11 * time.Second)
	allowed, _, err = limiter.TryAcquire(ctx, "qt:rate:test:ip:1.2.3.4", 2, 10*time.Second)
	if err != nil || !allowed {
		t.Fatalf("acquire after window = %v/%v, want allowed", allowed, err)
	}
}

func TestRateLimitFallsBackToMemoryWhenRedisIsUnreachable(t *testing.T) {
	server := NewServer(ServerConfig{
		App:                         &fakeApp{sessionToken: "session-token"},
		RateLimitEnabled:            true,
		RateLimitLoginPermits:       1,
		RateLimitLoginWindowSeconds: 60,
		RedisEnabled:                true,
		RedisURL:                    "redis://127.0.0.1:1",
	})
	if server.redisLimits == nil {
		t.Fatal("redis limiter not configured")
	}

	first := httptest.NewRecorder()
	server.ServeHTTP(first, httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"identifier":"duck","password":"Strong1!"}`)))
	if first.Code != http.StatusOK {
		t.Fatalf("first login status = %d, want %d; body=%s", first.Code, http.StatusOK, first.Body.String())
	}

	second := httptest.NewRecorder()
	server.ServeHTTP(second, httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"identifier":"duck","password":"Strong1!"}`)))
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second login status = %d, want %d (memory fallback)", second.Code, http.StatusTooManyRequests)
	}
}

func TestCancelledRequestsDoNotOpenTheRedisCircuit(t *testing.T) {
	server := NewServer(ServerConfig{RateLimitEnabled: true, RedisEnabled: true, RedisURL: "redis://127.0.0.1:1"})
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	for range redisCircuitFailureThreshold {
		server.acquireRateLimit(cancelled, "qt:rate:test", 10, time.Minute)
	}
	if !server.redisCircuit.allow(time.Now()) {
		t.Fatal("cancelled requests opened the circuit")
	}

	for range redisCircuitFailureThreshold {
		server.acquireRateLimit(context.Background(), "qt:rate:test", 10, time.Minute)
	}
	if server.redisCircuit.allow(time.Now()) {
		t.Fatal("real Redis failures left the circuit closed")
	}
}
