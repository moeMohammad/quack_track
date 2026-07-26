package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quacktrack/backend/internal/notifications"
)

func TestNotificationRoutesUseAuthenticatedViewer(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "viewer-id", Username: "viewer", Role: "user"}}
	notificationApp := &fakeNotifications{
		page: notifications.PageResponse{
			Content: []notifications.NotificationResponse{{
				ID:               "notification-id",
				NotificationType: "comment_replied",
				Actor:            &notifications.ActorSummary{ID: "actor-id", Username: "rev2", Role: "user"},
				PostID:           pointer("post-id"),
				CommentID:        pointer("comment-id"),
				Preview:          pointer("I agree with this"),
				CreatedAt:        "2026-04-25T08:00:00Z",
			}},
			Page:          0,
			Size:          10,
			TotalElements: 1,
			TotalPages:    1,
			Last:          true,
			UnreadCount:   4,
		},
	}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Notifications: notificationApp})

	list := httptest.NewRequest(http.MethodGet, "/api/notifications?page=0&size=10", nil)
	list.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	listResponse := httptest.NewRecorder()
	server.ServeHTTP(listResponse, list)
	if listResponse.Code != http.StatusOK || !strings.Contains(listResponse.Body.String(), `"unreadCount":4`) || !strings.Contains(listResponse.Body.String(), `"notificationType":"comment_replied"`) {
		t.Fatalf("list status=%d body=%s, want notification page", listResponse.Code, listResponse.Body.String())
	}
	if notificationApp.listViewerID != "viewer-id" || notificationApp.listPage != 0 || notificationApp.listSize != 10 {
		t.Fatalf("list args viewer=%q page=%d size=%d, want viewer-id 0/10", notificationApp.listViewerID, notificationApp.listPage, notificationApp.listSize)
	}

	unread := httptest.NewRequest(http.MethodGet, "/api/notifications/unread-count", nil)
	unread.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	unreadResponse := httptest.NewRecorder()
	server.ServeHTTP(unreadResponse, unread)
	if unreadResponse.Code != http.StatusOK || !strings.Contains(unreadResponse.Body.String(), `"unreadCount":4`) {
		t.Fatalf("unread-count status=%d body=%s, want unread count", unreadResponse.Code, unreadResponse.Body.String())
	}
	if notificationApp.unreadViewerID != "viewer-id" {
		t.Fatalf("unread-count viewer=%q, want viewer-id", notificationApp.unreadViewerID)
	}

	mark := httptest.NewRequest(http.MethodPatch, "/api/notifications/notification-id/read", nil)
	mark.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	markResponse := httptest.NewRecorder()
	server.ServeHTTP(markResponse, mark)
	if markResponse.Code != http.StatusNoContent || notificationApp.markViewerID != "viewer-id" || notificationApp.markNotificationID != "notification-id" {
		t.Fatalf("mark status=%d viewer=%q notification=%q, want no content viewer notification", markResponse.Code, notificationApp.markViewerID, notificationApp.markNotificationID)
	}

	readAll := httptest.NewRequest(http.MethodPatch, "/api/notifications/read-all", nil)
	readAll.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	readAllResponse := httptest.NewRecorder()
	server.ServeHTTP(readAllResponse, readAll)
	if readAllResponse.Code != http.StatusNoContent || notificationApp.markAllViewerID != "viewer-id" {
		t.Fatalf("read-all status=%d viewer=%q, want no content viewer-id", readAllResponse.Code, notificationApp.markAllViewerID)
	}
}

type fakeNotifications struct {
	page               notifications.PageResponse
	listViewerID       string
	listPage           int
	listSize           int
	unreadViewerID     string
	markViewerID       string
	markNotificationID string
	markAllViewerID    string
}

func (f *fakeNotifications) UnreadCount(_ context.Context, viewerID string) (notifications.UnreadCountResponse, error) {
	f.unreadViewerID = viewerID
	return notifications.UnreadCountResponse{UnreadCount: f.page.UnreadCount}, nil
}

func (f *fakeNotifications) ListNotifications(_ context.Context, viewerID string, page int, size int) (notifications.PageResponse, error) {
	f.listViewerID = viewerID
	f.listPage = page
	f.listSize = size
	return f.page, nil
}

func (f *fakeNotifications) MarkRead(_ context.Context, viewerID string, notificationID string) error {
	f.markViewerID = viewerID
	f.markNotificationID = notificationID
	return nil
}

func (f *fakeNotifications) MarkAllRead(_ context.Context, viewerID string) error {
	f.markAllViewerID = viewerID
	return nil
}
