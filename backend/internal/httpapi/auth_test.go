package httpapi

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegisterIssuesSessionCookieAndAuthUser(t *testing.T) {
	app := &fakeApp{
		authUser: AuthUser{
			ID:            "7d10df24-d3f1-4d1d-85da-73fb6d9b9d1e",
			Email:         "duck@example.com",
			Username:      "mohammad",
			Role:          "user",
			Bio:           "",
			EmailVerified: false,
		},
		sessionToken: "raw-session-token",
	}
	server := NewServer(ServerConfig{
		SessionCookieName: "qt_session",
		SessionSameSite:   "Lax",
		App:               app,
	})

	body := bytes.NewBufferString(`{"email":"duck@example.com","username":"mohammad","password":"Strong1!","ageConfirmed":true,"acceptedTerms":true}`)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/auth/register", body))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	if app.registerEmail != "duck@example.com" || app.registerUsername != "mohammad" {
		t.Fatalf("register request was not decoded: %#v", app)
	}
	cookie := response.Header().Get("Set-Cookie")
	if !strings.Contains(cookie, "qt_session=raw-session-token") || !strings.Contains(cookie, "HttpOnly") || !strings.Contains(cookie, "SameSite=Lax") {
		t.Fatalf("Set-Cookie = %q, want session cookie", cookie)
	}
	wantFragments := []string{
		`"id":"7d10df24-d3f1-4d1d-85da-73fb6d9b9d1e"`,
		`"email":"duck@example.com"`,
		`"username":"mohammad"`,
		`"role":"user"`,
		`"emailVerified":false`,
	}
	for _, fragment := range wantFragments {
		if !strings.Contains(response.Body.String(), fragment) {
			t.Fatalf("body = %s, missing %s", response.Body.String(), fragment)
		}
	}
}

func TestMeRequiresValidSession(t *testing.T) {
	app := &fakeApp{}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/auth/me", nil))

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
	if !strings.Contains(response.Body.String(), `"message":"Authentication required"`) {
		t.Fatalf("body = %s, want authentication error", response.Body.String())
	}
}

func TestLogoutRevokesSessionAndClearsCookie(t *testing.T) {
	app := &fakeApp{}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", SessionSameSite: "Lax", App: app})

	request := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	request.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNoContent)
	}
	if app.revokedToken != "raw-session-token" {
		t.Fatalf("revokedToken = %q, want raw-session-token", app.revokedToken)
	}
	cookie := response.Header().Get("Set-Cookie")
	if !strings.Contains(cookie, "qt_session=") || !strings.Contains(cookie, "Max-Age=0") {
		t.Fatalf("Set-Cookie = %q, want cleared session cookie", cookie)
	}
}

func TestPasswordResetRoutesDecodeRequests(t *testing.T) {
	app := &fakeApp{}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app})

	forgot := httptest.NewRequest(http.MethodPost, "/api/auth/forgot-password", strings.NewReader(`{"email":"duck@example.com"}`))
	forgot.Header.Set("Content-Type", "application/json")
	forgotResponse := httptest.NewRecorder()
	server.ServeHTTP(forgotResponse, forgot)
	if forgotResponse.Code != http.StatusNoContent || app.forgotEmail != "duck@example.com" {
		t.Fatalf("forgot status=%d body=%s email=%q", forgotResponse.Code, forgotResponse.Body.String(), app.forgotEmail)
	}

	reset := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(`{"token":"raw-token","newPassword":"Strong2!","confirmPassword":"Strong2!"}`))
	reset.Header.Set("Content-Type", "application/json")
	resetResponse := httptest.NewRecorder()
	server.ServeHTTP(resetResponse, reset)
	if resetResponse.Code != http.StatusNoContent || app.resetRequest.Token != "raw-token" || app.resetRequest.NewPassword != "Strong2!" {
		t.Fatalf("reset status=%d body=%s request=%#v", resetResponse.Code, resetResponse.Body.String(), app.resetRequest)
	}
}

func TestVerificationRoutesUseSessionAndRedirect(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "user-id", Email: "duck@example.com", Username: "duck", Role: "user"}}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app})

	resend := httptest.NewRequest(http.MethodPost, "/api/auth/resend-verification-email", nil)
	resend.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	resendResponse := httptest.NewRecorder()
	server.ServeHTTP(resendResponse, resend)
	if resendResponse.Code != http.StatusNoContent || app.resendUserID != "user-id" {
		t.Fatalf("resend status=%d body=%s userID=%q", resendResponse.Code, resendResponse.Body.String(), app.resendUserID)
	}

	verify := httptest.NewRequest(http.MethodGet, "/api/auth/verify-email?token=raw-token", nil)
	verifyResponse := httptest.NewRecorder()
	server.ServeHTTP(verifyResponse, verify)
	if verifyResponse.Code != http.StatusFound || app.verifyToken != "raw-token" || verifyResponse.Header().Get("Location") != "http://localhost:5173/?emailVerification=success" {
		t.Fatalf("verify status=%d location=%q token=%q", verifyResponse.Code, verifyResponse.Header().Get("Location"), app.verifyToken)
	}
}

func TestUpdateMeUsesSessionCookieAndReturnsUpdatedUser(t *testing.T) {
	bio := "pond critic"
	app := &fakeApp{
		authUser: AuthUser{
			ID:       "user-id",
			Email:    "duck@example.com",
			Username: "duck",
			Role:     "user",
			Bio:      bio,
		},
	}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app})

	request := httptest.NewRequest(http.MethodPatch, "/api/auth/me", strings.NewReader(`{"bio":"pond critic"}`))
	request.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	if app.updatedToken != "raw-session-token" || app.updatedBio == nil || *app.updatedBio != "pond critic" {
		t.Fatalf("update args token=%q bio=%#v, want session token and bio", app.updatedToken, app.updatedBio)
	}
	if !strings.Contains(response.Body.String(), `"bio":"pond critic"`) {
		t.Fatalf("body = %s, want updated bio", response.Body.String())
	}
}

func TestDeleteMePassesPasswordAndClearsSessionCookie(t *testing.T) {
	app := &fakeApp{}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", SessionSameSite: "Lax", App: app})

	request := httptest.NewRequest(http.MethodDelete, "/api/auth/me", strings.NewReader(`{"password":"Strong1!"}`))
	request.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusNoContent, response.Body.String())
	}
	if app.deletedToken != "raw-session-token" || app.deletedPassword != "Strong1!" {
		t.Fatalf("delete args token=%q password=%q, want session token/password", app.deletedToken, app.deletedPassword)
	}
	cookie := response.Header().Get("Set-Cookie")
	if !strings.Contains(cookie, "qt_session=") || !strings.Contains(cookie, "Max-Age=0") {
		t.Fatalf("Set-Cookie = %q, want cleared session cookie", cookie)
	}
}

type fakeApp struct {
	authUser          AuthUser
	sessionToken      string
	registerEmail     string
	registerUsername  string
	revokedToken      string
	forgotEmail       string
	resetRequest      ResetPasswordRequest
	resendUserID      string
	verifyToken       string
	updatedToken      string
	updatedBio        *string
	deletedToken      string
	deletedPassword   string
	publicUsername    string
	searchQuery       string
	searchResults     []UserSummaryResponse
	profileUsername   string
	profileViewerID   *string
	profile           UserProfileResponse
	followingUsername string
	followersUsername string
	following         []UserSummaryResponse
	followers         []UserSummaryResponse
	followUsername    string
	followViewerID    string
	unfollowUsername  string
	unfollowViewerID  string
}

func (f *fakeApp) Register(_ context.Context, request RegisterRequest, _ RequestInfo) (SessionAuthResult, error) {
	f.registerEmail = request.Email
	f.registerUsername = request.Username
	return SessionAuthResult{User: f.authUser, SessionToken: f.sessionToken}, nil
}

func (f *fakeApp) Login(_ context.Context, _ LoginRequest, _ RequestInfo) (SessionAuthResult, error) {
	return SessionAuthResult{User: f.authUser, SessionToken: f.sessionToken}, nil
}

func (f *fakeApp) Logout(_ context.Context, token string) error {
	f.revokedToken = token
	return nil
}

func (f *fakeApp) RequestPasswordReset(_ context.Context, email string) error {
	f.forgotEmail = email
	return nil
}

func (f *fakeApp) ResetPassword(_ context.Context, request ResetPasswordRequest) error {
	f.resetRequest = request
	return nil
}

func (f *fakeApp) ResendVerificationEmail(_ context.Context, userID string) error {
	f.resendUserID = userID
	return nil
}

func (f *fakeApp) VerifyEmail(_ context.Context, token string) error {
	f.verifyToken = token
	return nil
}

func (f *fakeApp) Me(_ context.Context, token string) (AuthUser, error) {
	if token == "" {
		return AuthUser{}, NewHTTPError(http.StatusUnauthorized, "Authentication required")
	}
	if f.authUser.ID == "" {
		return AuthUser{}, errors.New("unexpected missing fake user")
	}
	return f.authUser, nil
}

func (f *fakeApp) PublicUserByUsername(_ context.Context, username string) (AuthUser, error) {
	f.publicUsername = username
	if f.authUser.ID == "" {
		return AuthUser{}, NewHTTPError(http.StatusNotFound, "User not found")
	}
	return f.authUser, nil
}

func (f *fakeApp) UpdateMe(_ context.Context, token string, request UpdateProfileRequest) (AuthUser, error) {
	f.updatedToken = token
	f.updatedBio = request.Bio
	return f.authUser, nil
}

func (f *fakeApp) ExportMe(_ context.Context, token string) (map[string]any, error) {
	if token == "" {
		return nil, NewHTTPError(http.StatusUnauthorized, "Authentication required")
	}
	return map[string]any{"format": "quacktrack-export", "profile": map[string]string{"username": "duck"}}, nil
}

func (f *fakeApp) DeleteMe(_ context.Context, token string, password string) error {
	f.deletedToken = token
	f.deletedPassword = password
	return nil
}

func (f *fakeApp) SearchUsers(_ context.Context, query string) ([]UserSummaryResponse, error) {
	f.searchQuery = query
	return f.searchResults, nil
}

func (f *fakeApp) GetProfile(_ context.Context, username string, viewerID *string) (UserProfileResponse, error) {
	f.profileUsername = username
	f.profileViewerID = viewerID
	return f.profile, nil
}

func (f *fakeApp) ListFollowing(_ context.Context, username string) ([]UserSummaryResponse, error) {
	f.followingUsername = username
	return f.following, nil
}

func (f *fakeApp) ListFollowers(_ context.Context, username string) ([]UserSummaryResponse, error) {
	f.followersUsername = username
	return f.followers, nil
}

func (f *fakeApp) Follow(_ context.Context, username string, viewerID string) (UserProfileResponse, error) {
	f.followUsername = username
	f.followViewerID = viewerID
	return f.profile, nil
}

func (f *fakeApp) Unfollow(_ context.Context, username string, viewerID string) (UserProfileResponse, error) {
	f.unfollowUsername = username
	f.unfollowViewerID = viewerID
	return f.profile, nil
}
