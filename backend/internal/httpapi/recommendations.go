package httpapi

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/recommendations"
)

type RecommendationApp interface {
	Browse(context.Context, string) (recommendations.BrowseResponse, error)
	RecordEvent(context.Context, string, recommendations.RecommendationEventRequest) error
}

func (s *Server) handleRecommendationBrowse(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireRecommendations().Browse(r.Context(), user.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleRecommendationEvent(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request recommendations.RecommendationEventRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireRecommendations().RecordEvent(r.Context(), user.ID, request); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRecommendationEventBatch(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var payload struct {
		Events []recommendations.RecommendationEventRequest `json:"events"`
	}
	if !decodeJSON(w, r, &payload) {
		return
	}
	app := s.requireRecommendations()
	if batchApp, ok := app.(interface {
		RecordEventsBatch(context.Context, string, []recommendations.RecommendationEventRequest) error
	}); ok {
		if err := batchApp.RecordEventsBatch(r.Context(), user.ID, payload.Events); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	for _, event := range payload.Events {
		if err := app.RecordEvent(r.Context(), user.ID, event); err != nil {
			writeError(w, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
