package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quacktrack/backend-go/internal/reviews"
)

func TestReviewRoutesDelegateAndEncodeResponses(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "viewer-id", Email: "duck@example.com", Username: "viewer", Role: "user"}}
	reviewApp := &fakeReviews{
		page: reviews.PagedResponse[reviews.ReviewResponse]{
			Content: []reviews.ReviewResponse{{
				ID:         "review-id",
				Author:     reviews.ActorSummary{ID: "author-id", Username: "author", Role: "user"},
				Media:      reviews.MediaSummary{MediaType: "movie", TMDBID: 101, Title: "The Quiet Hour", MediaVariant: "main"},
				TargetType: "media",
				Body:       "Great pacing.",
				Visibility: "public",
			}},
			Page:          0,
			Size:          20,
			TotalElements: 1,
			TotalPages:    1,
			Last:          true,
		},
		review: reviews.ReviewResponse{
			ID:         "review-id",
			Author:     reviews.ActorSummary{ID: "author-id", Username: "author", Role: "user"},
			Media:      reviews.MediaSummary{MediaType: "movie", TMDBID: 101, Title: "The Quiet Hour", MediaVariant: "main"},
			TargetType: "media",
			Body:       "Great pacing.",
			Visibility: "public",
		},
	}
	server := NewServer(ServerConfig{App: app, Reviews: reviewApp, SessionCookieName: "qt_session"})

	list := httptest.NewRequest(http.MethodGet, "/api/media/movie/101/reviews?target=media&sort=recent&page=0&size=20", nil)
	listResponse := httptest.NewRecorder()
	server.ServeHTTP(listResponse, list)
	if listResponse.Code != http.StatusOK || !strings.Contains(listResponse.Body.String(), `"totalElements":1`) {
		t.Fatalf("list status=%d body=%s, want review page", listResponse.Code, listResponse.Body.String())
	}
	if reviewApp.mediaType != "movie" || reviewApp.tmdbID != 101 || reviewApp.sort != "recent" {
		t.Fatalf("list args media=%q tmdb=%d sort=%q", reviewApp.mediaType, reviewApp.tmdbID, reviewApp.sort)
	}

	upsert := httptest.NewRequest(http.MethodPut, "/api/media/movie/101/reviews", strings.NewReader(`{"body":"Great pacing.","sentiment":"good"}`))
	upsert.AddCookie(&http.Cookie{Name: "qt_session", Value: "session-token"})
	upsertResponse := httptest.NewRecorder()
	server.ServeHTTP(upsertResponse, upsert)
	if upsertResponse.Code != http.StatusOK || reviewApp.upsertBody != "Great pacing." || reviewApp.userID != "viewer-id" {
		t.Fatalf("upsert status=%d bodyArg=%q user=%q response=%s", upsertResponse.Code, reviewApp.upsertBody, reviewApp.userID, upsertResponse.Body.String())
	}

	get := httptest.NewRequest(http.MethodGet, "/api/reviews/review-id", nil)
	getResponse := httptest.NewRecorder()
	server.ServeHTTP(getResponse, get)
	if getResponse.Code != http.StatusOK || !strings.Contains(getResponse.Body.String(), `"id":"review-id"`) {
		t.Fatalf("get status=%d body=%s, want review", getResponse.Code, getResponse.Body.String())
	}

	vote := httptest.NewRequest(http.MethodPut, "/api/reviews/review-id/vote", strings.NewReader(`{"vote":"upvote"}`))
	vote.AddCookie(&http.Cookie{Name: "qt_session", Value: "session-token"})
	voteResponse := httptest.NewRecorder()
	server.ServeHTTP(voteResponse, vote)
	if voteResponse.Code != http.StatusOK || reviewApp.vote != "upvote" {
		t.Fatalf("vote status=%d vote=%q body=%s", voteResponse.Code, reviewApp.vote, voteResponse.Body.String())
	}

	clear := httptest.NewRequest(http.MethodDelete, "/api/reviews/review-id/vote", nil)
	clear.AddCookie(&http.Cookie{Name: "qt_session", Value: "session-token"})
	clearResponse := httptest.NewRecorder()
	server.ServeHTTP(clearResponse, clear)
	if clearResponse.Code != http.StatusNoContent || reviewApp.clearedReviewID != "review-id" {
		t.Fatalf("clear status=%d cleared=%q", clearResponse.Code, reviewApp.clearedReviewID)
	}
}

func TestUserReviewRouteResolvesProfileUser(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "profile-id", Email: "duck@example.com", Username: "mohammad", Role: "user"}}
	reviewApp := &fakeReviews{page: reviews.PagedResponse[reviews.ReviewResponse]{Content: []reviews.ReviewResponse{}, Page: 0, Size: 20, Last: true}}
	server := NewServer(ServerConfig{App: app, Reviews: reviewApp})

	request := httptest.NewRequest(http.MethodGet, "/api/users/mohammad/reviews?page=0&size=20", nil)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want OK", response.Code, response.Body.String())
	}
	if reviewApp.username != "mohammad" || app.publicUsername != "mohammad" {
		t.Fatalf("username args review=%q app=%q", reviewApp.username, app.publicUsername)
	}
}

type fakeReviews struct {
	page            reviews.PagedResponse[reviews.ReviewResponse]
	review          reviews.ReviewResponse
	userID          string
	mediaType       string
	tmdbID          int64
	targetType      string
	sort            string
	upsertBody      string
	reviewID        string
	vote            string
	clearedReviewID string
	username        string
}

func (f *fakeReviews) ListReviews(_ context.Context, viewerID *string, mediaType string, tmdbID int64, variant string, targetType string, seasonNumber *int, episodeNumber *int, sort string, page int, size int) (reviews.PagedResponse[reviews.ReviewResponse], error) {
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.targetType = targetType
	f.sort = sort
	return f.page, nil
}

func (f *fakeReviews) UpsertReview(_ context.Context, userID string, mediaType string, tmdbID int64, variant string, targetType string, seasonNumber *int, episodeNumber *int, request reviews.CreateReviewRequest) (reviews.ReviewResponse, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.targetType = targetType
	f.upsertBody = request.Body
	return f.review, nil
}

func (f *fakeReviews) GetReview(_ context.Context, viewerID *string, reviewID string) (reviews.ReviewResponse, error) {
	f.reviewID = reviewID
	return f.review, nil
}

func (f *fakeReviews) VoteReview(_ context.Context, userID string, reviewID string, vote string) (reviews.ReviewResponse, error) {
	f.userID = userID
	f.reviewID = reviewID
	f.vote = vote
	return f.review, nil
}

func (f *fakeReviews) ClearVote(_ context.Context, userID string, reviewID string) error {
	f.userID = userID
	f.clearedReviewID = reviewID
	return nil
}

func (f *fakeReviews) ListUserReviews(_ context.Context, viewerID *string, username string, page int, size int) (reviews.PagedResponse[reviews.ReviewResponse], error) {
	f.username = username
	return f.page, nil
}
