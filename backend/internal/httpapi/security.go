package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (s *Server) applySecurityHeaders(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	w.Header().Set("Permissions-Policy", s.config.PermissionsPolicy)
	w.Header().Set("Content-Security-Policy", s.config.ContentSecurityPolicy)
	w.Header().Set("X-Frame-Options", "DENY")
	if s.config.HSTSEnabled && s.isSecureRequest(r) {
		w.Header().Set("Strict-Transport-Security", "max-age="+strconv.FormatInt(s.config.HSTSMaxAgeSeconds, 10)+"; includeSubDomains")
	}
}

func (s *Server) isSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return s.config.TrustForwardedHeaders && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (s *Server) applyCacheHeaders(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		return
	}
	if isWatchProvidersRequest(r) {
		if strings.TrimSpace(r.URL.Query().Get("region")) != "" {
			w.Header().Set("Cache-Control", "public, max-age=60, s-maxage=300, stale-while-revalidate=600")
			w.Header().Set("Vary", "Accept-Encoding")
			w.Header().Set("Expires", time.Now().Add(time.Minute).UTC().Format(http.TimeFormat))
			return
		}
		// Without an explicit ?region= parameter the response depends on
		// CF-IPCountry / Accept-Language, so keep it out of shared CDN caches.
		w.Header().Set("Cache-Control", "private, max-age=60")
		w.Header().Set("Vary", "Accept-Encoding")
		return
	}
	if isPublicAnnouncementsRequest(r) {
		w.Header().Set("Cache-Control", "public, max-age=60, s-maxage=120, stale-while-revalidate=300")
		w.Header().Set("Vary", "Accept-Encoding")
		return
	}
	if isPublicCatalogRequest(r) {
		w.Header().Set("Cache-Control", "public, max-age=60, s-maxage=300, stale-while-revalidate=600")
		w.Header().Set("Vary", "Accept-Encoding")
		w.Header().Set("Expires", time.Now().Add(time.Minute).UTC().Format(http.TimeFormat))
		return
	}
	w.Header().Set("Cache-Control", "no-cache, no-store, max-age=0, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
}

func isWatchProvidersRequest(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	return strings.HasPrefix(r.URL.Path, "/api/media/") && strings.HasSuffix(r.URL.Path, "/watch-providers")
}

func isPublicAnnouncementsRequest(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	return r.URL.Path == "/api/announcements/active"
}

func isPublicCatalogRequest(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	path := r.URL.Path
	if strings.HasPrefix(path, "/api/search/") || strings.HasPrefix(path, "/api/people/") || path == "/api/seo/render" {
		return true
	}
	return strings.HasPrefix(path, "/api/media/") && !strings.Contains(path, "/reviews")
}

func (s *Server) handleCORS(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" || !s.isAllowedCORSOrigin(origin) {
		return false
	}

	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Credentials", "true")
	addVaryHeader(w, "Origin")

	if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Accept, Authorization, Content-Type, X-XSRF-TOKEN")
		w.Header().Set("Access-Control-Max-Age", "3600")
		w.WriteHeader(http.StatusOK)
		return true
	}

	return false
}

func (s *Server) isAllowedCORSOrigin(origin string) bool {
	for _, allowedOrigin := range s.config.CORSAllowedOrigins {
		if origin == allowedOrigin {
			return true
		}
	}
	return false
}

func addVaryHeader(w http.ResponseWriter, value string) {
	current := w.Header().Get("Vary")
	if current == "" {
		w.Header().Set("Vary", value)
		return
	}
	for _, part := range strings.Split(current, ",") {
		if strings.EqualFold(strings.TrimSpace(part), value) {
			return
		}
	}
	w.Header().Set("Vary", current+", "+value)
}
