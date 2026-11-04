package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

type App interface {
	Register(context.Context, RegisterRequest, RequestInfo) (SessionAuthResult, error)
	Login(context.Context, LoginRequest, RequestInfo) (SessionAuthResult, error)
	Logout(context.Context, string) error
	RequestPasswordReset(context.Context, string) error
	ResetPassword(context.Context, ResetPasswordRequest) error
	ResendVerificationEmail(context.Context, string) error
	VerifyEmail(context.Context, string) error
	Me(context.Context, string) (AuthUser, error)
	PublicUserByUsername(context.Context, string) (AuthUser, error)
	SearchUsers(context.Context, string) ([]UserSummaryResponse, error)
	GetProfile(context.Context, string, *string) (UserProfileResponse, error)
	ListFollowing(context.Context, string) ([]UserSummaryResponse, error)
	ListFollowers(context.Context, string) ([]UserSummaryResponse, error)
	Follow(context.Context, string, string) (UserProfileResponse, error)
	Unfollow(context.Context, string, string) (UserProfileResponse, error)
	UpdateMe(context.Context, string, UpdateProfileRequest) (AuthUser, error)
	DeleteMe(context.Context, string, string) error
	ExportMe(context.Context, string) (map[string]any, error)
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var request RegisterRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	result, err := s.requireApp().Register(r.Context(), request, requestInfo(r))
	if err != nil {
		writeError(w, err)
		return
	}
	s.setSessionCookie(w, result.SessionToken)
	writeJSON(w, http.StatusOK, result.User)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var request LoginRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	result, err := s.requireApp().Login(r.Context(), request, requestInfo(r))
	if err != nil {
		writeError(w, err)
		return
	}
	s.setSessionCookie(w, result.SessionToken)
	writeJSON(w, http.StatusOK, result.User)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	token := s.readSessionCookie(r)
	if err := s.requireApp().Logout(r.Context(), token); err != nil {
		writeError(w, err)
		return
	}
	s.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	var request ForgotPasswordRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireApp().RequestPasswordReset(r.Context(), request.Email); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	var request ResetPasswordRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireApp().ResetPassword(r.Context(), request); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleResendVerificationEmail(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	if err := s.requireApp().ResendVerificationEmail(r.Context(), user.ID); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleVerifyEmail(w http.ResponseWriter, r *http.Request) {
	status := "success"
	if err := s.requireApp().VerifyEmail(r.Context(), r.URL.Query().Get("token")); err != nil {
		status = "failed"
		// This route redirects instead of calling writeError, so a server
		// failure is logged here and kept apart from a bad link. The token is
		// still unused, which means the user can retry it.
		var expected HTTPError
		if !errors.As(err, &expected) {
			status = "error"
			logServerError(w, http.StatusInternalServerError, err)
		}
	}
	baseURL := strings.TrimRight(s.config.EmailVerificationFrontendBaseURL, "/")
	http.Redirect(w, r, baseURL+"/?emailVerification="+status, http.StatusFound)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	token := s.readSessionCookie(r)
	user, err := s.requireApp().Me(r.Context(), token)
	if err != nil {
		writeError(w, err)
		return
	}
	// The SPA calls this on every page load; sliding the cookie here keeps
	// read-only visitors signed in too.
	s.setSessionCookie(w, token)
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	var request UpdateProfileRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	user, err := s.requireApp().UpdateMe(r.Context(), s.readSessionCookie(r), request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) handleDeleteMe(w http.ResponseWriter, r *http.Request) {
	var request DeleteAccountRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireApp().DeleteMe(r.Context(), s.readSessionCookie(r), request.Password); err != nil {
		writeError(w, err)
		return
	}
	s.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}
