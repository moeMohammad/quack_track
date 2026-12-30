package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quacktrack/backend/internal/catalog"
)

func TestSecurityHeadersAreAppliedToResponses(t *testing.T) {
	server := NewServer(ServerConfig{ContentSecurityPolicy: "default-src 'self'", PermissionsPolicy: "camera=()"})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/auth/csrf", nil))

	if response.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", response.Header().Get("X-Content-Type-Options"))
	}
	if response.Header().Get("Referrer-Policy") != "strict-origin-when-cross-origin" {
		t.Fatalf("Referrer-Policy = %q, want strict-origin-when-cross-origin", response.Header().Get("Referrer-Policy"))
	}
	if response.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("X-Frame-Options = %q, want DENY", response.Header().Get("X-Frame-Options"))
	}
	if !strings.Contains(response.Header().Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatalf("Content-Security-Policy = %q, want default-src self", response.Header().Get("Content-Security-Policy"))
	}
	if !strings.Contains(response.Header().Get("Permissions-Policy"), "camera=()") {
		t.Fatalf("Permissions-Policy = %q, want camera policy", response.Header().Get("Permissions-Policy"))
	}
}

func TestCacheHeadersFollowPublicCatalogAndPrivateAPIPolicies(t *testing.T) {
	catalogApp := &fakeCatalog{
		searchResponse: catalog.PagedResponse[catalog.SearchResult]{},
	}
	server := NewServer(ServerConfig{Catalog: catalogApp})

	searchResponse := httptest.NewRecorder()
	server.ServeHTTP(searchResponse, httptest.NewRequest(http.MethodGet, "/api/search/multi?q=quiet", nil))
	if got := searchResponse.Header().Get("Cache-Control"); got != "public, max-age=60, s-maxage=300, stale-while-revalidate=600" {
		t.Fatalf("catalog Cache-Control = %q, want public catalog policy", got)
	}
	if got := searchResponse.Header().Get("Vary"); got != "Accept-Encoding" {
		t.Fatalf("catalog Vary = %q, want Accept-Encoding", got)
	}

	csrfResponse := httptest.NewRecorder()
	server.ServeHTTP(csrfResponse, httptest.NewRequest(http.MethodGet, "/api/auth/csrf", nil))
	if got := csrfResponse.Header().Get("Cache-Control"); got != "no-cache, no-store, max-age=0, must-revalidate" {
		t.Fatalf("private Cache-Control = %q, want private API policy", got)
	}
	if got := csrfResponse.Header().Get("Pragma"); got != "no-cache" {
		t.Fatalf("private Pragma = %q, want no-cache", got)
	}
}

type failingCatalog struct{ *fakeCatalog }

func (failingCatalog) SearchMulti(context.Context, string, int) (catalog.PagedResponse[catalog.SearchResult], error) {
	return catalog.PagedResponse[catalog.SearchResult]{}, errors.New("database is down")
}

func TestErrorsOnPublicRoutesAreNotCacheable(t *testing.T) {
	server := NewServer(ServerConfig{Catalog: failingCatalog{}})

	response := serve(server, httptest.NewRequest(http.MethodGet, "/api/search/multi?q=quiet", nil))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	if got := response.Header(); got.Get("Cache-Control") != "no-store" || got.Get("Expires") != "" {
		t.Fatalf("Cache-Control = %q, Expires = %q, want no-store and none", got.Get("Cache-Control"), got.Get("Expires"))
	}
}

func TestCORSAllowsConfiguredFrontendOriginForAPIResponses(t *testing.T) {
	const frontendOrigin = "http://localhost:5173"
	server := NewServer(ServerConfig{
		CORSAllowedOrigins: []string{frontendOrigin},
	})

	request := httptest.NewRequest(http.MethodGet, "/api/auth/csrf", nil)
	request.Header.Set("Origin", frontendOrigin)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if got := response.Header().Get("Access-Control-Allow-Origin"); got != frontendOrigin {
		t.Fatalf("Access-Control-Allow-Origin = %q, want %q", got, frontendOrigin)
	}
	if got := response.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("Access-Control-Allow-Credentials = %q, want true", got)
	}
}

func TestCORSHandlesPreflightForConfiguredFrontendOrigin(t *testing.T) {
	const frontendOrigin = "http://localhost:5173"
	server := NewServer(ServerConfig{
		CORSAllowedOrigins: []string{frontendOrigin},
	})

	request := httptest.NewRequest(http.MethodOptions, "/api/media/trending", nil)
	request.Header.Set("Origin", frontendOrigin)
	request.Header.Set("Access-Control-Request-Method", http.MethodGet)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if got := response.Header().Get("Access-Control-Allow-Origin"); got != frontendOrigin {
		t.Fatalf("Access-Control-Allow-Origin = %q, want %q", got, frontendOrigin)
	}
	if got := response.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("Access-Control-Allow-Credentials = %q, want true", got)
	}
	if got := response.Header().Get("Access-Control-Allow-Methods"); !strings.Contains(got, http.MethodGet) {
		t.Fatalf("Access-Control-Allow-Methods = %q, want GET", got)
	}
	if got := response.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "X-XSRF-TOKEN") {
		t.Fatalf("Access-Control-Allow-Headers = %q, want X-XSRF-TOKEN", got)
	}
}

func TestOriginSecretBlocksRequestsThatSkipCloudflare(t *testing.T) {
	const secret = "origin-secret"
	tests := []struct {
		name       string
		configured string
		header     string
		method     string
		path       string
		want       int
	}{
		{"check is off without a secret", "", "", http.MethodGet, "/api/auth/csrf", http.StatusOK},
		{"matching header", secret, secret, http.MethodGet, "/api/auth/csrf", http.StatusOK},
		{"missing header", secret, "", http.MethodGet, "/api/auth/csrf", http.StatusForbidden},
		{"wrong header", secret, "origin-secreT", http.MethodGet, "/api/auth/csrf", http.StatusForbidden},
		{"path outside the API", secret, "", http.MethodGet, "/robots.txt", http.StatusForbidden},
		{"preflight", secret, "", http.MethodOptions, "/api/auth/csrf", http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := NewServer(ServerConfig{OriginSecret: test.configured, CORSAllowedOrigins: []string{"https://quacktrack.tv"}})
			request := httptest.NewRequest(test.method, test.path, nil)
			request.Header.Set("Origin", "https://quacktrack.tv")
			request.Header.Set("Access-Control-Request-Method", http.MethodPost)
			if test.header != "" {
				request.Header.Set("X-Origin-Secret", test.header)
			}
			response := httptest.NewRecorder()
			server.ServeHTTP(response, request)

			if response.Code != test.want {
				t.Fatalf("status = %d, want %d", response.Code, test.want)
			}
			if test.want == http.StatusForbidden {
				if got := response.Header().Get("Cache-Control"); got != "no-store" {
					t.Fatalf("Cache-Control = %q, want no-store", got)
				}
				if strings.Contains(response.Body.String(), secret) {
					t.Fatal("response body reveals the origin secret")
				}
			}
		})
	}
}
