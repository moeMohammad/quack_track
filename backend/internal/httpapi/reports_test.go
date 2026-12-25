package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quacktrack/backend/internal/reports"
)

func TestReportRouteRequiresAuthAndReturnsNoContent(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "viewer-id", Username: "viewer", Role: "user"}}
	reportApp := &fakeReports{}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Reports: reportApp})

	unauthResponse := serve(server, httptest.NewRequest(http.MethodPost, "/api/reports", strings.NewReader(`{"targetType":"post","targetId":"post-id","reason":"spam"}`)))
	if unauthResponse.Code != http.StatusUnauthorized {
		t.Fatalf("unauth status=%d body=%s, want 401", unauthResponse.Code, unauthResponse.Body.String())
	}

	response := serve(server, signedIn(http.MethodPost, "/api/reports", `{"targetType":"post","targetId":"post-id","reason":"spam"}`))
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
