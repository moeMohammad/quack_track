package httpapi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// maxJSONBodyBytes is far above any legitimate request: the largest text fields
// are capped well under it, and media uploads go straight to object storage.
const maxJSONBodyBytes = 1 << 20

type ServerConfig struct {
	CSRFCookieName                 string
	CSRFEnabled                    bool
	CSRFHeaderName                 string
	CSRFSameSite                   string
	CSRFCookieSecure               bool
	SessionCookieName              string
	SessionSameSite                string
	SessionSecure                  bool
	SessionDays                    int
	App                            App
	Catalog                        CatalogApp
	Library                        LibraryApp
	Calendar                       CalendarApp
	Reviews                        ReviewApp
	Collections                    CollectionApp
	Notifications                  NotificationApp
	Feed                           FeedApp
	Reports                        ReportApp
	Announcements                  AnnouncementApp
	Moderation                     ModerationApp
	Admin                          AdminApp
	Recommendations                RecommendationApp
	SEO                            SEOApp
	ProfileMedia                   ProfileMediaApp
	TrustForwardedHeaders          bool
	OriginSecret                   string
	TMDBWatchRegion                string
	TMDBWatchRegionOverride        bool
	HSTSEnabled                    bool
	HSTSMaxAgeSeconds              int64
	ContentSecurityPolicy          string
	PermissionsPolicy              string
	CORSAllowedOrigins             []string
	RateLimitEnabled               bool
	RateLimitLoginPermits          int
	RateLimitLoginWindowSeconds    int
	RateLimitRegisterPermits       int
	RateLimitRegisterWindowSeconds int
	RateLimitPasswordPermits       int
	RateLimitPasswordWindowSeconds int

	RateLimitResendVerificationPermits       int
	RateLimitResendVerificationWindowSeconds int

	RateLimitWritePermits               int
	RateLimitWriteWindowSeconds         int
	RateLimitProfileUploadPermits       int
	RateLimitProfileUploadWindowSeconds int
	RateLimitAdminPermits               int
	RateLimitAdminWindowSeconds         int
	RedisEnabled                        bool
	RedisURL                            string
	EmailVerificationFrontendBaseURL    string
}

type Server struct {
	config       ServerConfig
	mux          *http.ServeMux
	limits       *rateLimiter
	redisLimits  *redisRateLimiter
	redisCircuit redisCircuitBreaker
}

func NewServer(config ServerConfig) *Server {
	config.CSRFCookieName = cmp.Or(config.CSRFCookieName, "qt_csrf")
	config.CSRFHeaderName = cmp.Or(config.CSRFHeaderName, "X-XSRF-TOKEN")
	config.CSRFSameSite = cmp.Or(config.CSRFSameSite, "Lax")
	config.SessionCookieName = cmp.Or(config.SessionCookieName, "qt_session")
	config.SessionSameSite = cmp.Or(config.SessionSameSite, "Lax")
	config.SessionDays = cmp.Or(config.SessionDays, 14)
	config.HSTSMaxAgeSeconds = cmp.Or(config.HSTSMaxAgeSeconds, 31536000)
	config.RateLimitLoginPermits = cmp.Or(config.RateLimitLoginPermits, 10)
	config.RateLimitLoginWindowSeconds = cmp.Or(config.RateLimitLoginWindowSeconds, 300)
	config.RateLimitRegisterPermits = cmp.Or(config.RateLimitRegisterPermits, 5)
	config.RateLimitRegisterWindowSeconds = cmp.Or(config.RateLimitRegisterWindowSeconds, 300)
	config.RateLimitPasswordPermits = cmp.Or(config.RateLimitPasswordPermits, 5)
	config.RateLimitPasswordWindowSeconds = cmp.Or(config.RateLimitPasswordWindowSeconds, 900)
	config.RateLimitResendVerificationPermits = cmp.Or(config.RateLimitResendVerificationPermits, 3)
	config.RateLimitResendVerificationWindowSeconds = cmp.Or(config.RateLimitResendVerificationWindowSeconds, 900)
	config.RateLimitWritePermits = cmp.Or(config.RateLimitWritePermits, 60)
	config.RateLimitWriteWindowSeconds = cmp.Or(config.RateLimitWriteWindowSeconds, 60)
	config.RateLimitProfileUploadPermits = cmp.Or(config.RateLimitProfileUploadPermits, 10)
	config.RateLimitProfileUploadWindowSeconds = cmp.Or(config.RateLimitProfileUploadWindowSeconds, 300)
	config.RateLimitAdminPermits = cmp.Or(config.RateLimitAdminPermits, 120)
	config.RateLimitAdminWindowSeconds = cmp.Or(config.RateLimitAdminWindowSeconds, 60)
	config.EmailVerificationFrontendBaseURL = cmp.Or(config.EmailVerificationFrontendBaseURL, "http://localhost:5173")
	server := &Server{
		config: config,
		mux:    http.NewServeMux(),
		limits: newRateLimiter(),
	}
	if config.RedisEnabled && config.RedisURL != "" {
		redisLimits, err := newRedisRateLimiter(config.RedisURL)
		if err != nil {
			slog.Error("invalid redis URL, using in-memory rate limiter", "error", err)
		} else {
			server.redisLimits = redisLimits
		}
	}
	server.routes()
	return server
}

func (s *Server) Close() error {
	if s.redisLimits == nil {
		return nil
	}
	return s.redisLimits.client.Close()
}

func (s *Server) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	w := newRequestWriter(rw, r)
	defer w.recoverPanic()
	s.applySecurityHeaders(w, r)
	s.applyCacheHeaders(w, r)
	if !s.checkOriginSecret(w, r) {
		return
	}
	if s.handleCORS(w, r) {
		return
	}
	if !s.checkRateLimit(w, r) {
		return
	}
	if !s.checkCSRF(w, r) {
		return
	}
	if acceptsGzip(r) {
		gzw := &gzipResponseWriter{ResponseWriter: w}
		defer gzw.Close()
		s.mux.ServeHTTP(gzw, r)
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/auth/csrf", s.handleCSRF)
	s.mux.HandleFunc("POST /api/auth/register", s.handleRegister)
	s.mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	s.mux.HandleFunc("POST /api/auth/forgot-password", s.handleForgotPassword)
	s.mux.HandleFunc("POST /api/auth/reset-password", s.handleResetPassword)
	s.mux.HandleFunc("POST /api/auth/resend-verification-email", withUser(s.requireAuthenticatedUser, s.handleResendVerificationEmail))
	s.mux.HandleFunc("GET /api/auth/verify-email", s.handleVerifyEmail)
	s.mux.HandleFunc("GET /api/auth/me", withUser(s.requireAuthenticatedUser, s.handleMe))
	s.mux.HandleFunc("PATCH /api/auth/me", s.handleUpdateMe)
	s.mux.HandleFunc("DELETE /api/auth/me", s.handleDeleteMe)
	s.mux.HandleFunc("GET /api/auth/me/export", s.handleExportMe)
	s.mux.HandleFunc("GET /api/search/multi", s.handleSearchMulti)
	s.mux.HandleFunc("GET /api/media/trending", s.handleTrending)
	s.mux.HandleFunc("GET /api/media/discover", s.handleDiscover)
	s.mux.HandleFunc("GET /api/media/{mediaType}/{tmdbID}/reviews", s.handleReviewList)
	s.mux.HandleFunc("PUT /api/media/{mediaType}/{tmdbID}/reviews", withUser(s.requireAuthenticatedUser, s.handleReviewUpsert))
	s.mux.HandleFunc("GET /api/media/{mediaType}/{tmdbID}/watch-providers", s.handleWatchProviders)
	s.mux.HandleFunc("GET /api/media/{mediaType}/{tmdbID}", s.handleMediaDetail)
	s.mux.HandleFunc("GET /api/media/tv/{tmdbID}/specials", s.handleSpecialsDetail)
	s.mux.HandleFunc("GET /api/media/{mediaType}/{tmdbID}/episodes", s.handleSeasonEpisodes)
	s.mux.HandleFunc("GET /api/media/{mediaType}/{tmdbID}/seasons/{seasonNumber}/episodes/{episodeNumber}", s.handleSeasonEpisode)
	s.mux.HandleFunc("GET /api/people/{personID}", s.handlePersonDetail)
	s.mux.HandleFunc("GET /api/reviews/{reviewID}", s.handleReviewGet)
	s.mux.HandleFunc("DELETE /api/reviews/{reviewID}", withUser(s.requireAuthenticatedUser, s.handleReviewDelete))
	s.mux.HandleFunc("PUT /api/reviews/{reviewID}/vote", withUser(s.requireAuthenticatedUser, s.handleReviewVote))
	s.mux.HandleFunc("DELETE /api/reviews/{reviewID}/vote", withUser(s.requireAuthenticatedUser, s.handleReviewClearVote))
	s.mux.HandleFunc("GET /api/users", s.handleUserSearch)
	s.mux.HandleFunc("GET /api/users/{username}", s.handleUserProfile)
	s.mux.HandleFunc("GET /api/users/{username}/following", s.handleUserFollowing)
	s.mux.HandleFunc("GET /api/users/{username}/followers", s.handleUserFollowers)
	s.mux.HandleFunc("POST /api/users/{username}/follow", withUser(s.requireAuthenticatedUser, s.handleUserFollow))
	s.mux.HandleFunc("DELETE /api/users/{username}/follow", withUser(s.requireAuthenticatedUser, s.handleUserUnfollow))
	s.mux.HandleFunc("GET /api/users/{username}/collections", s.handleUserCollections)
	s.mux.HandleFunc("GET /api/users/{username}/collections/{slug}", s.handleUserCollectionDetail)
	s.mux.HandleFunc("GET /api/users/{username}/reviews", s.handleUserReviews)
	s.mux.HandleFunc("GET /api/collections", withUser(s.requireAuthenticatedUser, s.handleCollectionListMine))
	s.mux.HandleFunc("POST /api/collections", withUser(s.requireAuthenticatedUser, s.handleCollectionCreate))
	s.mux.HandleFunc("PATCH /api/collections/{collectionID}", withUser(s.requireAuthenticatedUser, s.handleCollectionUpdate))
	s.mux.HandleFunc("DELETE /api/collections/{collectionID}", withUser(s.requireAuthenticatedUser, s.handleCollectionDelete))
	s.mux.HandleFunc("POST /api/collections/{collectionID}/items", withUser(s.requireAuthenticatedUser, s.handleCollectionAddItem))
	s.mux.HandleFunc("DELETE /api/collections/{collectionID}/items/{itemID}", withUser(s.requireAuthenticatedUser, s.handleCollectionRemoveItem))
	s.mux.HandleFunc("PUT /api/collections/{collectionID}/items/order", withUser(s.requireAuthenticatedUser, s.handleCollectionReorderItems))
	s.mux.HandleFunc("GET /api/notifications", withUser(s.requireAuthenticatedUser, s.handleNotificationList))
	s.mux.HandleFunc("GET /api/notifications/unread-count", withUser(s.requireAuthenticatedUser, s.handleNotificationUnreadCount))
	s.mux.HandleFunc("PATCH /api/notifications/{notificationID}/read", withUser(s.requireAuthenticatedUser, s.handleNotificationMarkRead))
	s.mux.HandleFunc("PATCH /api/notifications/read-all", withUser(s.requireAuthenticatedUser, s.handleNotificationMarkAllRead))
	s.mux.HandleFunc("GET /api/feed", s.handleFeedList)
	s.mux.HandleFunc("POST /api/feed", withUser(s.requireAuthenticatedUser, s.handleFeedCreatePost))
	s.mux.HandleFunc("GET /api/posts/{postID}", s.handlePostGet)
	s.mux.HandleFunc("DELETE /api/posts/{postID}", withUser(s.requireAuthenticatedUser, s.handlePostDelete))
	s.mux.HandleFunc("PUT /api/posts/{postID}/like", withUser(s.requireAuthenticatedUser, s.handlePostLike))
	s.mux.HandleFunc("DELETE /api/posts/{postID}/like", withUser(s.requireAuthenticatedUser, s.handlePostUnlike))
	s.mux.HandleFunc("GET /api/posts/{postID}/comments", s.handlePostComments)
	s.mux.HandleFunc("POST /api/posts/{postID}/comments", withUser(s.requireAuthenticatedUser, s.handlePostCreateComment))
	s.mux.HandleFunc("POST /api/reports", withUser(s.requireAuthenticatedUser, s.handleReportCreate))
	s.mux.HandleFunc("GET /api/announcements/active", s.handleAnnouncementActive)
	s.mux.HandleFunc("GET /api/admin/stats", withUser(s.requireAdminUser, s.handleAdminStats))
	s.mux.HandleFunc("GET /api/admin/report-groups", withUser(s.requireAdminUser, s.handleAdminReportGroups))
	s.mux.HandleFunc("POST /api/admin/report-groups/action", withUser(s.requireAdminUser, s.handleAdminReportGroupAction))
	s.mux.HandleFunc("GET /api/admin/users/lookup", withUser(s.requireAdminUser, s.handleAdminUserLookup))
	s.mux.HandleFunc("POST /api/admin/users/{userID}/warn", withUser(s.requireAdminUser, s.handleAdminUserAction(AdminApp.WarnUser)))
	s.mux.HandleFunc("POST /api/admin/users/{userID}/suspend", withUser(s.requireAdminUser, s.handleAdminSuspendUser))
	s.mux.HandleFunc("POST /api/admin/users/{userID}/ban", withUser(s.requireAdminUser, s.handleAdminUserAction(AdminApp.BanUser)))
	s.mux.HandleFunc("POST /api/admin/users/{userID}/clear-restriction", withUser(s.requireAdminUser, s.handleAdminUserAction(AdminApp.ClearRestriction)))
	s.mux.HandleFunc("POST /api/admin/users/{userID}/anonymize-after-ban", withUser(s.requireAdminUser, s.handleAdminUserAction(AdminApp.AnonymizeAfterBan)))
	s.mux.HandleFunc("PATCH /api/admin/users/{userID}/role", withUser(s.requireOwnerUser, s.handleAdminChangeRole))
	s.mux.HandleFunc("GET /api/admin/announcements", withUser(s.requireAdminUser, s.handleAdminAnnouncementList))
	s.mux.HandleFunc("POST /api/admin/announcements", withUser(s.requireAdminUser, s.handleAdminAnnouncementCreate))
	s.mux.HandleFunc("PATCH /api/admin/announcements/{announcementID}", withUser(s.requireAdminUser, s.handleAdminAnnouncementUpdate))
	s.mux.HandleFunc("POST /api/admin/announcements/{announcementID}/publish", withUser(s.requireAdminUser, s.handleAdminAnnouncementPublish))
	s.mux.HandleFunc("POST /api/admin/announcements/{announcementID}/unpublish", withUser(s.requireAdminUser, s.handleAdminAnnouncementUnpublish))
	s.mux.HandleFunc("GET /api/admin/audit-log", withUser(s.requireAdminUser, s.handleAdminAuditLog))
	s.mux.HandleFunc("POST /api/admin/recommendations/refresh-neighbors", withUser(s.requireAdminUser, s.handleAdminRefreshRecommendationNeighbors))
	s.mux.HandleFunc("GET /api/recommendations/browse", withUser(s.requireAuthenticatedUser, s.handleRecommendationBrowse))
	s.mux.HandleFunc("POST /api/recommendations/events", withUser(s.requireAuthenticatedUser, s.handleRecommendationEvent))
	s.mux.HandleFunc("POST /api/recommendations/events/batch", withUser(s.requireAuthenticatedUser, s.handleRecommendationEventBatch))
	s.mux.HandleFunc("GET /api/seo/render", s.handleSEORender)
	s.mux.HandleFunc("GET /robots.txt", s.handleRobotsTxt)
	s.mux.HandleFunc("GET /sitemap_index.xml", s.handleSitemapIndex)
	s.mux.HandleFunc("GET /{seoFile}", s.handleSEOFile)
	s.mux.HandleFunc("POST /api/profile-media/upload", withUser(s.requireAuthenticatedUser, s.handleProfileMediaUpload))
	s.mux.HandleFunc("POST /api/profile-media/complete", withUser(s.requireAuthenticatedUser, s.handleProfileMediaComplete))
	s.mux.HandleFunc("GET /api/users/{username}/library", s.handleUserLibraryList)
	s.mux.HandleFunc("GET /api/users/{username}/library/counts", s.handleUserLibraryCounts)
	s.mux.HandleFunc("GET /api/users/{username}/library/page", s.handleUserLibraryPage)
	s.mux.HandleFunc("GET /api/library/airing-soon", withUser(s.requireAuthenticatedUser, s.handleLibraryAiringSoon))
	s.mux.HandleFunc("POST /api/library/import", withUser(s.requireAuthenticatedUser, s.handleLibraryImport))
	s.mux.HandleFunc("GET /api/library/calendar-feed", withUser(s.requireAuthenticatedUser, s.handleCalendarFeedStatus))
	s.mux.HandleFunc("POST /api/library/calendar-feed", withUser(s.requireAuthenticatedUser, s.handleCalendarFeedCreate))
	s.mux.HandleFunc("DELETE /api/library/calendar-feed", withUser(s.requireAuthenticatedUser, s.handleCalendarFeedDisable))
	s.mux.HandleFunc("GET /api/calendar/{file}", s.handleCalendarFeed)
	s.mux.HandleFunc("GET /api/library/{mediaType}/{tmdbID}", withUser(s.requireAuthenticatedUser, s.handleLibraryGetItem))
	s.mux.HandleFunc("GET /api/library/{mediaType}/{tmdbID}/following", withUser(s.requireAuthenticatedUser, s.handleLibraryFollowingStatuses))
	s.mux.HandleFunc("PUT /api/library/{mediaType}/{tmdbID}", withUser(s.requireAuthenticatedUser, s.handleLibraryUpsertItem))
	s.mux.HandleFunc("DELETE /api/library/{mediaType}/{tmdbID}", withUser(s.requireAuthenticatedUser, s.handleLibraryDeleteItem))
	s.mux.HandleFunc("POST /api/library/{mediaType}/{tmdbID}/favorite", withUser(s.requireAuthenticatedUser, s.handleLibraryToggleFavorite))
	s.mux.HandleFunc("POST /api/library/{mediaType}/{tmdbID}/rewatches", withUser(s.requireAuthenticatedUser, s.handleLibraryLogMovieRewatch))
	s.mux.HandleFunc("POST /api/library/{mediaType}/{tmdbID}/mark-next-episode", withUser(s.requireAuthenticatedUser, s.handleLibraryMarkNextEpisode))
	s.mux.HandleFunc("GET /api/library/{mediaType}/{tmdbID}/next-episode", withUser(s.requireAuthenticatedUser, s.handleLibraryPeekNextEpisode))
	s.mux.HandleFunc("GET /api/library/{mediaType}/{tmdbID}/episodes", withUser(s.requireAuthenticatedUser, s.handleLibraryGetEpisodeProgress))
	s.mux.HandleFunc("PUT /api/library/{mediaType}/{tmdbID}/episodes/{seasonNumber}", withUser(s.requireAuthenticatedUser, s.handleLibrarySetEpisodeWatchedBatch))
	s.mux.HandleFunc("PUT /api/library/{mediaType}/{tmdbID}/episodes/{seasonNumber}/{episodeNumber}", withUser(s.requireAuthenticatedUser, s.handleLibrarySetEpisodeWatched))
	s.mux.HandleFunc("GET /api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}", withUser(s.requireAuthenticatedUser, s.handleLibraryGetSeasonEntry))
	s.mux.HandleFunc("PUT /api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}", withUser(s.requireAuthenticatedUser, s.handleLibraryUpsertSeasonEntry))
	s.mux.HandleFunc("GET /api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}/rewatch", withUser(s.requireAuthenticatedUser, s.handleLibraryGetSeasonRewatch))
	s.mux.HandleFunc("POST /api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}/rewatch/start", withUser(s.requireAuthenticatedUser, s.handleLibraryStartSeasonRewatch))
	s.mux.HandleFunc("PUT /api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}/rewatch/episodes/{episodeNumber}", withUser(s.requireAuthenticatedUser, s.handleLibrarySetRewatchEpisode))
	s.mux.HandleFunc("PUT /api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}/rewatch/episodes", withUser(s.requireAuthenticatedUser, s.handleLibrarySetRewatchEpisodeBatch))
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.config.SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   s.config.SessionDays * 24 * 60 * 60,
		HttpOnly: true,
		Secure:   s.config.SessionSecure,
		SameSite: sameSite(s.config.SessionSameSite),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.config.SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.config.SessionSecure,
		SameSite: sameSite(s.config.SessionSameSite),
	})
}

func (s *Server) readSessionCookie(r *http.Request) string {
	cookie, err := r.Cookie(s.config.SessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (s *Server) requireAuthenticatedUser(w http.ResponseWriter, r *http.Request) (AuthUser, bool) {
	token := s.readSessionCookie(r)
	user, err := s.config.App.Me(r.Context(), token)
	if err != nil {
		writeError(w, err)
		return AuthUser{}, false
	}
	// Re-issue the cookie so its browser-side expiry slides with activity,
	// matching the server-side sliding session expiry.
	s.setSessionCookie(w, token)
	return user, true
}

func (s *Server) requireAdminUser(w http.ResponseWriter, r *http.Request) (AuthUser, bool) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return AuthUser{}, false
	}
	if user.Role != "admin" && user.Role != "owner" {
		writeError(w, NewHTTPError(http.StatusForbidden, "Admin role is required"))
		return AuthUser{}, false
	}
	return user, true
}

func (s *Server) requireOwnerUser(w http.ResponseWriter, r *http.Request) (AuthUser, bool) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return AuthUser{}, false
	}
	if user.Role != "owner" {
		writeError(w, NewHTTPError(http.StatusForbidden, "Owner role is required"))
		return AuthUser{}, false
	}
	return user, true
}

// withUser runs handler only when require accepts the caller; otherwise require
// has already written the error response.
func withUser(
	require func(http.ResponseWriter, *http.Request) (AuthUser, bool),
	handler func(http.ResponseWriter, *http.Request, AuthUser),
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := require(w, r)
		if !ok {
			return
		}
		handler(w, r, user)
	}
}

func (s *Server) viewerIDOrNil(r *http.Request) *string {
	token := s.readSessionCookie(r)
	if token == "" {
		return nil
	}
	user, err := s.config.App.Me(r.Context(), token)
	if err != nil {
		// Public pages still render signed out, but a failed lookup isn't the
		// same as having no session and must stay visible in the logs.
		var expected HTTPError
		if !errors.As(err, &expected) && !errors.Is(err, context.Canceled) {
			slog.Error("viewer lookup failed", "error", err, "method", r.Method, "path", r.URL.Path)
		}
		return nil
	}
	return &user.ID
}

func (s *Server) publicUser(w http.ResponseWriter, r *http.Request) (AuthUser, bool) {
	user, err := s.config.App.PublicUserByUsername(r.Context(), r.PathValue("username"))
	if err != nil {
		writeError(w, err)
		return AuthUser{}, false
	}
	return user, true
}

func queryString(r *http.Request, name string, fallback string) string {
	return cmp.Or(r.URL.Query().Get(name), fallback)
}

func queryInt(r *http.Request, name string, fallback int) int {
	if parsed := queryOptionalInt(r, name); parsed != nil {
		return *parsed
	}
	return fallback
}

func queryOptionalInt(r *http.Request, name string) *int {
	parsed, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil {
		return nil
	}
	return &parsed
}

func queryOptionalInt64(r *http.Request, name string) *int64 {
	parsed, err := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
	if err != nil {
		return nil
	}
	return &parsed
}

func pathInt(w http.ResponseWriter, r *http.Request, name string) (int, bool) {
	parsed, err := strconv.Atoi(r.PathValue(name))
	if err != nil {
		writeError(w, NewHTTPError(http.StatusBadRequest, "Invalid path parameter"))
		return 0, false
	}
	return parsed, true
}

func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	default:
		return false
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeResult(w http.ResponseWriter, status int, payload any, err error) {
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, status, payload)
}

func writeNoContent(w http.ResponseWriter, err error) {
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	defer r.Body.Close()
	body := http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	if err := json.NewDecoder(body).Decode(target); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, NewHTTPError(http.StatusRequestEntityTooLarge, "Request body is too large"))
			return false
		}
		writeError(w, NewHTTPError(http.StatusBadRequest, "Malformed JSON request"))
		return false
	}
	return true
}

func writeError(w http.ResponseWriter, err error) {
	httpErr := NewHTTPError(http.StatusInternalServerError, "Unexpected server error")
	var expected interface {
		HTTPStatus() int
		HTTPMessage() string
	}
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &expected):
		httpErr = NewHTTPError(expected.HTTPStatus(), expected.HTTPMessage())
	case errors.As(err, &pgErr) && pgErr.Routine == "string_to_uuid":
		// Every ID the server passes itself is valid, so this one came from the request.
		httpErr = NewHTTPError(http.StatusNotFound, "Not found")
	case errors.As(err, &pgErr) && pgErr.Code == "22021":
		httpErr = NewHTTPError(http.StatusBadRequest, "Request contains invalid characters")
	}
	if httpErr.Status >= http.StatusInternalServerError {
		logServerError(w, httpErr.Status, err)
	}
	writeHTTPError(w, httpErr)
}

func writeHTTPError(w http.ResponseWriter, httpErr HTTPError) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Del("Expires")
	writeJSON(w, httpErr.Status, map[string]any{
		"status":    httpErr.Status,
		"error":     http.StatusText(httpErr.Status),
		"message":   httpErr.Message,
		"timestamp": time.Now().Format(time.RFC3339Nano),
	})
}
