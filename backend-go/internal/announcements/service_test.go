package announcements

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestActiveAnnouncementsFiltersPlacementWindowAndSorts(t *testing.T) {
	now := time.Date(2026, 5, 16, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SetNow(now)
	store.SaveAnnouncement(Announcement{
		ID:          "home-latest",
		Title:       "Latest",
		Body:        "Latest body",
		Placements:  []string{"home", "social"},
		Status:      "published",
		PublishedAt: timePointer(now.Add(-time.Hour)),
		CreatedAt:   now.Add(-3 * time.Hour),
	})
	store.SaveAnnouncement(Announcement{
		ID:          "home-older",
		Title:       "Older",
		Body:        "Older body",
		Placements:  []string{"home"},
		Status:      "published",
		StartsAt:    timePointer(now.Add(-2 * time.Hour)),
		PublishedAt: timePointer(now.Add(-2 * time.Hour)),
		CreatedAt:   now.Add(-4 * time.Hour),
	})
	store.SaveAnnouncement(Announcement{ID: "draft", Placements: []string{"home"}, Status: "draft", CreatedAt: now})
	store.SaveAnnouncement(Announcement{ID: "future", Placements: []string{"home"}, Status: "published", StartsAt: timePointer(now.Add(time.Hour)), CreatedAt: now})
	store.SaveAnnouncement(Announcement{ID: "expired", Placements: []string{"home"}, Status: "published", ExpiresAt: timePointer(now.Add(-time.Second)), CreatedAt: now})
	store.SaveAnnouncement(Announcement{ID: "unpublished", Placements: []string{"home"}, Status: "published", UnpublishedAt: timePointer(now), CreatedAt: now})
	store.SaveAnnouncement(Announcement{ID: "social-only", Placements: []string{"social"}, Status: "published", CreatedAt: now})
	service := NewService(store)

	results, err := service.Active(context.Background(), " HOME ")
	if err != nil {
		t.Fatalf("Active returned error: %v", err)
	}
	if len(results) != 2 || results[0].ID != "home-latest" || results[1].ID != "home-older" {
		t.Fatalf("results = %#v, want latest then older home announcements", results)
	}
	if results[0].StartsAt != nil || results[0].PublishedAt == nil || *results[0].PublishedAt != "2026-05-16T11:00:00Z" {
		t.Fatalf("time mapping = %#v", results[0])
	}
}

func TestActiveAnnouncementsRejectsUnsupportedPlacement(t *testing.T) {
	service := NewService(NewMemoryStore())

	_, err := service.Active(context.Background(), "profile")
	assertHTTPError(t, err, http.StatusBadRequest, "Unsupported announcement placement")
}

func TestCreateAnnouncementDefaultsAndNormalizesInput(t *testing.T) {
	now := time.Date(2026, 5, 16, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SetNow(now)
	store.SetNextID("announcement-id")
	service := NewService(store)

	response, err := service.Create(context.Background(), "admin-id", Request{
		Title:      "  Site update ",
		Body:       " New features are live ",
		Placements: []string{" HOME ", "social", "home"},
		Status:     " Scheduled ",
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	if response.ID != "announcement-id" || response.Title != "Site update" || response.Body != "New features are live" || response.Status != "scheduled" {
		t.Fatalf("response = %#v, want normalized announcement", response)
	}
	if len(response.Placements) != 2 || response.Placements[0] != "home" || response.Placements[1] != "social" {
		t.Fatalf("placements = %#v, want deduplicated placements", response.Placements)
	}

	defaulted, err := service.Create(context.Background(), "admin-id", Request{Title: "Defaulted", Body: "Body"})
	if err != nil {
		t.Fatalf("Create defaulted returned error: %v", err)
	}
	if defaulted.Status != "draft" || len(defaulted.Placements) != 2 || defaulted.Placements[0] != "home" || defaulted.Placements[1] != "social" {
		t.Fatalf("defaulted = %#v, want draft home/social defaults", defaulted)
	}
}

func TestUpdatePublishAndUnpublishAnnouncement(t *testing.T) {
	now := time.Date(2026, 5, 16, 12, 0, 0, 0, time.UTC)
	startsAt := now.Add(time.Hour)
	expiresAt := now.Add(2 * time.Hour)
	store := NewMemoryStore()
	store.SetNow(now)
	store.SaveAnnouncement(Announcement{
		ID:         "announcement-id",
		Title:      "Old",
		Body:       "Old body",
		Placements: []string{"home"},
		Status:     "draft",
		StartsAt:   &startsAt,
		ExpiresAt:  &expiresAt,
		CreatedAt:  now.Add(-time.Hour),
		UpdatedAt:  now.Add(-time.Hour),
	})
	service := NewService(store)

	updated, err := service.Update(context.Background(), "admin-id", "announcement-id", Request{Title: " New title "})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if updated.Title != "New title" || updated.Body != "Old body" || updated.StartsAt != nil || updated.ExpiresAt != nil {
		t.Fatalf("updated = %#v, want title changed and schedule cleared", updated)
	}

	published, err := service.Publish(context.Background(), "admin-id", "announcement-id")
	if err != nil {
		t.Fatalf("Publish returned error: %v", err)
	}
	if published.Status != "published" || published.PublishedAt == nil || *published.PublishedAt != "2026-05-16T12:00:00Z" || published.UnpublishedAt != nil {
		t.Fatalf("published = %#v, want published timestamp", published)
	}

	unpublished, err := service.Unpublish(context.Background(), "admin-id", "announcement-id")
	if err != nil {
		t.Fatalf("Unpublish returned error: %v", err)
	}
	if unpublished.Status != "unpublished" || unpublished.UnpublishedAt == nil || *unpublished.UnpublishedAt != "2026-05-16T12:00:00Z" {
		t.Fatalf("unpublished = %#v, want unpublished timestamp", unpublished)
	}
}

func TestAnnouncementAdminValidation(t *testing.T) {
	service := NewService(NewMemoryStore())

	_, err := service.Create(context.Background(), "admin-id", Request{Body: "Body"})
	assertHTTPError(t, err, http.StatusBadRequest, "Title is required")

	_, err = service.Create(context.Background(), "admin-id", Request{Title: "Title", Body: "Body", Placements: []string{"profile"}})
	assertHTTPError(t, err, http.StatusBadRequest, "Unsupported announcement placement")

	startsAt := time.Date(2026, 5, 16, 12, 0, 0, 0, time.UTC)
	expiresAt := startsAt
	_, err = service.Create(context.Background(), "admin-id", Request{Title: "Title", Body: "Body", StartsAt: &startsAt, ExpiresAt: &expiresAt})
	assertHTTPError(t, err, http.StatusBadRequest, "Expiration must be after start time")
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
