package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quacktrack/backend-go/internal/feed"
)

func TestFeedAndPostRoutes(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "viewer-id", Username: "viewer", Role: "user"}}
	feedApp := &fakeFeed{
		feedPage: feed.PagedResponse[feed.FeedItemResponse]{
			Content: []feed.FeedItemResponse{{
				ID:           "post-id",
				FeedItemType: "post",
				Actor:        feed.ActorSummaryResponse{ID: "author-id", Username: "author", Role: "user"},
				Body:         pointer("hello"),
				CreatedAt:    "2026-05-16T08:00:00Z",
			}},
			Page:          2,
			Size:          1,
			TotalElements: 1,
			TotalPages:    3,
		},
		post: feed.FeedItemResponse{
			ID:           "post-id",
			FeedItemType: "post",
			Actor:        feed.ActorSummaryResponse{ID: "viewer-id", Username: "viewer", Role: "user"},
			Body:         pointer("created post"),
			CreatedAt:    "2026-05-16T08:00:00Z",
		},
		commentPage: feed.PagedResponse[feed.PostCommentResponse]{
			Content: []feed.PostCommentResponse{{
				ID:        "comment-id",
				Author:    feed.ActorSummaryResponse{ID: "author-id", Username: "author", Role: "user"},
				Body:      "first",
				CreatedAt: "2026-05-16T08:01:00Z",
			}},
			Page:          1,
			Size:          10,
			TotalElements: 11,
			TotalPages:    2,
			Last:          true,
		},
		comment: feed.PostCommentResponse{
			ID:        "comment-id",
			Author:    feed.ActorSummaryResponse{ID: "viewer-id", Username: "viewer", Role: "user"},
			Body:      "created comment",
			CreatedAt: "2026-05-16T08:02:00Z",
		},
	}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Feed: feedApp})

	list := httptest.NewRequest(http.MethodGet, "/api/feed?scope=global&page=2&size=5&types=post,review", nil)
	list.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	listResponse := httptest.NewRecorder()
	server.ServeHTTP(listResponse, list)
	if listResponse.Code != http.StatusOK || !strings.Contains(listResponse.Body.String(), `"feedItemType":"post"`) {
		t.Fatalf("feed status=%d body=%s, want feed page", listResponse.Code, listResponse.Body.String())
	}
	if feedApp.feedViewerID == nil || *feedApp.feedViewerID != "viewer-id" || feedApp.feedScope != "global" || feedApp.feedPageNumber != 2 || feedApp.feedSize != 5 || feedApp.feedTypes != "post,review" {
		t.Fatalf("feed args viewer=%#v scope=%q page=%d size=%d types=%q", feedApp.feedViewerID, feedApp.feedScope, feedApp.feedPageNumber, feedApp.feedSize, feedApp.feedTypes)
	}

	create := httptest.NewRequest(http.MethodPost, "/api/feed", strings.NewReader(`{"body":"created post"}`))
	create.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	createResponse := httptest.NewRecorder()
	server.ServeHTTP(createResponse, create)
	if createResponse.Code != http.StatusCreated || feedApp.createUserID != "viewer-id" || feedApp.createRequest.Body != "created post" {
		t.Fatalf("create status=%d user=%q request=%#v", createResponse.Code, feedApp.createUserID, feedApp.createRequest)
	}

	getPost := httptest.NewRequest(http.MethodGet, "/api/posts/post-id", nil)
	getPostResponse := httptest.NewRecorder()
	server.ServeHTTP(getPostResponse, getPost)
	if getPostResponse.Code != http.StatusOK || feedApp.getPostID != "post-id" || feedApp.getViewerID != nil {
		t.Fatalf("get post status=%d post=%q viewer=%#v", getPostResponse.Code, feedApp.getPostID, feedApp.getViewerID)
	}

	like := httptest.NewRequest(http.MethodPut, "/api/posts/post-id/like", nil)
	like.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	likeResponse := httptest.NewRecorder()
	server.ServeHTTP(likeResponse, like)
	if likeResponse.Code != http.StatusOK || feedApp.likeUserID != "viewer-id" || feedApp.likePostID != "post-id" {
		t.Fatalf("like status=%d user=%q post=%q", likeResponse.Code, feedApp.likeUserID, feedApp.likePostID)
	}

	unlike := httptest.NewRequest(http.MethodDelete, "/api/posts/post-id/like", nil)
	unlike.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	unlikeResponse := httptest.NewRecorder()
	server.ServeHTTP(unlikeResponse, unlike)
	if unlikeResponse.Code != http.StatusOK || feedApp.unlikeUserID != "viewer-id" || feedApp.unlikePostID != "post-id" {
		t.Fatalf("unlike status=%d user=%q post=%q", unlikeResponse.Code, feedApp.unlikeUserID, feedApp.unlikePostID)
	}

	comments := httptest.NewRequest(http.MethodGet, "/api/posts/post-id/comments?page=1&size=10&sort=recent", nil)
	commentsResponse := httptest.NewRecorder()
	server.ServeHTTP(commentsResponse, comments)
	if commentsResponse.Code != http.StatusOK || feedApp.commentsPostID != "post-id" || feedApp.commentsPage != 1 || feedApp.commentsSize != 10 || feedApp.commentsSort != "recent" {
		t.Fatalf("comments status=%d args post=%q page=%d size=%d sort=%q", commentsResponse.Code, feedApp.commentsPostID, feedApp.commentsPage, feedApp.commentsSize, feedApp.commentsSort)
	}

	comment := httptest.NewRequest(http.MethodPost, "/api/posts/post-id/comments", strings.NewReader(`{"body":"created comment","parentCommentId":"parent-id"}`))
	comment.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	commentResponse := httptest.NewRecorder()
	server.ServeHTTP(commentResponse, comment)
	if commentResponse.Code != http.StatusCreated || feedApp.commentUserID != "viewer-id" || feedApp.commentPostID != "post-id" || feedApp.commentRequest.ParentCommentID == nil || *feedApp.commentRequest.ParentCommentID != "parent-id" {
		t.Fatalf("comment status=%d user=%q post=%q request=%#v", commentResponse.Code, feedApp.commentUserID, feedApp.commentPostID, feedApp.commentRequest)
	}
}

type fakeFeed struct {
	feedPage feed.PagedResponse[feed.FeedItemResponse]
	post     feed.FeedItemResponse

	commentPage feed.PagedResponse[feed.PostCommentResponse]
	comment     feed.PostCommentResponse

	feedViewerID   *string
	feedScope      string
	feedPageNumber int
	feedSize       int
	feedTypes      string

	createUserID  string
	createRequest feed.CreatePostRequest

	getViewerID *string
	getPostID   string

	likeUserID string
	likePostID string

	unlikeUserID string
	unlikePostID string

	commentsPostID string
	commentsPage   int
	commentsSize   int
	commentsSort   string

	commentUserID  string
	commentPostID  string
	commentRequest feed.CreateCommentRequest
}

func (f *fakeFeed) ListFeed(_ context.Context, viewerID *string, scope string, page int, size int, types string) (feed.PagedResponse[feed.FeedItemResponse], error) {
	f.feedViewerID = viewerID
	f.feedScope = scope
	f.feedPageNumber = page
	f.feedSize = size
	f.feedTypes = types
	return f.feedPage, nil
}

func (f *fakeFeed) CreatePost(_ context.Context, userID string, request feed.CreatePostRequest) (feed.FeedItemResponse, error) {
	f.createUserID = userID
	f.createRequest = request
	return f.post, nil
}

func (f *fakeFeed) GetPost(_ context.Context, viewerID *string, postID string) (feed.FeedItemResponse, error) {
	f.getViewerID = viewerID
	f.getPostID = postID
	return f.post, nil
}

func (f *fakeFeed) LikePost(_ context.Context, userID string, postID string) (feed.FeedItemResponse, error) {
	f.likeUserID = userID
	f.likePostID = postID
	return f.post, nil
}

func (f *fakeFeed) UnlikePost(_ context.Context, userID string, postID string) (feed.FeedItemResponse, error) {
	f.unlikeUserID = userID
	f.unlikePostID = postID
	return f.post, nil
}

func (f *fakeFeed) ListComments(_ context.Context, postID string, page int, size int, sort string) (feed.PagedResponse[feed.PostCommentResponse], error) {
	f.commentsPostID = postID
	f.commentsPage = page
	f.commentsSize = size
	f.commentsSort = sort
	return f.commentPage, nil
}

func (f *fakeFeed) CreateComment(_ context.Context, userID string, postID string, request feed.CreateCommentRequest) (feed.PostCommentResponse, error) {
	f.commentUserID = userID
	f.commentPostID = postID
	f.commentRequest = request
	return f.comment, nil
}
