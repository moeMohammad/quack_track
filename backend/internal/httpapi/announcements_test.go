package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quacktrack/backend/internal/announcements"
)

func TestAnnouncementRoutesArePublicAndUsePlacement(t *testing.T) {
	announcementApp := &fakeAnnouncements{
		responses: []announcements.Response{{
			ID:          "announcement-id",
			Title:       "Site update",
			Body:        "New features are live",
			Placements:  []string{"home"},
			Status:      "published",
			PublishedAt: new("2026-05-16T08:00:00Z"),
		}},
	}
	server := NewServer(ServerConfig{Announcements: announcementApp})

	response := serve(server, httptest.NewRequest(http.MethodGet, "/api/announcements/active?placement=home", nil))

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

	response := serve(server, httptest.NewRequest(http.MethodGet, "/api/announcements/active?placement=profile", nil))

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

	listResponse := serve(server, signedIn(http.MethodGet, "/api/admin/announcements", ""))
	if listResponse.Code != http.StatusOK || !strings.Contains(listResponse.Body.String(), `"id":"announcement-id"`) || !announcementApp.listAllCalled {
		t.Fatalf("list status=%d body=%s called=%v, want announcement list", listResponse.Code, listResponse.Body.String(), announcementApp.listAllCalled)
	}

	createResponse := serve(server, signedIn(http.MethodPost, "/api/admin/announcements", `{"title":"Site update","body":"New features are live","placements":["home"],"status":"draft"}`))
	if createResponse.Code != http.StatusCreated || announcementApp.createActorID != "admin-id" || announcementApp.createRequest.Title != "Site update" {
		t.Fatalf("create status=%d body=%s actor=%q request=%#v", createResponse.Code, createResponse.Body.String(), announcementApp.createActorID, announcementApp.createRequest)
	}

	updateResponse := serve(server, signedIn(http.MethodPatch, "/api/admin/announcements/announcement-id", `{"title":"Edited","body":"New features are live"}`))
	if updateResponse.Code != http.StatusOK || announcementApp.updateActorID != "admin-id" || announcementApp.updateID != "announcement-id" || announcementApp.updateRequest.Title != "Edited" {
		t.Fatalf("update status=%d body=%s actor=%q id=%q request=%#v", updateResponse.Code, updateResponse.Body.String(), announcementApp.updateActorID, announcementApp.updateID, announcementApp.updateRequest)
	}

	publishResponse := serve(server, signedIn(http.MethodPost, "/api/admin/announcements/announcement-id/publish", ""))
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

func (f *fakeAnnouncements) Unpublish(context.Context, string, string) (announcements.Response, error) {
	return f.response, f.err
}
