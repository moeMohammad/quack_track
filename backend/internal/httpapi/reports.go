package httpapi

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/reports"
)

type ReportApp interface {
	Report(context.Context, string, reports.CreateReportRequest) error
}

func (s *Server) handleReportCreate(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request reports.CreateReportRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	writeNoContent(w, s.config.Reports.Report(r.Context(), user.ID, request))
}
