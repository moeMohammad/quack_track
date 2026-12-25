package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// testRoute has two segments so it avoids the GET /{seoFile} catch-all.
const testRoute = "/test/route"

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(NewLogger(&logs))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &logs
}

func parseLogEntry(t *testing.T, logs *bytes.Buffer) map[string]any {
	t.Helper()
	var entry map[string]any
	if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
		t.Fatalf("log output %q is not a single JSON entry: %v", logs.String(), err)
	}
	return entry
}

func serverWithRoute(handler http.HandlerFunc) *Server {
	server := NewServer(ServerConfig{})
	server.mux.HandleFunc(testRoute, handler)
	return server
}

func TestUnexpectedErrorIsLoggedWithRequestID(t *testing.T) {
	logs := captureLogs(t)
	server := serverWithRoute(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, fmt.Errorf("load library: %w", errors.New("connection refused")))
	})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, testRoute+"?token=reset-secret", nil))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	if strings.Contains(response.Body.String(), "connection refused") {
		t.Fatalf("response leaked the internal error: %s", response.Body.String())
	}
	if strings.Contains(logs.String(), "reset-secret") {
		t.Fatalf("log leaked the query string: %s", logs.String())
	}

	entry := parseLogEntry(t, logs)
	if entry["severity"] != "ERROR" {
		t.Fatalf("severity = %v, want ERROR", entry["severity"])
	}
	if entry["message"] != "request failed" {
		t.Fatalf("message = %v, want request failed", entry["message"])
	}
	if entry["error"] != "load library: connection refused" {
		t.Fatalf("error = %v, want the original error", entry["error"])
	}
	if entry["path"] != testRoute || entry["method"] != http.MethodGet {
		t.Fatalf("path/method = %v %v, want GET "+testRoute, entry["method"], entry["path"])
	}
	requestID := response.Header().Get(requestIDHeader)
	if requestID == "" || entry["request_id"] != requestID {
		t.Fatalf("request_id = %v, header = %q, want matching non-empty IDs", entry["request_id"], requestID)
	}
}

func TestClientErrorsAreNotLogged(t *testing.T) {
	logs := captureLogs(t)
	server := serverWithRoute(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, NewHTTPError(http.StatusNotFound, "Not found"))
	})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, testRoute, nil))

	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", response.Code)
	}
	if logs.Len() != 0 {
		t.Fatalf("logged a client error: %s", logs.String())
	}
}

func TestInvalidRequestTextIsAClientError(t *testing.T) {
	for name, test := range map[string]struct {
		err    pgconn.PgError
		status int
	}{
		"malformed id":      {pgconn.PgError{Code: "22P02", Routine: "string_to_uuid"}, http.StatusNotFound},
		"NUL byte":          {pgconn.PgError{Code: "22021"}, http.StatusBadRequest},
		"unknown enum name": {pgconn.PgError{Code: "22P02", Routine: "enum_in"}, http.StatusInternalServerError},
	} {
		t.Run(name, func(t *testing.T) {
			logs := captureLogs(t)
			response := httptest.NewRecorder()

			writeError(response, fmt.Errorf("query: %w", &test.err))

			if response.Code != test.status {
				t.Fatalf("status = %d, want %d", response.Code, test.status)
			}
			if logged := logs.Len() > 0; logged != (test.status == http.StatusInternalServerError) {
				t.Fatalf("logs = %q, want an entry only for a 500", logs.String())
			}
		})
	}
}

func TestCanceledRequestIsNotLoggedAsError(t *testing.T) {
	logs := captureLogs(t)
	server := serverWithRoute(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, fmt.Errorf("query: %w", context.Canceled))
	})

	server.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, testRoute, nil))

	if entry := parseLogEntry(t, logs); entry["severity"] != "INFO" {
		t.Fatalf("severity = %v, want INFO", entry["severity"])
	}
}

func TestLoggerMapsWarnToCloudLoggingSeverity(t *testing.T) {
	var logs bytes.Buffer
	NewLogger(&logs).Warn("slow")

	if entry := parseLogEntry(t, &logs); entry["severity"] != "WARNING" {
		t.Fatalf("severity = %v, want WARNING", entry["severity"])
	}
}

func TestPanicReturnsServerErrorAndLogsStack(t *testing.T) {
	logs := captureLogs(t)
	server := serverWithRoute(func(http.ResponseWriter, *http.Request) {
		panic("nil map write")
	})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, testRoute, nil))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	if !strings.Contains(response.Body.String(), "Unexpected server error") {
		t.Fatalf("body = %s, want the generic error", response.Body.String())
	}
	entry := parseLogEntry(t, logs)
	if entry["panic"] != "nil map write" {
		t.Fatalf("panic = %v, want the panic value", entry["panic"])
	}
	if stack, _ := entry["stack_trace"].(string); !strings.Contains(stack, "logging_test.go") {
		t.Fatalf("stack_trace = %q, want the panicking frame", stack)
	}
	if entry["request_id"] != response.Header().Get(requestIDHeader) {
		t.Fatalf("request_id = %v, want the response header", entry["request_id"])
	}
}

func TestPanicAfterResponseStartedKeepsResponse(t *testing.T) {
	captureLogs(t)
	server := serverWithRoute(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusCreated, map[string]string{"ok": "yes"})
		panic("after write")
	})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, testRoute, nil))

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", response.Code)
	}
	if strings.Contains(response.Body.String(), "Unexpected server error") {
		t.Fatalf("error appended to a started response: %s", response.Body.String())
	}
}

func TestAbortHandlerPanicIsNotSwallowed(t *testing.T) {
	logs := captureLogs(t)
	server := serverWithRoute(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	})

	defer func() {
		if recovered := recover(); recovered != http.ErrAbortHandler {
			t.Fatalf("recovered = %v, want http.ErrAbortHandler", recovered)
		}
		if logs.Len() != 0 {
			t.Fatalf("logged a deliberate abort: %s", logs.String())
		}
	}()
	server.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, testRoute, nil))
}

type lookupFailingApp struct {
	*fakeApp
	err error
}

func (a lookupFailingApp) Me(context.Context, string) (AuthUser, error) {
	return AuthUser{}, a.err
}

func TestFailedSessionLookupIsLoggedAsServerError(t *testing.T) {
	logs := captureLogs(t)
	server := NewServer(ServerConfig{App: lookupFailingApp{fakeApp: &fakeApp{}, err: errors.New("connection refused")}})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, signedIn(http.MethodGet, "/api/auth/me", ""))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	if strings.Contains(response.Header().Get("Set-Cookie"), "qt_session") {
		t.Fatalf("Set-Cookie = %q, want the session cookie left alone", response.Header().Get("Set-Cookie"))
	}
	entry := parseLogEntry(t, logs)
	if entry["error"] != "connection refused" || entry["request_id"] != response.Header().Get(requestIDHeader) {
		t.Fatalf("log entry = %v, want the lookup failure with the request ID", entry)
	}
}

type verifyFailingApp struct {
	*fakeApp
	err error
}

func (a verifyFailingApp) VerifyEmail(context.Context, string) error {
	return a.err
}

func TestVerifyEmailServerFailureIsLoggedAndNotBlamedOnTheLink(t *testing.T) {
	logs := captureLogs(t)
	lookupErr := fmt.Errorf("find email verification token: %w", errors.New("connection refused"))
	server := NewServer(ServerConfig{App: verifyFailingApp{fakeApp: &fakeApp{}, err: lookupErr}})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/auth/verify-email?token=raw-token", nil))

	if location := response.Header().Get("Location"); response.Code != http.StatusFound || !strings.HasSuffix(location, "/?emailVerification=error") {
		t.Fatalf("status = %d, location = %q, want a redirect reporting a server error", response.Code, location)
	}
	entry := parseLogEntry(t, logs)
	if entry["error"] != lookupErr.Error() || entry["request_id"] != response.Header().Get(requestIDHeader) {
		t.Fatalf("log entry = %v, want the lookup failure with the request ID", entry)
	}
}

func TestVerifyEmailBadLinkIsNotLogged(t *testing.T) {
	logs := captureLogs(t)
	badLink := NewHTTPError(http.StatusBadRequest, "Email verification link is invalid or expired")
	server := NewServer(ServerConfig{App: verifyFailingApp{fakeApp: &fakeApp{}, err: badLink}})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/auth/verify-email?token=raw-token", nil))

	if location := response.Header().Get("Location"); response.Code != http.StatusFound || !strings.HasSuffix(location, "/?emailVerification=failed") {
		t.Fatalf("status = %d, location = %q, want a redirect reporting a bad link", response.Code, location)
	}
	if logs.Len() != 0 {
		t.Fatalf("logs = %q, want nothing logged for a bad link", logs.String())
	}
}

func TestViewerLookup(t *testing.T) {
	unauthenticated := NewHTTPError(http.StatusUnauthorized, "Authentication required")
	cases := []struct {
		name    string
		err     error
		wantLog bool
	}{
		{name: "no valid session", err: unauthenticated},
		{name: "client disconnected", err: fmt.Errorf("query: %w", context.Canceled)},
		{name: "failed lookup", err: errors.New("connection refused"), wantLog: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logs := captureLogs(t)
			server := NewServer(ServerConfig{App: lookupFailingApp{fakeApp: &fakeApp{}, err: tc.err}})

			request := signedIn(http.MethodGet, testRoute, "")
			if viewer := server.viewerIDOrNil(request); viewer != nil {
				t.Fatalf("viewerIDOrNil() = %v, want nil", *viewer)
			}

			if got := logs.Len() != 0; got != tc.wantLog {
				t.Fatalf("logged = %v, want %v: %s", got, tc.wantLog, logs.String())
			}
		})
	}
}

func jsonBodyOfSize(size int) string {
	const wrapper = `{"value":""}`
	return `{"value":"` + strings.Repeat("a", size-len(wrapper)) + `"}`
}

func TestDecodeJSONEnforcesBodyLimit(t *testing.T) {
	logs := captureLogs(t)
	server := serverWithRoute(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Value string `json:"value"`
		}
		if decodeJSON(w, r, &request) {
			writeJSON(w, http.StatusOK, nil)
		}
	})

	cases := []struct {
		name string
		size int
		want int
	}{
		{name: "at limit", size: maxJSONBodyBytes, want: http.StatusOK},
		{name: "over limit", size: maxJSONBodyBytes + 1, want: http.StatusRequestEntityTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			server.ServeHTTP(response, httptest.NewRequest(http.MethodPost, testRoute, strings.NewReader(jsonBodyOfSize(tc.size))))

			if response.Code != tc.want {
				t.Fatalf("status = %d, want %d", response.Code, tc.want)
			}
		})
	}
	if logs.Len() != 0 {
		t.Fatalf("logged a client error: %s", logs.String())
	}
}

func TestDecodeJSONStillRejectsMalformedBody(t *testing.T) {
	server := serverWithRoute(func(w http.ResponseWriter, r *http.Request) {
		var request map[string]any
		decodeJSON(w, r, &request)
	})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodPost, testRoute, strings.NewReader("{")))

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", response.Code)
	}
}
