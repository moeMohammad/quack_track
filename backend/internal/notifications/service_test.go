package notifications

import (
	"context"
	"testing"
	"time"
)

func TestListNotificationsPaginatesAndIncludesUnreadCount(t *testing.T) {
	store := NewMemoryStore()
	store.SaveNotification(Notification{
		ID:               "notification-1",
		RecipientID:      "viewer-id",
		NotificationType: "comment_replied",
		Actor:            &ActorSummary{ID: "actor-id", Username: "rev2", Role: "user"},
		PostID:           pointer("post-id"),
		CommentID:        pointer("comment-id"),
		Preview:          pointer("I agree with this"),
		CreatedAt:        parseTime("2026-04-25T08:00:00Z"),
	})
	store.SaveNotification(Notification{
		ID:               "notification-2",
		RecipientID:      "viewer-id",
		NotificationType: "post_liked",
		ReadAt:           pointer(parseTime("2026-04-25T09:00:00Z")),
		CreatedAt:        parseTime("2026-04-24T08:00:00Z"),
	})
	store.SaveNotification(Notification{
		ID:               "other-notification",
		RecipientID:      "other-id",
		NotificationType: "post_liked",
		CreatedAt:        parseTime("2026-04-26T08:00:00Z"),
	})
	service := NewService(store)

	page, err := service.ListNotifications(context.Background(), "viewer-id", 0, 10)
	if err != nil {
		t.Fatalf("ListNotifications returned error: %v", err)
	}
	if page.UnreadCount != 1 || page.TotalElements != 2 || page.TotalPages != 1 || !page.Last {
		t.Fatalf("page metadata = %#v, want two total and one unread", page)
	}
	if len(page.Content) != 2 || page.Content[0].ID != "notification-1" || page.Content[0].Actor == nil || page.Content[0].Actor.Username != "rev2" {
		t.Fatalf("content = %#v, want most recent notification with actor", page.Content)
	}
	if page.Content[0].Preview == nil || *page.Content[0].Preview != "I agree with this" || page.Content[0].PostID == nil || *page.Content[0].PostID != "post-id" {
		t.Fatalf("first notification = %#v, want preview and post id", page.Content[0])
	}
}

func TestUnreadCountReturnsViewerUnreadOnly(t *testing.T) {
	store := NewMemoryStore()
	store.SaveNotification(Notification{ID: "notification-1", RecipientID: "viewer-id", NotificationType: "post_liked", CreatedAt: parseTime("2026-04-25T08:00:00Z")})
	store.SaveNotification(Notification{ID: "notification-2", RecipientID: "viewer-id", NotificationType: "comment_replied", ReadAt: pointer(parseTime("2026-04-25T09:00:00Z")), CreatedAt: parseTime("2026-04-24T08:00:00Z")})
	store.SaveNotification(Notification{ID: "other-notification", RecipientID: "other-id", NotificationType: "post_liked", CreatedAt: parseTime("2026-04-26T08:00:00Z")})
	service := NewService(store)

	response, err := service.UnreadCount(context.Background(), "viewer-id")
	if err != nil {
		t.Fatalf("UnreadCount returned error: %v", err)
	}
	if response.UnreadCount != 1 {
		t.Fatalf("UnreadCount = %d, want 1", response.UnreadCount)
	}
}

func TestMarkReadAndMarkAllRead(t *testing.T) {
	store := NewMemoryStore()
	store.SaveNotification(Notification{ID: "notification-1", RecipientID: "viewer-id", NotificationType: "post_liked", CreatedAt: parseTime("2026-04-25T08:00:00Z")})
	store.SaveNotification(Notification{ID: "notification-2", RecipientID: "viewer-id", NotificationType: "comment_replied", CreatedAt: parseTime("2026-04-24T08:00:00Z")})
	service := NewService(store)

	if err := service.MarkRead(context.Background(), "viewer-id", "notification-1"); err != nil {
		t.Fatalf("MarkRead returned error: %v", err)
	}
	first, ok := store.Notification("notification-1")
	if !ok || first.ReadAt == nil {
		t.Fatalf("notification after MarkRead = %#v ok=%v, want read timestamp", first, ok)
	}

	if err := service.MarkRead(context.Background(), "other-id", "notification-2"); err == nil {
		t.Fatalf("MarkRead for another user returned nil error, want not found")
	} else {
		assertHTTPError(t, err, 404, "Notification not found")
	}

	if err := service.MarkAllRead(context.Background(), "viewer-id"); err != nil {
		t.Fatalf("MarkAllRead returned error: %v", err)
	}
	second, ok := store.Notification("notification-2")
	if !ok || second.ReadAt == nil {
		t.Fatalf("notification after MarkAllRead = %#v ok=%v, want read timestamp", second, ok)
	}
}

func parseTime(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return parsed
}

func pointer[T any](value T) *T {
	return &value
}
