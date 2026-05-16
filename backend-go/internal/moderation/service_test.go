package moderation

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSelfPostDeletionAllowsMissingReason(t *testing.T) {
	store := NewMemoryStore()
	store.SavePostTarget(Target{ID: "post-id", UserID: "user-id", Email: "duck@example.com", Username: "Duck Fan"})
	service := NewService(store)

	err := service.DeletePost(context.Background(), "user-id", "user", "post-id", ActionRequest{})

	if err != nil {
		t.Fatalf("DeletePost returned error: %v", err)
	}
	if _, ok := store.deletedPosts["post-id"]; !ok {
		t.Fatalf("post was not deleted")
	}
	if store.deletedPosts["post-id"] != nil {
		t.Fatalf("self delete reason = %#v, want nil optional reason", store.deletedPosts["post-id"])
	}
	if len(store.notifications) != 0 || len(store.warnings) != 0 {
		t.Fatalf("self delete created moderation side effects: notifications=%#v warnings=%#v", store.notifications, store.warnings)
	}
}

func TestStaffPostDeletionRequiresReason(t *testing.T) {
	store := NewMemoryStore()
	store.SavePostTarget(Target{ID: "post-id", UserID: "author-id", Email: "duck@example.com", Username: "Duck Fan"})
	service := NewService(store)

	err := service.DeletePost(context.Background(), "moderator-id", "moderator", "post-id", ActionRequest{Reason: stringPointer(" ")})

	assertHTTPError(t, err, http.StatusBadRequest, "Reason is required")
	if _, ok := store.deletedPosts["post-id"]; ok {
		t.Fatalf("post was deleted despite missing staff reason")
	}
}

func TestStaffPostDeletionRejectsTooLongReason(t *testing.T) {
	store := NewMemoryStore()
	store.SavePostTarget(Target{ID: "post-id", UserID: "author-id", Email: "duck@example.com", Username: "Duck Fan"})
	service := NewService(store)
	tooLong := strings.Repeat("a", 1001)

	err := service.DeletePost(context.Background(), "moderator-id", "moderator", "post-id", ActionRequest{Reason: &tooLong})

	assertHTTPError(t, err, http.StatusBadRequest, "Reason must be 1000 characters or fewer")
}

func TestNonStaffCannotDeleteAnotherUsersPost(t *testing.T) {
	store := NewMemoryStore()
	store.SavePostTarget(Target{ID: "post-id", UserID: "author-id", Email: "duck@example.com", Username: "Duck Fan"})
	service := NewService(store)

	err := service.DeletePost(context.Background(), "viewer-id", "user", "post-id", ActionRequest{Reason: stringPointer("Cleanup")})

	assertHTTPError(t, err, http.StatusForbidden, "You cannot delete this content")
}

func TestGeneratedPostDeletionIsRejected(t *testing.T) {
	store := NewMemoryStore()
	store.SavePostTarget(Target{ID: "post-id", UserID: "author-id", Generated: true, Email: "duck@example.com", Username: "Duck Fan"})
	service := NewService(store)

	err := service.DeletePost(context.Background(), "moderator-id", "moderator", "post-id", ActionRequest{Reason: stringPointer("Cleanup")})

	assertHTTPError(t, err, http.StatusBadRequest, "Generated posts cannot be deleted")
}

func TestStaffReviewDeletionWarnsAuthor(t *testing.T) {
	store := NewMemoryStore()
	store.SaveReviewTarget(Target{ID: "review-id", UserID: "author-id", Email: "duck@example.com", Username: "Duck Fan"})
	service := NewService(store)

	err := service.DeleteReview(context.Background(), "admin-id", "admin", "review-id", ActionRequest{
		Reason:   stringPointer("Spoilers outside spoiler tags"),
		WarnUser: boolPointer(true),
	})

	if err != nil {
		t.Fatalf("DeleteReview returned error: %v", err)
	}
	if store.deletedReviews["review-id"] == nil || *store.deletedReviews["review-id"] != "Spoilers outside spoiler tags" {
		t.Fatalf("deleted review reason = %#v", store.deletedReviews["review-id"])
	}
	if len(store.notifications) != 1 || store.notifications[0].NotificationType != "review_deleted" || store.notifications[0].RecipientID != "author-id" {
		t.Fatalf("notifications = %#v, want review_deleted for author", store.notifications)
	}
	if len(store.warnings) != 1 || store.warnings[0].SourceType != "review" || store.warnings[0].Reason != "Spoilers outside spoiler tags" {
		t.Fatalf("warnings = %#v, want review warning", store.warnings)
	}
}

func TestStaffReviewDeletionSendsWarningEmail(t *testing.T) {
	store := NewMemoryStore()
	store.SaveReviewTarget(Target{ID: "review-id", UserID: "author-id", Email: "duck@example.com", Username: "Duck Fan"})
	emailSender := &fakeModerationEmailSender{}
	service := NewService(store, Config{EmailSender: emailSender})

	err := service.DeleteReview(context.Background(), "admin-id", "admin", "review-id", ActionRequest{
		Reason:   stringPointer("Spoilers outside spoiler tags"),
		WarnUser: boolPointer(true),
	})

	if err != nil {
		t.Fatalf("DeleteReview returned error: %v", err)
	}
	if len(emailSender.warningEmails) != 1 {
		t.Fatalf("warningEmails = %#v, want one warning email", emailSender.warningEmails)
	}
	email := emailSender.warningEmails[0]
	if email.to != "duck@example.com" || email.username != "Duck Fan" || email.reason != "Spoilers outside spoiler tags" || email.warningCount != 1 {
		t.Fatalf("email = %#v, want warning email details", email)
	}
}

func TestSelfReviewDeletionAllowsMissingReason(t *testing.T) {
	store := NewMemoryStore()
	store.SaveReviewTarget(Target{ID: "review-id", UserID: "user-id", Email: "duck@example.com", Username: "Duck Fan"})
	service := NewService(store)

	err := service.DeleteReview(context.Background(), "user-id", "user", "review-id", ActionRequest{})

	if err != nil {
		t.Fatalf("DeleteReview returned error: %v", err)
	}
	if _, ok := store.deletedReviews["review-id"]; !ok {
		t.Fatalf("review was not deleted")
	}
	if store.deletedReviews["review-id"] != nil {
		t.Fatalf("self delete reason = %#v, want nil optional reason", store.deletedReviews["review-id"])
	}
}

func assertHTTPError(t *testing.T, err error, status int, message string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error")
	}
	httpErr, ok := err.(interface {
		HTTPStatus() int
		HTTPMessage() string
	})
	if !ok {
		t.Fatalf("error %T does not expose HTTP status", err)
	}
	if httpErr.HTTPStatus() != status || httpErr.HTTPMessage() != message {
		t.Fatalf("error = (%d, %q), want (%d, %q)", httpErr.HTTPStatus(), httpErr.HTTPMessage(), status, message)
	}
}

func stringPointer(value string) *string {
	return &value
}

func boolPointer(value bool) *bool {
	return &value
}

type fakeModerationEmailSender struct {
	warningEmails []warningEmail
}

type warningEmail struct {
	to           string
	username     string
	reason       string
	warningCount int
}

func (f *fakeModerationEmailSender) SendWarningEmail(_ context.Context, to string, username string, reason string, warningCount int) error {
	f.warningEmails = append(f.warningEmails, warningEmail{to: to, username: username, reason: reason, warningCount: warningCount})
	return nil
}

func (f *fakeModerationEmailSender) SendSuspensionEmail(context.Context, string, string, string, time.Time, string) error {
	return nil
}

func (f *fakeModerationEmailSender) SendBanEmail(context.Context, string, string, string, time.Time, string) error {
	return nil
}
