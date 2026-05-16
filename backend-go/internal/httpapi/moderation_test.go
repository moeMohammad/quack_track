package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quacktrack/backend-go/internal/moderation"
)

func TestModerationDeleteRoutesUseAuthenticatedViewer(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "moderator-id", Username: "mod", Role: "moderator"}}
	moderationApp := &fakeModeration{}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Moderation: moderationApp})

	deletePost := httptest.NewRequest(http.MethodDelete, "/api/posts/post-id", strings.NewReader(`{"reason":"Harassment","warnUser":true}`))
	deletePost.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	postResponse := httptest.NewRecorder()
	server.ServeHTTP(postResponse, deletePost)
	if postResponse.Code != http.StatusNoContent {
		t.Fatalf("delete post status=%d body=%s, want no content", postResponse.Code, postResponse.Body.String())
	}
	if moderationApp.postActorID != "moderator-id" || moderationApp.postActorRole != "moderator" || moderationApp.postID != "post-id" || moderationApp.postRequest.Reason == nil || *moderationApp.postRequest.Reason != "Harassment" || moderationApp.postRequest.WarnUser == nil || !*moderationApp.postRequest.WarnUser {
		t.Fatalf("post args actor=%q role=%q post=%q request=%#v", moderationApp.postActorID, moderationApp.postActorRole, moderationApp.postID, moderationApp.postRequest)
	}

	deleteReview := httptest.NewRequest(http.MethodDelete, "/api/reviews/review-id", strings.NewReader(`{"reason":null,"warnUser":false}`))
	deleteReview.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	reviewResponse := httptest.NewRecorder()
	server.ServeHTTP(reviewResponse, deleteReview)
	if reviewResponse.Code != http.StatusNoContent {
		t.Fatalf("delete review status=%d body=%s, want no content", reviewResponse.Code, reviewResponse.Body.String())
	}
	if moderationApp.reviewActorID != "moderator-id" || moderationApp.reviewActorRole != "moderator" || moderationApp.reviewID != "review-id" || moderationApp.reviewRequest.Reason != nil || moderationApp.reviewRequest.WarnUser == nil || *moderationApp.reviewRequest.WarnUser {
		t.Fatalf("review args actor=%q role=%q review=%q request=%#v", moderationApp.reviewActorID, moderationApp.reviewActorRole, moderationApp.reviewID, moderationApp.reviewRequest)
	}
}

type fakeModeration struct {
	postActorID   string
	postActorRole string
	postID        string
	postRequest   moderation.ActionRequest

	reviewActorID   string
	reviewActorRole string
	reviewID        string
	reviewRequest   moderation.ActionRequest
}

func (f *fakeModeration) DeletePost(_ context.Context, actorID string, actorRole string, postID string, request moderation.ActionRequest) error {
	f.postActorID = actorID
	f.postActorRole = actorRole
	f.postID = postID
	f.postRequest = request
	return nil
}

func (f *fakeModeration) DeleteReview(_ context.Context, actorID string, actorRole string, reviewID string, request moderation.ActionRequest) error {
	f.reviewActorID = actorID
	f.reviewActorRole = actorRole
	f.reviewID = reviewID
	f.reviewRequest = request
	return nil
}
