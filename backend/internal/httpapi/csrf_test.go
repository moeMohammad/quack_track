package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"quacktrack/backend/internal/auth"
	"strings"
	"testing"
)

func TestCsrfEndpointIssuesCookieAndHeaderPayload(t *testing.T) {
	server := NewServer(ServerConfig{
		CSRFCookieName: "qt_csrf",
		CSRFHeaderName: "X-XSRF-TOKEN",
		CSRFSameSite:   "Lax",
	})

	request := httptest.NewRequest(http.MethodGet, "/api/auth/csrf", nil)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if contentType := response.Header().Get("Content-Type"); !strings.Contains(contentType, "application/json") {
		t.Fatalf("Content-Type = %q, want JSON", contentType)
	}
	setCookie := response.Header().Get("Set-Cookie")
	if !strings.Contains(setCookie, "qt_csrf=") || !strings.Contains(setCookie, "HttpOnly") || !strings.Contains(setCookie, "SameSite=Lax") {
		t.Fatalf("Set-Cookie = %q, want qt_csrf HttpOnly SameSite=Lax", setCookie)
	}
	assertFreshCSRFToken(t, response)
}

func TestCsrfEndpointReusesExistingCookieToken(t *testing.T) {
	server := NewServer(ServerConfig{
		CSRFCookieName: "qt_csrf",
		CSRFHeaderName: "X-XSRF-TOKEN",
	})

	existing := auth.NewToken()
	request := httptest.NewRequest(http.MethodGet, "/api/auth/csrf", nil)
	request.AddCookie(&http.Cookie{Name: "qt_csrf", Value: existing})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if body := response.Body.String(); !strings.Contains(body, `"token":"`+existing+`"`) {
		t.Fatalf("body = %s, want reused token %s", body, existing)
	}
	if setCookie := response.Header().Get("Set-Cookie"); !strings.Contains(setCookie, "qt_csrf="+existing) {
		t.Fatalf("Set-Cookie = %q, want reused token", setCookie)
	}
}

func TestCsrfEndpointReplacesMalformedCookieToken(t *testing.T) {
	server := NewServer(ServerConfig{
		CSRFCookieName: "qt_csrf",
		CSRFHeaderName: "X-XSRF-TOKEN",
	})

	request := httptest.NewRequest(http.MethodGet, "/api/auth/csrf", nil)
	request.AddCookie(&http.Cookie{Name: "qt_csrf", Value: "attacker-supplied-value"})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if body := response.Body.String(); strings.Contains(body, "attacker-supplied-value") {
		t.Fatalf("body = %s, must not echo malformed cookie value", body)
	}
	assertFreshCSRFToken(t, response)
}

func assertFreshCSRFToken(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	var body struct{ HeaderName, Token string }
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.HeaderName != "X-XSRF-TOKEN" {
		t.Fatalf("body = %s, %v, want CSRF headerName", response.Body.String(), err)
	}
	if setCookie := response.Header().Get("Set-Cookie"); !isWellFormedCSRFToken(body.Token) || !strings.HasPrefix(setCookie, "qt_csrf="+body.Token+";") {
		t.Fatalf("token = %q, Set-Cookie = %q, want one well-formed token in both", body.Token, setCookie)
	}
}

func TestCsrfProtectionRejectsMutatingAPIRequestsWithoutMatchingToken(t *testing.T) {
	server := NewServer(ServerConfig{
		App:            &fakeApp{},
		CSRFEnabled:    true,
		CSRFCookieName: "qt_csrf",
		CSRFHeaderName: "X-XSRF-TOKEN",
	})

	for _, test := range []struct{ name, cookie, header string }{
		{"no cookie", "", ""},
		{"missing header", "csrf-token", ""},
		{"wrong header", "csrf-token", "other-token"},
	} {
		request := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
		if test.cookie != "" {
			request.AddCookie(&http.Cookie{Name: "qt_csrf", Value: test.cookie})
		}
		if test.header != "" {
			request.Header.Set("X-XSRF-TOKEN", test.header)
		}
		response := serve(server, request)

		if response.Code != http.StatusForbidden {
			t.Fatalf("%s: status = %d, want %d", test.name, response.Code, http.StatusForbidden)
		}
		if !strings.Contains(response.Body.String(), `"message":"CSRF token is missing or invalid"`) {
			t.Fatalf("%s: body = %s, want CSRF error", test.name, response.Body.String())
		}
	}
}

func TestCsrfProtectionAllowsMutatingAPIRequestsWithMatchingToken(t *testing.T) {
	app := &fakeApp{}
	server := NewServer(ServerConfig{
		App:               app,
		CSRFEnabled:       true,
		CSRFCookieName:    "qt_csrf",
		CSRFHeaderName:    "X-XSRF-TOKEN",
		SessionCookieName: "qt_session",
	})

	request := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	request.AddCookie(&http.Cookie{Name: "qt_csrf", Value: "csrf-token"})
	request.AddCookie(&http.Cookie{Name: "qt_session", Value: "session-token"})
	request.Header.Set("X-XSRF-TOKEN", "csrf-token")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusNoContent, response.Body.String())
	}
	if app.revokedToken != "session-token" {
		t.Fatalf("revokedToken = %q, want session-token", app.revokedToken)
	}
}
