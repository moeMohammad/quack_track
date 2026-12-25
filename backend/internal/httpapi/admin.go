package httpapi

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/admin"
	"quacktrack/backend/internal/moderation"
	"time"
)

type ModerationApp interface {
	DeletePost(context.Context, string, string, string, moderation.ActionRequest) error
	DeleteReview(context.Context, string, string, string, moderation.ActionRequest) error
}

type AdminApp interface {
	Stats(context.Context, string) (admin.StatsResponse, error)
	ActionReportGroup(context.Context, string, string, admin.ReportGroupActionRequest) error
	LookupUser(context.Context, string, string) (admin.UserDetailResponse, error)
	WarnUser(context.Context, string, string, string, string) error
	SuspendUser(context.Context, string, string, string, string, *time.Time) error
	BanUser(context.Context, string, string, string, string) error
	ClearRestriction(context.Context, string, string, string, string) error
	AnonymizeAfterBan(context.Context, string, string, string, string) error
	ChangeRole(context.Context, string, string, string, string, string) error
	ReportGroups(context.Context, string, string, int, int) (admin.PagedResponse[admin.ReportGroupResponse], error)
	AuditLog(context.Context, string, string, int, int) (admin.PagedResponse[admin.AuditLogResponse], error)
	RefreshRecommendationNeighbors(context.Context, string, string) (admin.RecommendationNeighborsRefreshResponse, error)
}

func (s *Server) handleAdminStats(w http.ResponseWriter, r *http.Request, _ AuthUser) {
	response, err := s.config.Admin.Stats(r.Context(), r.URL.Query().Get("period"))
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleAdminRefreshRecommendationNeighbors(w http.ResponseWriter, r *http.Request, user AuthUser) {
	response, err := s.config.Admin.RefreshRecommendationNeighbors(r.Context(), user.ID, user.Role)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleAdminReportGroupAction(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request admin.ReportGroupActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	writeNoContent(w, s.config.Admin.ActionReportGroup(r.Context(), user.ID, user.Role, request))
}

func (s *Server) handleAdminUserLookup(w http.ResponseWriter, r *http.Request, user AuthUser) {
	response, err := s.config.Admin.LookupUser(r.Context(), r.URL.Query().Get("identifier"), user.Role)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleAdminUserAction(action func(AdminApp, context.Context, string, string, string, string) error) func(http.ResponseWriter, *http.Request, AuthUser) {
	return func(w http.ResponseWriter, r *http.Request, user AuthUser) {
		var request admin.UserActionRequest
		if !decodeJSON(w, r, &request) {
			return
		}
		writeNoContent(w, action(s.config.Admin, r.Context(), user.ID, user.Role, r.PathValue("userID"), request.Reason))
	}
}

func (s *Server) handleAdminSuspendUser(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request admin.UserActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	writeNoContent(w, s.config.Admin.SuspendUser(r.Context(), user.ID, user.Role, r.PathValue("userID"), request.Reason, request.SuspendedUntil))
}

func (s *Server) handleAdminChangeRole(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request admin.RoleChangeRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	writeNoContent(w, s.config.Admin.ChangeRole(r.Context(), user.ID, user.Role, r.PathValue("userID"), request.Role, request.Reason))
}

func (s *Server) handleAdminReportGroups(w http.ResponseWriter, r *http.Request, _ AuthUser) {
	response, err := s.config.Admin.ReportGroups(
		r.Context(),
		r.URL.Query().Get("status"),
		r.URL.Query().Get("targetType"),
		queryInt(r, "page", 0),
		queryInt(r, "size", 20),
	)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleAdminAuditLog(w http.ResponseWriter, r *http.Request, _ AuthUser) {
	response, err := s.config.Admin.AuditLog(
		r.Context(),
		r.URL.Query().Get("actionType"),
		r.URL.Query().Get("targetType"),
		queryInt(r, "page", 0),
		queryInt(r, "size", 25),
	)
	writeResult(w, http.StatusOK, response, err)
}
