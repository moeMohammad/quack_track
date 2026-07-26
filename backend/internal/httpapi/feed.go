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
	response, err := s.requireFeed().ListFeed(
		r.Context(),
		s.viewerIDOrNil(r),
		queryString(r, "scope", "following"),
		queryInt(r, "page", 0),
		queryInt(r, "size", 20),
		r.URL.Query().Get("types"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleFeedCreatePost(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request feed.CreatePostRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireFeed().CreatePost(r.Context(), user.ID, request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, response)
}

func (s *Server) handlePostGet(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireFeed().GetPost(r.Context(), s.viewerIDOrNil(r), r.PathValue("postID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handlePostDelete(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request moderation.ActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireModeration().DeletePost(r.Context(), user.ID, user.Role, r.PathValue("postID"), request); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handlePostLike(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireFeed().LikePost(r.Context(), user.ID, r.PathValue("postID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handlePostUnlike(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireFeed().UnlikePost(r.Context(), user.ID, r.PathValue("postID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handlePostComments(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireFeed().ListComments(
		r.Context(),
		r.PathValue("postID"),
		queryInt(r, "page", 0),
		queryInt(r, "size", 20),
		queryString(r, "sort", "oldest"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handlePostCreateComment(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request feed.CreateCommentRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireFeed().CreateComment(r.Context(), user.ID, r.PathValue("postID"), request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, response)
}
