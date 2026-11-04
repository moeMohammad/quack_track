package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quacktrack/backend/internal/calendar"
)

type fakeCalendar struct {
	renderBody  string
	renderErr   error
	renderToken string
	statusUser  string
	createdFor  string
	disabledFor string
}

func (f *fakeCalendar) Status(_ context.Context, userID string) (calendar.FeedStatus, error) {
	f.statusUser = userID
	return calendar.FeedStatus{Enabled: true}, nil
}

func (f *fakeCalendar) CreateLink(_ context.Context, userID string) (calendar.FeedLink, error) {
	f.createdFor = userID
	return calendar.FeedLink{Path: "/api/calendar/secret.ics"}, nil
}

func (f *fakeCalendar) Disable(_ context.Context, userID string) error {
	f.disabledFor = userID
	return nil
}

func (f *fakeCalendar) Render(_ context.Context, token string) (string, error) {
	f.renderToken = token
	return f.renderBody, f.renderErr
}

func signedIn(method string, target string, body string) *http.Request {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "qt_session", Value: "session-token"})
	return request
}

func accountServer(calendarApp CalendarApp, libraryApp LibraryApp) *Server {
	return NewServer(ServerConfig{
		App:      &fakeApp{authUser: AuthUser{ID: "user-1", Username: "duck"}},
		Library:  libraryApp,
		Calendar: calendarApp,
	})
}

func TestExportDownloadsAnAttachment(t *testing.T) {
	server := accountServer(&fakeCalendar{}, &fakeLibrary{})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, signedIn(http.MethodGet, "/api/auth/me/export", ""))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if got := response.Header().Get("Content-Disposition"); !strings.HasPrefix(got, `attachment; filename="quacktrack-export-`) {
		t.Fatalf("Content-Disposition = %q, want a dated attachment", got)
	}
	if got := response.Header().Get("Cache-Control"); !strings.Contains(got, "no-store") {
		t.Fatalf("Cache-Control = %q, want no-store for personal data", got)
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body["format"] != "quacktrack-export" {
		t.Fatalf("body = %s, %v, want the export", response.Body.String(), err)
	}
}

func TestExportRequiresASession(t *testing.T) {
	server := accountServer(&fakeCalendar{}, &fakeLibrary{})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/auth/me/export", nil))

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", response.Code)
	}
}

func TestExportIsRateLimited(t *testing.T) {
	server := NewServer(ServerConfig{RateLimitEnabled: true, App: &fakeApp{}})
	var status int
	for attempt := 0; attempt <= exportPermits; attempt++ {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, signedIn(http.MethodGet, "/api/auth/me/export", ""))
		status = response.Code
	}

	if status != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", status)
	}
}

func TestImportPassesTheBatchToTheSignedInUser(t *testing.T) {
	libraryApp := &fakeLibrary{}
	server := accountServer(&fakeCalendar{}, libraryApp)

	response := httptest.NewRecorder()
	server.ServeHTTP(response, signedIn(http.MethodPost, "/api/library/import", `{"items":[{"imdbId":"tt1","status":"completed"}]}`))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s, want 200", response.Code, response.Body.String())
	}
	if libraryApp.importUserID != "user-1" || libraryApp.importItems != 1 {
		t.Fatalf("import = %q with %d items, want user-1 with 1", libraryApp.importUserID, libraryApp.importItems)
	}
}

func TestImportRequiresASession(t *testing.T) {
	server := accountServer(&fakeCalendar{}, &fakeLibrary{})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/library/import", strings.NewReader(`{"items":[]}`)))

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", response.Code)
	}
}

func TestCalendarFeedSettingsUseTheSignedInUser(t *testing.T) {
	calendarApp := &fakeCalendar{}
	server := accountServer(calendarApp, &fakeLibrary{})

	create := httptest.NewRecorder()
	server.ServeHTTP(create, signedIn(http.MethodPost, "/api/library/calendar-feed", ""))
	if create.Code != http.StatusOK || !strings.Contains(create.Body.String(), "/api/calendar/secret.ics") {
		t.Fatalf("create = %d %s, want the link", create.Code, create.Body.String())
	}
	status := httptest.NewRecorder()
	server.ServeHTTP(status, signedIn(http.MethodGet, "/api/library/calendar-feed", ""))
	disable := httptest.NewRecorder()
	server.ServeHTTP(disable, signedIn(http.MethodDelete, "/api/library/calendar-feed", ""))

	if disable.Code != http.StatusNoContent {
		t.Fatalf("disable status = %d, want 204", disable.Code)
	}
	if calendarApp.createdFor != "user-1" || calendarApp.statusUser != "user-1" || calendarApp.disabledFor != "user-1" {
		t.Fatalf("calendar calls = %+v, want user-1 throughout", calendarApp)
	}
}

func TestCalendarFeedSettingsRequireASession(t *testing.T) {
	server := accountServer(&fakeCalendar{}, &fakeLibrary{})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/library/calendar-feed", nil))

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", response.Code)
	}
}

func TestCalendarFeedServesICSWithoutASession(t *testing.T) {
	calendarApp := &fakeCalendar{renderBody: "BEGIN:VCALENDAR\r\n"}
	server := accountServer(calendarApp, &fakeLibrary{})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/calendar/secret-token.ics", nil))

	if response.Code != http.StatusOK || response.Body.String() != "BEGIN:VCALENDAR\r\n" {
		t.Fatalf("response = %d %q, want the calendar", response.Code, response.Body.String())
	}
	if calendarApp.renderToken != "secret-token" {
		t.Fatalf("token = %q, want the path token without .ics", calendarApp.renderToken)
	}
	if got := response.Header().Get("Content-Type"); got != "text/calendar; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want text/calendar", got)
	}
	if got := response.Header().Get("Cache-Control"); got != "private, max-age=3600" {
		t.Fatalf("Cache-Control = %q, want an hour of private caching", got)
	}
}

func TestCalendarFeedHidesUnknownTokens(t *testing.T) {
	calendarApp := &fakeCalendar{renderErr: calendar.ErrFeedNotFound}
	server := accountServer(calendarApp, &fakeLibrary{})

	for _, target := range []string{"/api/calendar/wrong.ics", "/api/calendar/no-extension"} {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))

		if response.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d, want 404", target, response.Code)
		}
	}
}

func TestCalendarFailureLogsNeverIncludeTheToken(t *testing.T) {
	logs := captureLogs(t)
	server := accountServer(&fakeCalendar{renderErr: errors.New("tmdb down")}, &fakeLibrary{})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/calendar/secret-token.ics", nil))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	if strings.Contains(logs.String(), "secret-token") {
		t.Fatalf("log leaked the token: %s", logs.String())
	}
	if entry := parseLogEntry(t, logs); entry["path"] != "/api/calendar/[token]" {
		t.Fatalf("path = %v, want it redacted", entry["path"])
	}
}
