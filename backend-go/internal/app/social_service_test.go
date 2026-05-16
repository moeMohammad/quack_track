package app

import (
	"context"
	"net/http"
	"testing"

	"quacktrack/backend-go/internal/httpapi"
)

func TestSearchUsersTrimsQueryRequiresTwoCharactersAndReturnsSummaries(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(ServiceConfig{}, store)
	store.mustSaveUser(t, User{ID: "duck-id", Email: "duck@example.com", Username: "Duck Fan", Role: "user", IsActive: true, AccountStatus: "active", AvatarURL: pointer("https://cdn.example.com/duck.webp")})
	store.mustSaveUser(t, User{ID: "goose-id", Email: "goose@example.com", Username: "Goose Fan", Role: "user", IsActive: true, AccountStatus: "active"})

	short, err := service.SearchUsers(context.Background(), " d ")
	if err != nil {
		t.Fatalf("SearchUsers short query returned error: %v", err)
	}
	if len(short) != 0 {
		t.Fatalf("short query results = %#v, want empty", short)
	}

	results, err := service.SearchUsers(context.Background(), "  duck  ")
	if err != nil {
		t.Fatalf("SearchUsers returned error: %v", err)
	}
	if len(results) != 1 || results[0].ID != "duck-id" || results[0].Username != "Duck Fan" || results[0].AvatarURL == nil || *results[0].AvatarURL != "https://cdn.example.com/duck.webp" {
		t.Fatalf("results = %#v, want Duck Fan summary", results)
	}
}

func TestProfileFollowUnfollowAndFollowerLists(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(ServiceConfig{}, store)
	store.mustSaveUser(t, User{ID: "viewer-id", Email: "viewer@example.com", Username: "Viewer", Role: "user", IsActive: true, AccountStatus: "active"})
	store.mustSaveUser(t, User{ID: "target-id", Email: "target@example.com", Username: "Target", Role: "moderator", Bio: "queue curator", IsActive: true, AccountStatus: "active"})

	profile, err := service.GetProfile(context.Background(), "Target", pointer("viewer-id"))
	if err != nil {
		t.Fatalf("GetProfile returned error: %v", err)
	}
	if profile.ID != "target-id" || profile.Role != "moderator" || profile.Bio != "queue curator" || profile.IsSelf || profile.IsFollowing {
		t.Fatalf("profile = %#v, want target profile not followed by viewer", profile)
	}

	followed, err := service.Follow(context.Background(), "Target", "viewer-id")
	if err != nil {
		t.Fatalf("Follow returned error: %v", err)
	}
	if !followed.IsFollowing || followed.FollowersCount != 1 || followed.FollowingCount != 0 {
		t.Fatalf("followed profile = %#v, want viewer following target with one follower", followed)
	}

	following, err := service.ListFollowing(context.Background(), "Viewer")
	if err != nil {
		t.Fatalf("ListFollowing returned error: %v", err)
	}
	if len(following) != 1 || following[0].ID != "target-id" {
		t.Fatalf("following = %#v, want target summary", following)
	}

	followers, err := service.ListFollowers(context.Background(), "Target")
	if err != nil {
		t.Fatalf("ListFollowers returned error: %v", err)
	}
	if len(followers) != 1 || followers[0].ID != "viewer-id" {
		t.Fatalf("followers = %#v, want viewer summary", followers)
	}

	unfollowed, err := service.Unfollow(context.Background(), "Target", "viewer-id")
	if err != nil {
		t.Fatalf("Unfollow returned error: %v", err)
	}
	if unfollowed.IsFollowing || unfollowed.FollowersCount != 0 {
		t.Fatalf("unfollowed profile = %#v, want no following state", unfollowed)
	}
}

func TestFollowRejectsSelfAndInactiveProfiles(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(ServiceConfig{}, store)
	store.mustSaveUser(t, User{ID: "viewer-id", Email: "viewer@example.com", Username: "Viewer", Role: "user", IsActive: true, AccountStatus: "active"})
	store.mustSaveUser(t, User{ID: "deleted-id", Email: "deleted@example.com", Username: "deleted_f35529fbf641", Role: "user", IsActive: false, AccountStatus: "active"})

	_, err := service.Follow(context.Background(), "Viewer", "viewer-id")
	assertHTTPError(t, err, http.StatusBadRequest, "You cannot follow yourself")

	_, err = service.GetProfile(context.Background(), "deleted_f35529fbf641", nil)
	assertHTTPError(t, err, http.StatusNotFound, "User not found")
}

func (s *MemoryStore) mustSaveUser(t *testing.T, user User) {
	t.Helper()
	if user.ProfileVisibility == "" {
		user.ProfileVisibility = "public"
	}
	if user.AccountStatus == "" {
		user.AccountStatus = "active"
	}
	_, err := s.CreateUser(context.Background(), user, "unused")
	if err != nil {
		t.Fatalf("CreateUser(%s) returned error: %v", user.Username, err)
	}
}

var _ = httpapi.UserSummaryResponse{}
