package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"quacktrack/backend/internal/admin"
)

func TestAdminReportAndAuditRoutesRequireAdminRole(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "moderator-id", Username: "mod", Role: "moderator"}}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Admin: &fakeAdmin{}})

	for _, path := range []string{"/api/admin/stats", "/api/admin/report-groups", "/api/admin/audit-log"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
		response := httptest.NewRecorder()
		server.ServeHTTP(response, request)

		if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "Admin role is required") {
			t.Fatalf("%s status=%d body=%s, want admin role error", path, response.Code, response.Body.String())
		}
	}
}

func TestAdminStatsRoutePassesPeriod(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "admin-id", Username: "admin", Role: "admin"}}
	adminApp := &fakeAdmin{
		stats: admin.StatsResponse{
			Period: "30d",
			Counts: admin.MetricCounts{
				Users:       11,
				ActiveUsers: 9,
			},
			MostReviewedShows: []admin.TopMedia{{
				MediaType: "tv",
				TMDBID:    202,
				Title:     "Northwind",
				Count:     8,
			}},
		},
	}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Admin: adminApp})

	request := httptest.NewRequest(http.MethodGet, "/api/admin/stats?period=30d", nil)
	request.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"period":"30d"`) || !strings.Contains(response.Body.String(), `"users":11`) {
		t.Fatalf("status=%d body=%s, want stats response", response.Code, response.Body.String())
	}
	if adminApp.statsPeriod != "30d" {
		t.Fatalf("period arg = %q, want 30d", adminApp.statsPeriod)
	}
}

func TestAdminRefreshRecommendationNeighborsRoute(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "admin-id", Username: "admin", Role: "admin"}}
	adminApp := &fakeAdmin{
		neighborsRefresh: admin.RecommendationNeighborsRefreshResponse{
			NeighborCount: 42,
			RefreshedAt:   "2026-07-13T08:00:00Z",
		},
	}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Admin: adminApp})

	request := httptest.NewRequest(http.MethodPost, "/api/admin/recommendations/refresh-neighbors", nil)
	request.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"neighborCount":42`) {
		t.Fatalf("status=%d body=%s, want refresh response", response.Code, response.Body.String())
	}
	if adminApp.neighborsActorID != "admin-id" || adminApp.neighborsActorRole != "admin" {
		t.Fatalf("refresh args actor=%q role=%q", adminApp.neighborsActorID, adminApp.neighborsActorRole)
	}
}

func TestAdminRefreshRecommendationNeighborsRouteRequiresAdminRole(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "moderator-id", Username: "mod", Role: "moderator"}}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Admin: &fakeAdmin{}})

	request := httptest.NewRequest(http.MethodPost, "/api/admin/recommendations/refresh-neighbors", nil)
	request.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "Admin role is required") {
		t.Fatalf("status=%d body=%s, want admin role error", response.Code, response.Body.String())
	}
}

func TestAdminReportGroupActionRoutePassesActorAndRequest(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "admin-id", Username: "admin", Role: "admin"}}
	adminApp := &fakeAdmin{}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Admin: adminApp})

	request := httptest.NewRequest(http.MethodPost, "/api/admin/report-groups/action", strings.NewReader(`{"targetType":"post","targetId":"post-id","action":"dismiss","reason":"resolved"}`))
	request.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s, want no content", response.Code, response.Body.String())
	}
	if adminApp.actionActorID != "admin-id" || adminApp.actionActorRole != "admin" || adminApp.reportAction.TargetType != "post" || adminApp.reportAction.TargetID != "post-id" || adminApp.reportAction.Action != "dismiss" {
		t.Fatalf("action args actor=%q role=%q request=%#v", adminApp.actionActorID, adminApp.actionActorRole, adminApp.reportAction)
	}
}

func TestAdminLookupAndUserActionRoutes(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "admin-id", Username: "admin", Role: "admin"}}
	adminApp := &fakeAdmin{
		userDetail: admin.UserDetailResponse{
			ID:            "target-id",
			Username:      "target",
			Email:         "target@example.com",
			Role:          "user",
			AccountStatus: "active",
			CreatedAt:     "2026-05-10T08:00:00Z",
		},
	}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Admin: adminApp})

	lookup := httptest.NewRequest(http.MethodGet, "/api/admin/users/lookup?identifier=target@example.com", nil)
	lookup.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	lookupResponse := httptest.NewRecorder()
	server.ServeHTTP(lookupResponse, lookup)

	if lookupResponse.Code != http.StatusOK || !strings.Contains(lookupResponse.Body.String(), `"username":"target"`) {
		t.Fatalf("lookup status=%d body=%s, want user detail", lookupResponse.Code, lookupResponse.Body.String())
	}
	if adminApp.lookupIdentifier != "target@example.com" || adminApp.lookupActorRole != "admin" {
		t.Fatalf("lookup args identifier=%q role=%q", adminApp.lookupIdentifier, adminApp.lookupActorRole)
	}

	warn := httptest.NewRequest(http.MethodPost, "/api/admin/users/target-id/warn", strings.NewReader(`{"reason":"spam"}`))
	warn.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	warn.Header.Set("Content-Type", "application/json")
	warnResponse := httptest.NewRecorder()
	server.ServeHTTP(warnResponse, warn)

	if warnResponse.Code != http.StatusNoContent {
		t.Fatalf("warn status=%d body=%s, want no content", warnResponse.Code, warnResponse.Body.String())
	}
	if adminApp.warnActorID != "admin-id" || adminApp.warnActorRole != "admin" || adminApp.warnTargetID != "target-id" || adminApp.warnReason != "spam" {
		t.Fatalf("warn args actor=%q role=%q target=%q reason=%q", adminApp.warnActorID, adminApp.warnActorRole, adminApp.warnTargetID, adminApp.warnReason)
	}
}

func TestAdminRoleRouteRequiresOwner(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "admin-id", Username: "admin", Role: "admin"}}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Admin: &fakeAdmin{}})

	request := httptest.NewRequest(http.MethodPatch, "/api/admin/users/target-id/role", strings.NewReader(`{"role":"moderator","reason":"trusted"}`))
	request.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "Owner role is required") {
		t.Fatalf("status=%d body=%s, want owner role error", response.Code, response.Body.String())
	}
}

func TestAdminReportGroupsRoutePassesFilters(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "admin-id", Username: "admin", Role: "admin"}}
	adminApp := &fakeAdmin{
		reportGroups: admin.PagedResponse[admin.ReportGroupResponse]{
			Content: []admin.ReportGroupResponse{{
				TargetType:  "post",
				TargetID:    "post-id",
				Status:      "open",
				ReportCount: 2,
			}},
			Page:          1,
			Size:          5,
			TotalElements: 6,
			TotalPages:    2,
		},
	}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Admin: adminApp})

	request := httptest.NewRequest(http.MethodGet, "/api/admin/report-groups?status=open&targetType=post&page=1&size=5", nil)
	request.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"targetType":"post"`) {
		t.Fatalf("status=%d body=%s, want report group page", response.Code, response.Body.String())
	}
	if adminApp.reportStatus != "open" || adminApp.reportTargetType != "post" || adminApp.reportPage != 1 || adminApp.reportSize != 5 {
		t.Fatalf("args status=%q target=%q page=%d size=%d", adminApp.reportStatus, adminApp.reportTargetType, adminApp.reportPage, adminApp.reportSize)
	}
}

func TestAdminAuditLogRoutePassesActorRole(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "owner-id", Username: "owner", Role: "owner"}}
	adminApp := &fakeAdmin{
		auditLog: admin.PagedResponse[admin.AuditLogResponse]{
			Content: []admin.AuditLogResponse{{
				ID:         "audit-id",
				ActorRole:  "owner",
				ActionType: "suspend_user",
				TargetType: "user",
				CreatedAt:  "2026-05-07T00:29:32Z",
			}},
			Page:          0,
			Size:          25,
			TotalElements: 1,
			TotalPages:    1,
		},
	}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Admin: adminApp})

	request := httptest.NewRequest(http.MethodGet, "/api/admin/audit-log?actionType=suspend_user&targetType=user", nil)
	request.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"actionType":"suspend_user"`) {
		t.Fatalf("status=%d body=%s, want audit log page", response.Code, response.Body.String())
	}
	if adminApp.auditActorRole != "owner" || adminApp.auditActionType != "suspend_user" || adminApp.auditTargetType != "user" || adminApp.auditPage != 0 || adminApp.auditSize != 25 {
		t.Fatalf("args role=%q action=%q target=%q page=%d size=%d", adminApp.auditActorRole, adminApp.auditActionType, adminApp.auditTargetType, adminApp.auditPage, adminApp.auditSize)
	}
}

type fakeAdmin struct {
	stats       admin.StatsResponse
	statsPeriod string

	reportAction    admin.ReportGroupActionRequest
	actionActorID   string
	actionActorRole string

	userDetail       admin.UserDetailResponse
	lookupIdentifier string
	lookupActorRole  string

	warnActorID   string
	warnActorRole string
	warnTargetID  string
	warnReason    string

	reportGroups     admin.PagedResponse[admin.ReportGroupResponse]
	reportStatus     string
	reportTargetType string
	reportPage       int
	reportSize       int

	auditLog        admin.PagedResponse[admin.AuditLogResponse]
	auditActorRole  string
	auditActionType string
	auditTargetType string
	auditPage       int
	auditSize       int

	neighborsRefresh   admin.RecommendationNeighborsRefreshResponse
	neighborsActorID   string
	neighborsActorRole string
}

func (f *fakeAdmin) Stats(_ context.Context, period string) (admin.StatsResponse, error) {
	f.statsPeriod = period
	return f.stats, nil
}

func (f *fakeAdmin) ActionReportGroup(_ context.Context, actorID string, actorRole string, request admin.ReportGroupActionRequest) error {
	f.actionActorID = actorID
	f.actionActorRole = actorRole
	f.reportAction = request
	return nil
}

func (f *fakeAdmin) LookupUser(_ context.Context, identifier string, actorRole string) (admin.UserDetailResponse, error) {
	f.lookupIdentifier = identifier
	f.lookupActorRole = actorRole
	return f.userDetail, nil
}

func (f *fakeAdmin) WarnUser(_ context.Context, actorID string, actorRole string, targetID string, reason string) error {
	f.warnActorID = actorID
	f.warnActorRole = actorRole
	f.warnTargetID = targetID
	f.warnReason = reason
	return nil
}

func (f *fakeAdmin) SuspendUser(context.Context, string, string, string, string, *time.Time) error {
	return nil
}

func (f *fakeAdmin) BanUser(context.Context, string, string, string, string) error {
	return nil
}

func (f *fakeAdmin) ClearRestriction(context.Context, string, string, string, string) error {
	return nil
}

func (f *fakeAdmin) AnonymizeAfterBan(context.Context, string, string, string, string) error {
	return nil
}

func (f *fakeAdmin) ChangeRole(context.Context, string, string, string, string, string) error {
	return nil
}

func (f *fakeAdmin) ReportGroups(_ context.Context, status string, targetType string, page int, size int) (admin.PagedResponse[admin.ReportGroupResponse], error) {
	f.reportStatus = status
	f.reportTargetType = targetType
	f.reportPage = page
	f.reportSize = size
	return f.reportGroups, nil
}

func (f *fakeAdmin) RefreshRecommendationNeighbors(_ context.Context, actorID string, actorRole string) (admin.RecommendationNeighborsRefreshResponse, error) {
	f.neighborsActorID = actorID
	f.neighborsActorRole = actorRole
	return f.neighborsRefresh, nil
}

func (f *fakeAdmin) AuditLog(_ context.Context, actorRole string, actionType string, targetType string, page int, size int) (admin.PagedResponse[admin.AuditLogResponse], error) {
	f.auditActorRole = actorRole
	f.auditActionType = actionType
	f.auditTargetType = targetType
	f.auditPage = page
	f.auditSize = size
	return f.auditLog, nil
}
