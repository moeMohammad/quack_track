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
	AuditLog(context.Context, string, string, string, int, int) (admin.PagedResponse[admin.AuditLogResponse], error)
	RefreshRecommendationNeighbors(context.Context, string, string) (admin.RecommendationNeighborsRefreshResponse, error)
}

func (s *Server) handleAdminStats(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdminUser(w, r); !ok {
		return
	}
	response, err := s.requireAdmin().Stats(r.Context(), r.URL.Query().Get("period"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAdminRefreshRecommendationNeighbors(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireAdmin().RefreshRecommendationNeighbors(r.Context(), user.ID, user.Role)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAdminReportGroupAction(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	var request admin.ReportGroupActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireAdmin().ActionReportGroup(r.Context(), user.ID, user.Role, request); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminUserLookup(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireAdmin().LookupUser(r.Context(), r.URL.Query().Get("identifier"), user.Role)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAdminWarnUser(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	var request admin.UserActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireAdmin().WarnUser(r.Context(), user.ID, user.Role, r.PathValue("userID"), request.Reason); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminSuspendUser(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	var request admin.UserActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireAdmin().SuspendUser(r.Context(), user.ID, user.Role, r.PathValue("userID"), request.Reason, request.SuspendedUntil); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminBanUser(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	var request admin.UserActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireAdmin().BanUser(r.Context(), user.ID, user.Role, r.PathValue("userID"), request.Reason); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminClearRestriction(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	var request admin.UserActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireAdmin().ClearRestriction(r.Context(), user.ID, user.Role, r.PathValue("userID"), request.Reason); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminAnonymizeAfterBan(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	var request admin.UserActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireAdmin().AnonymizeAfterBan(r.Context(), user.ID, user.Role, r.PathValue("userID"), request.Reason); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminChangeRole(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireOwnerUser(w, r)
	if !ok {
		return
	}
	var request admin.RoleChangeRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireAdmin().ChangeRole(r.Context(), user.ID, user.Role, r.PathValue("userID"), request.Role, request.Reason); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminReportGroups(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdminUser(w, r); !ok {
		return
	}
	response, err := s.requireAdmin().ReportGroups(
		r.Context(),
		r.URL.Query().Get("status"),
		r.URL.Query().Get("targetType"),
		queryInt(r, "page", 0),
		queryInt(r, "size", 20),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAdminAuditLog(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireAdmin().AuditLog(
		r.Context(),
		user.Role,
		r.URL.Query().Get("actionType"),
		r.URL.Query().Get("targetType"),
		queryInt(r, "page", 0),
		queryInt(r, "size", 25),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}
