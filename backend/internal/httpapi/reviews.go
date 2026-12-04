package httpapi

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/moderation"
	"quacktrack/backend/internal/reviews"
)

type ReviewApp interface {
	ListReviews(context.Context, *string, string, int64, string, string, *int, *int, string, int, int) (reviews.PagedResponse[reviews.ReviewResponse], error)
	UpsertReview(context.Context, string, string, int64, string, string, *int, *int, reviews.CreateReviewRequest) (reviews.ReviewResponse, error)
	GetReview(context.Context, *string, string) (reviews.ReviewResponse, error)
	VoteReview(context.Context, string, string, string) (reviews.ReviewResponse, error)
	ClearVote(context.Context, string, string) error
	ListUserReviews(context.Context, *string, string, int, int) (reviews.PagedResponse[reviews.ReviewResponse], error)
}

func (s *Server) handleReviewList(w http.ResponseWriter, r *http.Request) {
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireReviews().ListReviews(
		r.Context(),
		s.viewerIDOrNil(r),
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
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleReviewUpsert(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	var request reviews.CreateReviewRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireReviews().UpsertReview(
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
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleReviewGet(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireReviews().GetReview(r.Context(), s.viewerIDOrNil(r), r.PathValue("reviewID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleReviewDelete(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request moderation.ActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireModeration().DeleteReview(r.Context(), user.ID, user.Role, r.PathValue("reviewID"), request); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleReviewVote(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request reviews.ReviewVoteRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireReviews().VoteReview(r.Context(), user.ID, r.PathValue("reviewID"), request.Vote)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleReviewClearVote(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	if err := s.requireReviews().ClearVote(r.Context(), user.ID, r.PathValue("reviewID")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUserReviews(w http.ResponseWriter, r *http.Request) {
	user, ok := s.publicUser(w, r)
	if !ok {
		return
	}
	viewerID := s.viewerIDOrNil(r)
	page := queryInt(r, "page", 0)
	size := queryInt(r, "size", 20)
	reviewApp := s.requireReviews()
	var (
		response reviews.PagedResponse[reviews.ReviewResponse]
		err      error
	)
	if byAuthor, ok := reviewApp.(interface {
		ListUserReviewsForAuthor(context.Context, *string, reviews.User, int, int) (reviews.PagedResponse[reviews.ReviewResponse], error)
	}); ok {
		response, err = byAuthor.ListUserReviewsForAuthor(r.Context(), viewerID, reviews.User{
			ID:        user.ID,
			Username:  user.Username,
			AvatarURL: user.AvatarURL,
			Role:      user.Role,
			IsActive:  true,
		}, page, size)
	} else {
		response, err = reviewApp.ListUserReviews(r.Context(), viewerID, user.Username, page, size)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}
