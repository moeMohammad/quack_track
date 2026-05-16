package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quacktrack/backend-go/internal/announcements"
)

func TestAnnouncementRoutesArePublicAndUsePlacement(t *testing.T) {
	announcementApp := &fakeAnnouncements{
		responses: []announcements.Response{{
			ID:          "announcement-id",
			Title:       "Site update",
			Body:        "New features are live",
			Placements:  []string{"home"},
			Status:      "published",
			PublishedAt: pointer("2026-05-16T08:00:00Z"),
		}},
	}
	server := NewServer(ServerConfig{Announcements: announcementApp})

	request := httptest.NewRequest(http.MethodGet, "/api/announcements/active?placement=home", nil)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"id":"announcement-id"`) || !strings.Contains(response.Body.String(), `"publishedAt":"2026-05-16T08:00:00Z"`) {
		t.Fatalf("status=%d body=%s, want announcement list", response.Code, response.Body.String())
	}
	if announcementApp.placement != "home" {
		t.Fatalf("placement = %q, want home", announcementApp.placement)
	}
}

func TestAnnouncementRouteReturnsServiceValidationErrors(t *testing.T) {
	announcementApp := &fakeAnnouncements{
		err: announcements.NewHTTPError(http.StatusBadRequest, "Unsupported announcement placement"),
	}
	server := NewServer(ServerConfig{Announcements: announcementApp})

	request := httptest.NewRequest(http.MethodGet, "/api/announcements/active?placement=profile", nil)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "Unsupported announcement placement") {
		t.Fatalf("status=%d body=%s, want validation error", response.Code, response.Body.String())
	}
}

func TestAdminAnnouncementRoutesPassActorAndRequests(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "admin-id", Username: "admin", Role: "admin"}}
	announcementApp := &fakeAnnouncements{
		responses: []announcements.Response{{
			ID:         "announcement-id",
			Title:      "Site update",
			Body:       "New features are live",
			Placements: []string{"home", "social"},
			Status:     "draft",
		}},
		response: announcements.Response{
			ID:         "announcement-id",
			Title:      "Site update",
			Body:       "New features are live",
			Placements: []string{"home"},
			Status:     "draft",
		},
	}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Announcements: announcementApp})

	list := httptest.NewRequest(http.MethodGet, "/api/admin/announcements", nil)
	list.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	listResponse := httptest.NewRecorder()
	server.ServeHTTP(listResponse, list)
	if listResponse.Code != http.StatusOK || !strings.Contains(listResponse.Body.String(), `"id":"announcement-id"`) || !announcementApp.listAllCalled {
		t.Fatalf("list status=%d body=%s called=%v, want announcement list", listResponse.Code, listResponse.Body.String(), announcementApp.listAllCalled)
	}

	create := httptest.NewRequest(http.MethodPost, "/api/admin/announcements", strings.NewReader(`{"title":"Site update","body":"New features are live","placements":["home"],"status":"draft"}`))
	create.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	create.Header.Set("Content-Type", "application/json")
	createResponse := httptest.NewRecorder()
	server.ServeHTTP(createResponse, create)
	if createResponse.Code != http.StatusCreated || announcementApp.createActorID != "admin-id" || announcementApp.createRequest.Title != "Site update" {
		t.Fatalf("create status=%d body=%s actor=%q request=%#v", createResponse.Code, createResponse.Body.String(), announcementApp.createActorID, announcementApp.createRequest)
	}

	update := httptest.NewRequest(http.MethodPatch, "/api/admin/announcements/announcement-id", strings.NewReader(`{"title":"Edited","body":"New features are live"}`))
	update.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	update.Header.Set("Content-Type", "application/json")
	updateResponse := httptest.NewRecorder()
	server.ServeHTTP(updateResponse, update)
	if updateResponse.Code != http.StatusOK || announcementApp.updateActorID != "admin-id" || announcementApp.updateID != "announcement-id" || announcementApp.updateRequest.Title != "Edited" {
		t.Fatalf("update status=%d body=%s actor=%q id=%q request=%#v", updateResponse.Code, updateResponse.Body.String(), announcementApp.updateActorID, announcementApp.updateID, announcementApp.updateRequest)
	}

	publish := httptest.NewRequest(http.MethodPost, "/api/admin/announcements/announcement-id/publish", nil)
	publish.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	publishResponse := httptest.NewRecorder()
	server.ServeHTTP(publishResponse, publish)
	if publishResponse.Code != http.StatusOK || announcementApp.publishActorID != "admin-id" || announcementApp.publishID != "announcement-id" {
		t.Fatalf("publish status=%d body=%s actor=%q id=%q", publishResponse.Code, publishResponse.Body.String(), announcementApp.publishActorID, announcementApp.publishID)
	}
}

type fakeAnnouncements struct {
	responses []announcements.Response
	response  announcements.Response
	err       error
	placement string

	listAllCalled bool

	createActorID string
	createRequest announcements.Request

	updateActorID string
	updateID      string
	updateRequest announcements.Request

	publishActorID string
	publishID      string

	unpublishActorID string
	unpublishID      string
}

func (f *fakeAnnouncements) Active(_ context.Context, placement string) ([]announcements.Response, error) {
	f.placement = placement
	return f.responses, f.err
}

func (f *fakeAnnouncements) ListAll(context.Context) ([]announcements.Response, error) {
	f.listAllCalled = true
	return f.responses, f.err
}

func (f *fakeAnnouncements) Create(_ context.Context, actorID string, request announcements.Request) (announcements.Response, error) {
	f.createActorID = actorID
	f.createRequest = request
	return f.response, f.err
}

func (f *fakeAnnouncements) Update(_ context.Context, actorID string, id string, request announcements.Request) (announcements.Response, error) {
	f.updateActorID = actorID
	f.updateID = id
	f.updateRequest = request
	return f.response, f.err
}

func (f *fakeAnnouncements) Publish(_ context.Context, actorID string, id string) (announcements.Response, error) {
	f.publishActorID = actorID
	f.publishID = id
	return f.response, f.err
}

func (f *fakeAnnouncements) Unpublish(_ context.Context, actorID string, id string) (announcements.Response, error) {
	f.unpublishActorID = actorID
	f.unpublishID = id
	return f.response, f.err
}
