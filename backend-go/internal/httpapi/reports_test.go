package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quacktrack/backend-go/internal/reports"
)

func TestReportRouteRequiresAuthAndReturnsNoContent(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "viewer-id", Username: "viewer", Role: "user"}}
	reportApp := &fakeReports{}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Reports: reportApp})

	unauth := httptest.NewRequest(http.MethodPost, "/api/reports", strings.NewReader(`{"targetType":"post","targetId":"post-id","reason":"spam"}`))
	unauthResponse := httptest.NewRecorder()
	server.ServeHTTP(unauthResponse, unauth)
	if unauthResponse.Code != http.StatusUnauthorized {
		t.Fatalf("unauth status=%d body=%s, want 401", unauthResponse.Code, unauthResponse.Body.String())
	}

	request := httptest.NewRequest(http.MethodPost, "/api/reports", strings.NewReader(`{"targetType":"post","targetId":"post-id","reason":"spam"}`))
	request.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s, want 204", response.Code, response.Body.String())
	}
	if reportApp.viewerID != "viewer-id" || reportApp.request.TargetType != "post" || reportApp.request.TargetID != "post-id" || reportApp.request.Reason != "spam" {
		t.Fatalf("report args viewer=%q request=%#v", reportApp.viewerID, reportApp.request)
	}
}

type fakeReports struct {
	viewerID string
	request  reports.CreateReportRequest
}

func (f *fakeReports) Report(_ context.Context, viewerID string, request reports.CreateReportRequest) error {
	f.viewerID = viewerID
	f.request = request
	return nil
}
