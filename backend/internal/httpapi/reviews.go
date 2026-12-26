package httpapi

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/moderation"
	"quacktrack/backend/internal/reviews"
)

type ReviewApp interface {
	ListReviews(context.Context, *string, string, int64, string, string, *int, *int, string, int, int) (reviews.PagedResponse[reviews.ReviewResponse], error)
	ListOwnReview(context.Context, string, string, int64, string, string, *int, *int) (reviews.PagedResponse[reviews.ReviewResponse], error)
	UpsertReview(context.Context, string, string, int64, string, string, *int, *int, reviews.CreateReviewRequest) (reviews.ReviewResponse, error)
	GetReview(context.Context, *string, string) (reviews.ReviewResponse, error)
	VoteReview(context.Context, string, string, string) (reviews.ReviewResponse, error)
	ClearVote(context.Context, string, string) error
	ListUserReviewsForAuthor(context.Context, *string, reviews.User, int, int) (reviews.PagedResponse[reviews.ReviewResponse], error)
}

func (s *Server) handleReviewList(w http.ResponseWriter, r *http.Request) {
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	viewerID := s.viewerIDOrNil(r)
	if viewerID != nil && r.URL.Query().Get("mine") == "true" {
		response, err := s.config.Reviews.ListOwnReview(
			r.Context(),
			*viewerID,
			r.PathValue("mediaType"),
			int64(tmdbID),
			queryString(r, "variant", "main"),
			queryString(r, "target", "media"),
			queryOptionalInt(r, "season"),
			queryOptionalInt(r, "episode"),
		)
		writeResult(w, http.StatusOK, response, err)
		return
	}
	response, err := s.config.Reviews.ListReviews(
		r.Context(),
		viewerID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		queryString(r, "variant", "main"),
		queryString(r, "target", "media"),
		queryOptionalInt(r, "season"),
		queryOptionalInt(r, "episode"),
		queryString(r, "sort", "top"),
		queryInt(r, "page", 0),
		queryInt(r, "size", 20),
	)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleReviewUpsert(w http.ResponseWriter, r *http.Request, user AuthUser) {
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	var request reviews.CreateReviewRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.config.Reviews.UpsertReview(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		queryString(r, "variant", "main"),
		queryString(r, "target", "media"),
		queryOptionalInt(r, "season"),
		queryOptionalInt(r, "episode"),
		request,
	)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleReviewGet(w http.ResponseWriter, r *http.Request) {
	response, err := s.config.Reviews.GetReview(r.Context(), s.viewerIDOrNil(r), r.PathValue("reviewID"))
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleReviewDelete(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request moderation.ActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	writeNoContent(w, s.config.Moderation.DeleteReview(r.Context(), user.ID, user.Role, r.PathValue("reviewID"), request))
}

func (s *Server) handleReviewVote(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request reviews.ReviewVoteRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.config.Reviews.VoteReview(r.Context(), user.ID, r.PathValue("reviewID"), request.Vote)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleReviewClearVote(w http.ResponseWriter, r *http.Request, user AuthUser) {
	writeNoContent(w, s.config.Reviews.ClearVote(r.Context(), user.ID, r.PathValue("reviewID")))
}

func (s *Server) handleUserReviews(w http.ResponseWriter, r *http.Request) {
	user, ok := s.publicUser(w, r)
	if !ok {
		return
	}
	response, err := s.config.Reviews.ListUserReviewsForAuthor(r.Context(), s.viewerIDOrNil(r), reviews.User{
		ID:        user.ID,
		Username:  user.Username,
		AvatarURL: user.AvatarURL,
		Role:      user.Role,
		IsCritic:  user.IsCritic,
		IsActive:  true,
	}, queryInt(r, "page", 0), queryInt(r, "size", 20))
	writeResult(w, http.StatusOK, response, err)
}
