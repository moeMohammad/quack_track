package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUserSearchProfileAndFollowLists(t *testing.T) {
	profile := UserProfileResponse{
		ID:             "target-id",
		Username:       "duckfan",
		Role:           "owner",
		Bio:            "pond critic",
		EmailVerified:  true,
		FollowersCount: 3,
		FollowingCount: 2,
		Visibility:     "public",
	}
	app := &fakeApp{
		authUser: AuthUser{ID: "viewer-id", Username: "viewer", Role: "user"},
		searchResults: []UserSummaryResponse{{
			ID:       "target-id",
			Username: "duckfan",
			Role:     "owner",
		}},
		profile:   profile,
		following: []UserSummaryResponse{{ID: "followed-id", Username: "followed", Role: "user"}},
		followers: []UserSummaryResponse{{ID: "follower-id", Username: "follower", Role: "user"}},
	}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app})

	search := httptest.NewRecorder()
	server.ServeHTTP(search, httptest.NewRequest(http.MethodGet, "/api/users?q=duck", nil))
	if search.Code != http.StatusOK || !strings.Contains(search.Body.String(), `"username":"duckfan"`) {
		t.Fatalf("search status=%d body=%s, want user summary", search.Code, search.Body.String())
	}
	if app.searchQuery != "duck" {
		t.Fatalf("searchQuery = %q, want duck", app.searchQuery)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/users/duckfan", nil)
	request.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"followersCount":3`) || !strings.Contains(response.Body.String(), `"visibility":"public"`) {
		t.Fatalf("profile status=%d body=%s, want profile response", response.Code, response.Body.String())
	}
	if app.profileUsername != "duckfan" || app.profileViewerID == nil || *app.profileViewerID != "viewer-id" {
		t.Fatalf("profile args username=%q viewer=%#v, want duckfan/viewer-id", app.profileUsername, app.profileViewerID)
	}

	following := httptest.NewRecorder()
	server.ServeHTTP(following, httptest.NewRequest(http.MethodGet, "/api/users/duckfan/following", nil))
	if following.Code != http.StatusOK || !strings.Contains(following.Body.String(), `"username":"followed"`) {
		t.Fatalf("following status=%d body=%s, want following list", following.Code, following.Body.String())
	}

	followers := httptest.NewRecorder()
	server.ServeHTTP(followers, httptest.NewRequest(http.MethodGet, "/api/users/duckfan/followers", nil))
	if followers.Code != http.StatusOK || !strings.Contains(followers.Body.String(), `"username":"follower"`) {
		t.Fatalf("followers status=%d body=%s, want followers list", followers.Code, followers.Body.String())
	}
}

func TestFollowAndUnfollowRoutesUseAuthenticatedViewer(t *testing.T) {
	app := &fakeApp{
		authUser: AuthUser{ID: "viewer-id", Username: "viewer", Role: "user"},
		profile:  UserProfileResponse{ID: "target-id", Username: "duckfan", Role: "user", IsFollowing: true, Visibility: "public"},
	}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app})

	follow := httptest.NewRequest(http.MethodPost, "/api/users/duckfan/follow", nil)
	follow.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	followResponse := httptest.NewRecorder()
	server.ServeHTTP(followResponse, follow)
	if followResponse.Code != http.StatusOK || !strings.Contains(followResponse.Body.String(), `"isFollowing":true`) {
		t.Fatalf("follow status=%d body=%s, want profile response", followResponse.Code, followResponse.Body.String())
	}
	if app.followUsername != "duckfan" || app.followViewerID != "viewer-id" {
		t.Fatalf("follow args username=%q viewer=%q, want duckfan/viewer-id", app.followUsername, app.followViewerID)
	}

	unfollow := httptest.NewRequest(http.MethodDelete, "/api/users/duckfan/follow", nil)
	unfollow.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	unfollowResponse := httptest.NewRecorder()
	server.ServeHTTP(unfollowResponse, unfollow)
	if unfollowResponse.Code != http.StatusOK {
		t.Fatalf("unfollow status=%d body=%s, want OK profile response", unfollowResponse.Code, unfollowResponse.Body.String())
	}
	if app.unfollowUsername != "duckfan" || app.unfollowViewerID != "viewer-id" {
		t.Fatalf("unfollow args username=%q viewer=%q, want duckfan/viewer-id", app.unfollowUsername, app.unfollowViewerID)
	}
}
