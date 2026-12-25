package httpapi

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/recommendations"
)

type RecommendationApp interface {
	Browse(context.Context, string) (recommendations.BrowseResponse, error)
	RecordEvent(context.Context, string, recommendations.RecommendationEventRequest) error
	RecordEventsBatch(context.Context, string, []recommendations.RecommendationEventRequest) error
}

func (s *Server) handleRecommendationBrowse(w http.ResponseWriter, r *http.Request, user AuthUser) {
	response, err := s.config.Recommendations.Browse(r.Context(), user.ID)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleRecommendationEvent(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request recommendations.RecommendationEventRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	writeNoContent(w, s.config.Recommendations.RecordEvent(r.Context(), user.ID, request))
}

func (s *Server) handleRecommendationEventBatch(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var payload struct {
		Events []recommendations.RecommendationEventRequest `json:"events"`
	}
	if !decodeJSON(w, r, &payload) {
		return
	}
	writeNoContent(w, s.config.Recommendations.RecordEventsBatch(r.Context(), user.ID, payload.Events))
}
