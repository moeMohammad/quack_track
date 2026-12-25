package httpapi

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/feed"
	"quacktrack/backend/internal/moderation"
)

type FeedApp interface {
	ListFeed(context.Context, *string, string, int, int, string) (feed.PagedResponse[feed.FeedItemResponse], error)
	CreatePost(context.Context, string, feed.CreatePostRequest) (feed.FeedItemResponse, error)
	GetPost(context.Context, *string, string) (feed.FeedItemResponse, error)
	LikePost(context.Context, string, string) (feed.FeedItemResponse, error)
	UnlikePost(context.Context, string, string) (feed.FeedItemResponse, error)
	ListComments(context.Context, string, int, int, string) (feed.PagedResponse[feed.PostCommentResponse], error)
	CreateComment(context.Context, string, string, feed.CreateCommentRequest) (feed.PostCommentResponse, error)
}

func (s *Server) handleFeedList(w http.ResponseWriter, r *http.Request) {
	// An empty types value means every filter is off; leaving it out means all.
	types := "all"
	if query := r.URL.Query(); query.Has("types") {
		types = query.Get("types")
	}
	response, err := s.config.Feed.ListFeed(
		r.Context(),
		s.viewerIDOrNil(r),
		queryString(r, "scope", "following"),
		queryInt(r, "page", 0),
		queryInt(r, "size", 20),
		types,
	)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleFeedCreatePost(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request feed.CreatePostRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.config.Feed.CreatePost(r.Context(), user.ID, request)
	writeResult(w, http.StatusCreated, response, err)
}

func (s *Server) handlePostGet(w http.ResponseWriter, r *http.Request) {
	response, err := s.config.Feed.GetPost(r.Context(), s.viewerIDOrNil(r), r.PathValue("postID"))
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handlePostDelete(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request moderation.ActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	writeNoContent(w, s.config.Moderation.DeletePost(r.Context(), user.ID, user.Role, r.PathValue("postID"), request))
}

func (s *Server) handlePostLike(w http.ResponseWriter, r *http.Request, user AuthUser) {
	response, err := s.config.Feed.LikePost(r.Context(), user.ID, r.PathValue("postID"))
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handlePostUnlike(w http.ResponseWriter, r *http.Request, user AuthUser) {
	response, err := s.config.Feed.UnlikePost(r.Context(), user.ID, r.PathValue("postID"))
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handlePostComments(w http.ResponseWriter, r *http.Request) {
	response, err := s.config.Feed.ListComments(
		r.Context(),
		r.PathValue("postID"),
		queryInt(r, "page", 0),
		queryInt(r, "size", 20),
		queryString(r, "sort", "oldest"),
	)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handlePostCreateComment(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request feed.CreateCommentRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.config.Feed.CreateComment(r.Context(), user.ID, r.PathValue("postID"), request)
	writeResult(w, http.StatusCreated, response, err)
}
