package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quacktrack/backend/internal/recommendations"
)

func TestRecommendationRoutesRequireAuthentication(t *testing.T) {
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: &fakeApp{}, Recommendations: &fakeRecommendations{}})

	browseResponse := serve(server, httptest.NewRequest(http.MethodGet, "/api/recommendations/browse", nil))
	if browseResponse.Code != http.StatusUnauthorized {
		t.Fatalf("browse status=%d body=%s, want unauthorized", browseResponse.Code, browseResponse.Body.String())
	}

	eventResponse := serve(server, httptest.NewRequest(http.MethodPost, "/api/recommendations/events", strings.NewReader(`{"eventType":"open","mediaType":"movie","tmdbId":101}`)))
	if eventResponse.Code != http.StatusUnauthorized {
		t.Fatalf("event status=%d body=%s, want unauthorized", eventResponse.Code, eventResponse.Body.String())
	}
}

func TestRecommendationBrowseRouteUsesAuthenticatedUser(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "user-id", Username: "duck", Role: "user"}}
	recommendationsApp := &fakeRecommendations{
		browse: recommendations.BrowseResponse{
			GeneratedAt: "2026-05-02T12:00:00Z",
			RecommendedForYou: []recommendations.RecommendationItem{{
				ID:         101,
				MediaType:  "movie",
				Title:      "New Drama",
				GenreNames: []string{"Drama"},
				Reason:     "Because you like Drama",
			}},
			PeopleYouFollowWatched: []recommendations.RecommendationItem{},
		},
	}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Recommendations: recommendationsApp})

	response := serve(server, signedIn(http.MethodGet, "/api/recommendations/browse", ""))

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"title":"New Drama"`) {
		t.Fatalf("status=%d body=%s, want recommendation response", response.Code, response.Body.String())
	}
	if recommendationsApp.browseUserID != "user-id" {
		t.Fatalf("browse user = %q, want user-id", recommendationsApp.browseUserID)
	}
}

func TestRecommendationEventRouteDelegatesRequest(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "user-id", Username: "duck", Role: "user"}}
	recommendationsApp := &fakeRecommendations{}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Recommendations: recommendationsApp, CSRFEnabled: false})

	response := serve(server, signedIn(http.MethodPost, "/api/recommendations/events", `{"eventType":"open","mediaType":"movie","tmdbId":101,"section":"personal","rank":1,"reasonCode":"because_genre","requestId":"11111111-1111-1111-1111-111111111111"}`))

	if response.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s, want no content", response.Code, response.Body.String())
	}
	if recommendationsApp.eventUserID != "user-id" || recommendationsApp.event.EventType != "open" || recommendationsApp.event.TMDBID == nil || *recommendationsApp.event.TMDBID != 101 || recommendationsApp.event.Rank == nil || *recommendationsApp.event.Rank != 1 {
		t.Fatalf("event args user=%q request=%#v", recommendationsApp.eventUserID, recommendationsApp.event)
	}

	batchResponse := serve(server, signedIn(http.MethodPost, "/api/recommendations/events/batch", `{"events":[{"eventType":"open"},{"eventType":"dismiss"}]}`))

	if batchResponse.Code != http.StatusNoContent || recommendationsApp.batchUserID != "user-id" || len(recommendationsApp.batch) != 2 {
		t.Fatalf("batch status=%d user=%q events=%#v, want both events for user-id", batchResponse.Code, recommendationsApp.batchUserID, recommendationsApp.batch)
	}
}

type fakeRecommendations struct {
	browse       recommendations.BrowseResponse
	browseUserID string
	eventUserID  string
	event        recommendations.RecommendationEventRequest
	batchUserID  string
	batch        []recommendations.RecommendationEventRequest
}

func (f *fakeRecommendations) Browse(_ context.Context, userID string) (recommendations.BrowseResponse, error) {
	f.browseUserID = userID
	return f.browse, nil
}

func (f *fakeRecommendations) RecordEvent(_ context.Context, userID string, request recommendations.RecommendationEventRequest) error {
	f.eventUserID = userID
	f.event = request
	return nil
}

func (f *fakeRecommendations) RecordEventsBatch(_ context.Context, userID string, events []recommendations.RecommendationEventRequest) error {
	f.batchUserID = userID
	f.batch = events
	return nil
}
