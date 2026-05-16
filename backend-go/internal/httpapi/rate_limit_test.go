package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
