package moderation

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/testutil"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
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

	err := service.DeletePost(context.Background(), "moderator-id", "moderator", "post-id", ActionRequest{Reason: new(" ")})

	testutil.AssertHTTPError(t, err, http.StatusBadRequest, "Reason is required")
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

	testutil.AssertHTTPError(t, err, http.StatusBadRequest, "Reason must be 1000 characters or fewer")
}

func TestNonStaffCannotDeleteAnotherUsersPost(t *testing.T) {
	store := NewMemoryStore()
	store.SavePostTarget(Target{ID: "post-id", UserID: "author-id", Email: "duck@example.com", Username: "Duck Fan"})
	service := NewService(store)

	err := service.DeletePost(context.Background(), "viewer-id", "user", "post-id", ActionRequest{Reason: new("Cleanup")})

	testutil.AssertHTTPError(t, err, http.StatusForbidden, "You cannot delete this content")
}

func TestGeneratedPostDeletionIsRejected(t *testing.T) {
	store := NewMemoryStore()
	store.SavePostTarget(Target{ID: "post-id", UserID: "author-id", Generated: true, Email: "duck@example.com", Username: "Duck Fan"})
	service := NewService(store)

	err := service.DeletePost(context.Background(), "moderator-id", "moderator", "post-id", ActionRequest{Reason: new("Cleanup")})

	testutil.AssertHTTPError(t, err, http.StatusBadRequest, "Generated posts cannot be deleted")
}

func TestStaffReviewDeletionWarnsAuthor(t *testing.T) {
	store := NewMemoryStore()
	store.SaveReviewTarget(Target{ID: "review-id", UserID: "author-id", Email: "duck@example.com", Username: "Duck Fan"})
	emailSender := &fakeModerationEmailSender{}
	service := NewService(store, Config{EmailSender: emailSender})

	err := service.DeleteReview(context.Background(), "admin-id", "admin", "review-id", ActionRequest{
		Reason:   new("Spoilers outside spoiler tags"),
		WarnUser: new(true),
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

type fakeModerationEmailSender struct {
	mu               sync.Mutex
	warningEmails    []warningEmail
	suspensionEmails []restrictionEmail
	banEmails        []restrictionEmail
}

type restrictionEmail struct {
	to           string
	username     string
	reason       string
	until        time.Time
	supportEmail string
}

type warningEmail struct {
	to           string
	username     string
	reason       string
	warningCount int
}

func (f *fakeModerationEmailSender) SendWarningEmail(_ context.Context, to string, username string, reason string, warningCount int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.warningEmails = append(f.warningEmails, warningEmail{to: to, username: username, reason: reason, warningCount: warningCount})
	return nil
}

func (f *fakeModerationEmailSender) SendSuspensionEmail(_ context.Context, to string, username string, reason string, until time.Time, supportEmail string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.suspensionEmails = append(f.suspensionEmails, restrictionEmail{to, username, reason, until, supportEmail})
	return nil
}

func (f *fakeModerationEmailSender) SendBanEmail(_ context.Context, to string, username string, reason string, until time.Time, supportEmail string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.banEmails = append(f.banEmails, restrictionEmail{to, username, reason, until, supportEmail})
	return nil
}

func TestWarningsEscalateToSuspensionThenBan(t *testing.T) {
	store := NewMemoryStore()
	store.SaveReviewTarget(Target{ID: "review-id", UserID: "author-id", Email: "duck@example.com", Username: "Duck Fan"})
	emailSender := &fakeModerationEmailSender{}
	service := NewService(store, Config{EmailSender: emailSender, SuspensionDays: 3, BanAppealDays: 20, SupportEmail: "appeals@example.com"})

	for warning, want := range []struct{ suspensions, bans int }{{0, 0}, {0, 0}, {1, 0}, {2, 0}, {2, 1}, {2, 2}} {
		if err := service.DeleteReview(context.Background(), "admin-id", "admin", "review-id", ActionRequest{Reason: new("Spoilers"), WarnUser: new(true)}); err != nil {
			t.Fatalf("DeleteReview() for warning %d error = %v", warning+1, err)
		}
		if len(store.suspensions) != want.suspensions || len(store.bans) != want.bans || len(store.revokedUsers) != want.suspensions+want.bans {
			t.Fatalf("after warning %d: suspensions=%#v bans=%#v revoked=%v, want %+v", warning+1, store.suspensions, store.bans, store.revokedUsers, want)
		}
		if len(emailSender.warningEmails) != warning+1 || emailSender.warningEmails[warning].warningCount != warning+1 {
			t.Fatalf("after warning %d: warningEmails = %#v", warning+1, emailSender.warningEmails)
		}
		if len(emailSender.suspensionEmails) != want.suspensions || len(emailSender.banEmails) != want.bans {
			t.Fatalf("after warning %d: suspensionEmails=%#v banEmails=%#v, want %+v", warning+1, emailSender.suspensionEmails, emailSender.banEmails, want)
		}
	}

	for _, check := range []struct {
		restriction Restriction
		email       restrictionEmail
		days        int
	}{
		{store.suspensions[0], emailSender.suspensionEmails[0], 3},
		{store.bans[0], emailSender.banEmails[0], 20},
	} {
		until := check.restriction.Until
		if check.restriction != (Restriction{UserID: "author-id", ActorID: "admin-id", Reason: "Spoilers", Until: until}) || time.Until(until.AddDate(0, 0, -check.days)).Abs() > time.Minute {
			t.Fatalf("restriction = %#v, want %d days for the author", check.restriction, check.days)
		}
		if check.email != (restrictionEmail{"duck@example.com", "Duck Fan", "Spoilers", until, "appeals@example.com"}) {
			t.Fatalf("email = %#v, want the restriction's details", check.email)
		}
	}
	if store.revokedUsers[0] != "author-id" {
		t.Fatalf("revokedUsers = %v, want the author", store.revokedUsers)
	}
}

func TestStaffCannotWarnUsersTheyDoNotOutrank(t *testing.T) {
	warn, reason := true, "Off-topic"
	for _, test := range []struct{ actorRole, targetRole string }{
		{"moderator", "moderator"},
		{"moderator", "admin"},
		{"moderator", "owner"},
		{"admin", "owner"},
	} {
		t.Run(test.actorRole+" warns "+test.targetRole, func(t *testing.T) {
			store := NewMemoryStore()
			store.SavePostTarget(Target{ID: "post-id", UserID: "target-id", Role: test.targetRole})
			store.SaveReviewTarget(Target{ID: "review-id", UserID: "target-id", Role: test.targetRole})
			service := NewService(store)
			request := ActionRequest{Reason: &reason, WarnUser: &warn}

			testutil.AssertHTTPError(t, service.DeletePost(context.Background(), "staff-id", test.actorRole, "post-id", request), http.StatusForbidden, "You cannot warn this user")
			testutil.AssertHTTPError(t, service.DeleteReview(context.Background(), "staff-id", test.actorRole, "review-id", request), http.StatusForbidden, "You cannot warn this user")

			request.WarnUser = nil
			if err := service.DeletePost(context.Background(), "staff-id", test.actorRole, "post-id", request); err != nil {
				t.Fatalf("DeletePost() without a warning error = %v, want the post still there to delete", err)
			}
		})
	}
}

func TestPreviewFitsTheNotificationColumn(t *testing.T) {
	for name, value := range map[string]string{
		"latin":     strings.Repeat("a", 161),
		"multibyte": strings.Repeat("ب", 500),
	} {
		t.Run(name, func(t *testing.T) {
			got := Preview(value)
			if utf8.RuneCountInString(got) != 160 || !utf8.ValidString(got) || !strings.HasSuffix(got, "…") {
				t.Fatalf("Preview() = %q (%d characters), want 160 ending in an ellipsis", got, utf8.RuneCountInString(got))
			}
		})
	}
	if exact := strings.Repeat("ب", 160); Preview(exact) != exact {
		t.Fatal("Preview() shortened a reason that already fits")
	}
}
