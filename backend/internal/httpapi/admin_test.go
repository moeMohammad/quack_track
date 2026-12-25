package httpapi

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"quacktrack/backend/internal/admin"
)

func TestAdminReportAndAuditRoutesRequireAdminRole(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "moderator-id", Username: "mod", Role: "moderator"}}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Admin: &fakeAdmin{}})

	for _, path := range []string{"/api/admin/stats", "/api/admin/report-groups", "/api/admin/audit-log"} {
		response := serve(server, signedIn(http.MethodGet, path, ""))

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
			StatsData: admin.StatsData{Counts: admin.MetricCounts{
				Users: 11,
			}},
		},
	}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Admin: adminApp})

	response := serve(server, signedIn(http.MethodGet, "/api/admin/stats?period=30d", ""))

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

	response := serve(server, signedIn(http.MethodPost, "/api/admin/recommendations/refresh-neighbors", ""))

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

	response := serve(server, signedIn(http.MethodPost, "/api/admin/recommendations/refresh-neighbors", ""))

	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "Admin role is required") {
		t.Fatalf("status=%d body=%s, want admin role error", response.Code, response.Body.String())
	}
}

func TestAdminReportGroupActionRoutePassesActorAndRequest(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "admin-id", Username: "admin", Role: "admin"}}
	adminApp := &fakeAdmin{}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Admin: adminApp})

	response := serve(server, signedIn(http.MethodPost, "/api/admin/report-groups/action", `{"targetType":"post","targetId":"post-id","action":"dismiss","reason":"resolved"}`))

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
			Username: "target",
		},
	}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Admin: adminApp})

	lookupResponse := serve(server, signedIn(http.MethodGet, "/api/admin/users/lookup?identifier=target@example.com", ""))

	if lookupResponse.Code != http.StatusOK || !strings.Contains(lookupResponse.Body.String(), `"username":"target"`) {
		t.Fatalf("lookup status=%d body=%s, want user detail", lookupResponse.Code, lookupResponse.Body.String())
	}
	if adminApp.lookupIdentifier != "target@example.com" || adminApp.lookupActorRole != "admin" {
		t.Fatalf("lookup args identifier=%q role=%q", adminApp.lookupIdentifier, adminApp.lookupActorRole)
	}

	for path, method := range map[string]string{
		"warn":                "WarnUser",
		"ban":                 "BanUser",
		"clear-restriction":   "ClearRestriction",
		"anonymize-after-ban": "AnonymizeAfterBan",
	} {
		response := serve(server, signedIn(http.MethodPost, "/api/admin/users/target-id/"+path, `{"reason":"spam"}`))

		if response.Code != http.StatusNoContent {
			t.Fatalf("%s status=%d body=%s, want no content", path, response.Code, response.Body.String())
		}
		if want := []string{method, "admin-id", "admin", "target-id", "spam"}; !slices.Equal(adminApp.userAction, want) {
			t.Fatalf("%s call = %q, want %q", path, adminApp.userAction, want)
		}
	}
}

func TestAdminRoleRouteRequiresOwner(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "admin-id", Username: "admin", Role: "admin"}}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Admin: &fakeAdmin{}})

	response := serve(server, signedIn(http.MethodPatch, "/api/admin/users/target-id/role", `{"role":"moderator","reason":"trusted"}`))

	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "Owner role is required") {
		t.Fatalf("status=%d body=%s, want owner role error", response.Code, response.Body.String())
	}
}

func TestAdminReportGroupsRoutePassesFilters(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "admin-id", Username: "admin", Role: "admin"}}
	adminApp := &fakeAdmin{
		reportGroups: admin.PagedResponse[admin.ReportGroupResponse]{
			Content: []admin.ReportGroupResponse{{
				TargetType: "post",
			}},
		},
	}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Admin: adminApp})

	response := serve(server, signedIn(http.MethodGet, "/api/admin/report-groups?status=open&targetType=post&page=1&size=5", ""))

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"targetType":"post"`) {
		t.Fatalf("status=%d body=%s, want report group page", response.Code, response.Body.String())
	}
	if adminApp.reportStatus != "open" || adminApp.reportTargetType != "post" || adminApp.reportPage != 1 || adminApp.reportSize != 5 {
		t.Fatalf("args status=%q target=%q page=%d size=%d", adminApp.reportStatus, adminApp.reportTargetType, adminApp.reportPage, adminApp.reportSize)
	}
}

func TestAdminAuditLogRoutePassesFilters(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "owner-id", Username: "owner", Role: "owner"}}
	adminApp := &fakeAdmin{
		auditLog: admin.PagedResponse[admin.AuditLogResponse]{
			Content: []admin.AuditLogResponse{{
				ActionType: "suspend_user",
			}},
		},
	}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Admin: adminApp})

	response := serve(server, signedIn(http.MethodGet, "/api/admin/audit-log?actionType=suspend_user&targetType=user", ""))

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"actionType":"suspend_user"`) {
		t.Fatalf("status=%d body=%s, want audit log page", response.Code, response.Body.String())
	}
	if adminApp.auditActionType != "suspend_user" || adminApp.auditTargetType != "user" || adminApp.auditPage != 0 || adminApp.auditSize != 25 {
		t.Fatalf("args action=%q target=%q page=%d size=%d", adminApp.auditActionType, adminApp.auditTargetType, adminApp.auditPage, adminApp.auditSize)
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

	userAction []string

	reportGroups     admin.PagedResponse[admin.ReportGroupResponse]
	reportStatus     string
	reportTargetType string
	reportPage       int
	reportSize       int

	auditLog        admin.PagedResponse[admin.AuditLogResponse]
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

func (f *fakeAdmin) SuspendUser(context.Context, string, string, string, string, *time.Time) error {
	return nil
}

func (f *fakeAdmin) WarnUser(_ context.Context, actorID string, actorRole string, targetID string, reason string) error {
	f.userAction = []string{"WarnUser", actorID, actorRole, targetID, reason}
	return nil
}

func (f *fakeAdmin) BanUser(_ context.Context, actorID string, actorRole string, targetID string, reason string) error {
	f.userAction = []string{"BanUser", actorID, actorRole, targetID, reason}
	return nil
}

func (f *fakeAdmin) ClearRestriction(_ context.Context, actorID string, actorRole string, targetID string, reason string) error {
	f.userAction = []string{"ClearRestriction", actorID, actorRole, targetID, reason}
	return nil
}

func (f *fakeAdmin) AnonymizeAfterBan(_ context.Context, actorID string, actorRole string, targetID string, reason string) error {
	f.userAction = []string{"AnonymizeAfterBan", actorID, actorRole, targetID, reason}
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

func (f *fakeAdmin) AuditLog(_ context.Context, actionType string, targetType string, page int, size int) (admin.PagedResponse[admin.AuditLogResponse], error) {
	f.auditActionType = actionType
	f.auditTargetType = targetType
	f.auditPage = page
	f.auditSize = size
	return f.auditLog, nil
}
