package httpapi

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"strings"
	"time"
)

func (s *Server) handleCSRF(w http.ResponseWriter, r *http.Request) {
	// Reuse the existing cookie token when present: rotating it here would
	// invalidate the token other open tabs still hold in memory, making all
	// of their writes fail CSRF checks until a reload.
	token := ""
	if cookie, err := r.Cookie(s.config.CSRFCookieName); err == nil && isWellFormedCSRFToken(cookie.Value) {
		token = cookie.Value
	}
	if token == "" {
		token = randomToken()
	}
	cookie := &http.Cookie{
		Name:     s.config.CSRFCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int((24 * time.Hour).Seconds()),
		HttpOnly: true,
		Secure:   s.config.CSRFCookieSecure,
		SameSite: sameSite(s.config.CSRFSameSite),
	}
	http.SetCookie(w, cookie)
	writeJSON(w, http.StatusOK, map[string]string{
		"headerName": s.config.CSRFHeaderName,
		"token":      token,
	})
}

func (s *Server) checkCSRF(w http.ResponseWriter, r *http.Request) bool {
	if !s.config.CSRFEnabled || isSafeMethod(r.Method) || !strings.HasPrefix(r.URL.Path, "/api/") {
		return true
	}
	cookie, err := r.Cookie(s.config.CSRFCookieName)
	if err != nil || cookie.Value == "" || r.Header.Get(s.config.CSRFHeaderName) != cookie.Value {
		w.Header().Set("Cache-Control", "no-store")
		writeError(w, NewHTTPError(http.StatusForbidden, "CSRF token is missing or invalid"))
		return false
	}
	return true
}

// isWellFormedCSRFToken accepts only values this server could have minted
// (32 random bytes, raw URL-safe base64) so an attacker-supplied cookie is
// never echoed back into the response body.
func isWellFormedCSRFToken(value string) bool {
	if len(value) != 43 {
		return false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	return err == nil && len(decoded) == 32
}

func randomToken() string {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(bytes)
}

func sameSite(value string) http.SameSite {
	switch value {
	case "Strict":
		return http.SameSiteStrictMode
	case "None":
		return http.SameSiteNoneMode
	default:
		return http.SameSiteLaxMode
	}
}
