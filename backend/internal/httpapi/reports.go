package httpapi

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/reports"
)

type ReportApp interface {
	Report(context.Context, string, reports.CreateReportRequest) error
}

func (s *Server) handleReportCreate(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request reports.CreateReportRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireReports().Report(r.Context(), user.ID, request); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
