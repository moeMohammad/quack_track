package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quacktrack/backend/internal/reviews"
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

	listResponse := serve(server, httptest.NewRequest(http.MethodGet, "/api/media/movie/101/reviews?target=media&sort=recent&page=0&size=20", nil))
	if listResponse.Code != http.StatusOK || !strings.Contains(listResponse.Body.String(), `"totalElements":1`) {
		t.Fatalf("list status=%d body=%s, want review page", listResponse.Code, listResponse.Body.String())
	}
	if reviewApp.mediaType != "movie" || reviewApp.tmdbID != 101 || reviewApp.sort != "recent" {
		t.Fatalf("list args media=%q tmdb=%d sort=%q", reviewApp.mediaType, reviewApp.tmdbID, reviewApp.sort)
	}

	serve(server, httptest.NewRequest(http.MethodGet, "/api/media/movie/101/reviews?mine=true", nil))
	if reviewApp.ownReviewUserID != "" {
		t.Fatalf("signed-out mine=true asked for the own review of %q", reviewApp.ownReviewUserID)
	}
	ownResponse := serve(server, signedIn(http.MethodGet, "/api/media/movie/101/reviews?mine=true", ""))
	if ownResponse.Code != http.StatusOK || reviewApp.ownReviewUserID != "viewer-id" {
		t.Fatalf("own review status=%d user=%q", ownResponse.Code, reviewApp.ownReviewUserID)
	}

	upsertResponse := serve(server, signedIn(http.MethodPut, "/api/media/movie/101/reviews", `{"body":"Great pacing.","sentiment":"good"}`))
	if upsertResponse.Code != http.StatusOK || reviewApp.upsertBody != "Great pacing." || reviewApp.userID != "viewer-id" {
		t.Fatalf("upsert status=%d bodyArg=%q user=%q response=%s", upsertResponse.Code, reviewApp.upsertBody, reviewApp.userID, upsertResponse.Body.String())
	}

	getResponse := serve(server, httptest.NewRequest(http.MethodGet, "/api/reviews/review-id", nil))
	if getResponse.Code != http.StatusOK || !strings.Contains(getResponse.Body.String(), `"id":"review-id"`) {
		t.Fatalf("get status=%d body=%s, want review", getResponse.Code, getResponse.Body.String())
	}

	voteResponse := serve(server, signedIn(http.MethodPut, "/api/reviews/review-id/vote", `{"vote":"upvote"}`))
	if voteResponse.Code != http.StatusOK || reviewApp.vote != "upvote" {
		t.Fatalf("vote status=%d vote=%q body=%s", voteResponse.Code, reviewApp.vote, voteResponse.Body.String())
	}

	clearResponse := serve(server, signedIn(http.MethodDelete, "/api/reviews/review-id/vote", ""))
	if clearResponse.Code != http.StatusNoContent || reviewApp.clearedReviewID != "review-id" {
		t.Fatalf("clear status=%d cleared=%q", clearResponse.Code, reviewApp.clearedReviewID)
	}
}

func TestUserReviewRouteResolvesProfileUser(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "profile-id", Email: "duck@example.com", Username: "mohammad", Role: "user"}}
	reviewApp := &fakeReviews{page: reviews.PagedResponse[reviews.ReviewResponse]{Content: []reviews.ReviewResponse{}, Page: 0, Size: 20, Last: true}}
	server := NewServer(ServerConfig{App: app, Reviews: reviewApp})

	response := serve(server, httptest.NewRequest(http.MethodGet, "/api/users/mohammad/reviews?page=0&size=20", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want OK", response.Code, response.Body.String())
	}
	if reviewApp.author.ID != "profile-id" || reviewApp.author.Username != "mohammad" || app.publicUsername != "mohammad" {
		t.Fatalf("author review=%#v app=%q", reviewApp.author, app.publicUsername)
	}
}

type fakeReviews struct {
	page            reviews.PagedResponse[reviews.ReviewResponse]
	review          reviews.ReviewResponse
	userID          string
	ownReviewUserID string
	mediaType       string
	tmdbID          int64
	sort            string
	upsertBody      string
	vote            string
	clearedReviewID string
	author          reviews.User
}

func (f *fakeReviews) ListReviews(_ context.Context, viewerID *string, mediaType string, tmdbID int64, variant string, targetType string, seasonNumber *int, episodeNumber *int, sort string, page int, size int) (reviews.PagedResponse[reviews.ReviewResponse], error) {
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.sort = sort
	return f.page, nil
}

func (f *fakeReviews) ListOwnReview(_ context.Context, userID string, mediaType string, tmdbID int64, variant string, targetType string, seasonNumber *int, episodeNumber *int) (reviews.PagedResponse[reviews.ReviewResponse], error) {
	f.ownReviewUserID = userID
	return f.page, nil
}

func (f *fakeReviews) UpsertReview(_ context.Context, userID string, mediaType string, tmdbID int64, variant string, targetType string, seasonNumber *int, episodeNumber *int, request reviews.CreateReviewRequest) (reviews.ReviewResponse, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.upsertBody = request.Body
	return f.review, nil
}

func (f *fakeReviews) GetReview(_ context.Context, viewerID *string, reviewID string) (reviews.ReviewResponse, error) {
	return f.review, nil
}

func (f *fakeReviews) VoteReview(_ context.Context, userID string, reviewID string, vote string) (reviews.ReviewResponse, error) {
	f.userID = userID
	f.vote = vote
	return f.review, nil
}

func (f *fakeReviews) ClearVote(_ context.Context, userID string, reviewID string) error {
	f.userID = userID
	f.clearedReviewID = reviewID
	return nil
}

func (f *fakeReviews) ListUserReviewsForAuthor(_ context.Context, viewerID *string, author reviews.User, page int, size int) (reviews.PagedResponse[reviews.ReviewResponse], error) {
	f.author = author
	return f.page, nil
}
