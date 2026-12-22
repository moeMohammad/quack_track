package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"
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
	redisLimits  RateLimiter
	redisCircuit redisCircuitBreaker
}

func NewServer(config ServerConfig) *Server {
	if config.CSRFCookieName == "" {
		config.CSRFCookieName = "qt_csrf"
	}
	if config.CSRFHeaderName == "" {
		config.CSRFHeaderName = "X-XSRF-TOKEN"
	}
	if config.CSRFSameSite == "" {
		config.CSRFSameSite = "Lax"
	}
	if config.SessionCookieName == "" {
		config.SessionCookieName = "qt_session"
	}
	if config.SessionSameSite == "" {
		config.SessionSameSite = "Lax"
	}
	if config.SessionDays == 0 {
		config.SessionDays = 14
	}
	if config.HSTSMaxAgeSeconds == 0 {
		config.HSTSMaxAgeSeconds = 31536000
	}
	if config.ContentSecurityPolicy == "" {
		config.ContentSecurityPolicy = "default-src 'self'; base-uri 'self'; frame-ancestors 'none'; object-src 'none'; img-src 'self' https: data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self' https:; form-action 'self'"
	}
	if config.PermissionsPolicy == "" {
		config.PermissionsPolicy = "camera=(), microphone=(), geolocation=(), payment=(), usb=(), interest-cohort=()"
	}
	if config.RateLimitLoginPermits == 0 {
		config.RateLimitLoginPermits = 10
	}
	if config.RateLimitLoginWindowSeconds == 0 {
		config.RateLimitLoginWindowSeconds = 300
	}
	if config.RateLimitRegisterPermits == 0 {
		config.RateLimitRegisterPermits = 5
	}
	if config.RateLimitRegisterWindowSeconds == 0 {
		config.RateLimitRegisterWindowSeconds = 300
	}
	if config.RateLimitPasswordPermits == 0 {
		config.RateLimitPasswordPermits = 5
	}
	if config.RateLimitPasswordWindowSeconds == 0 {
		config.RateLimitPasswordWindowSeconds = 900
	}
	if config.RateLimitResendVerificationPermits == 0 {
		config.RateLimitResendVerificationPermits = 3
	}
	if config.RateLimitResendVerificationWindowSeconds == 0 {
		config.RateLimitResendVerificationWindowSeconds = 900
	}
	if config.RateLimitWritePermits == 0 {
		config.RateLimitWritePermits = 60
	}
	if config.RateLimitWriteWindowSeconds == 0 {
		config.RateLimitWriteWindowSeconds = 60
	}
	if config.RateLimitProfileUploadPermits == 0 {
		config.RateLimitProfileUploadPermits = 10
	}
	if config.RateLimitProfileUploadWindowSeconds == 0 {
		config.RateLimitProfileUploadWindowSeconds = 300
	}
	if config.RateLimitAdminPermits == 0 {
		config.RateLimitAdminPermits = 120
	}
	if config.RateLimitAdminWindowSeconds == 0 {
		config.RateLimitAdminWindowSeconds = 60
	}
	if config.EmailVerificationFrontendBaseURL == "" {
		config.EmailVerificationFrontendBaseURL = "http://localhost:5173"
	}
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
	if closer, ok := s.redisLimits.(interface{ Close() error }); ok {
		return closer.Close()
	}
	return nil
}

func (s *Server) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	w := newRequestWriter(rw, r)
	defer w.recoverPanic()
	s.applySecurityHeaders(w, r)
	s.applyCacheHeaders(w, r)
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
	s.mux.HandleFunc("POST /api/auth/resend-verification-email", s.handleResendVerificationEmail)
	s.mux.HandleFunc("GET /api/auth/verify-email", s.handleVerifyEmail)
	s.mux.HandleFunc("GET /api/auth/me", s.handleMe)
	s.mux.HandleFunc("PATCH /api/auth/me", s.handleUpdateMe)
	s.mux.HandleFunc("DELETE /api/auth/me", s.handleDeleteMe)
	s.mux.HandleFunc("GET /api/auth/me/export", s.handleExportMe)
	s.mux.HandleFunc("GET /api/search/multi", s.handleSearchMulti)
	s.mux.HandleFunc("GET /api/media/trending", s.handleTrending)
	s.mux.HandleFunc("GET /api/media/discover", s.handleDiscover)
	s.mux.HandleFunc("GET /api/media/{mediaType}/{tmdbID}/reviews", s.handleReviewList)
	s.mux.HandleFunc("PUT /api/media/{mediaType}/{tmdbID}/reviews", s.handleReviewUpsert)
	s.mux.HandleFunc("GET /api/media/{mediaType}/{tmdbID}/watch-providers", s.handleWatchProviders)
	s.mux.HandleFunc("GET /api/media/{mediaType}/{tmdbID}", s.handleMediaDetail)
	s.mux.HandleFunc("GET /api/media/tv/{tmdbID}/specials", s.handleSpecialsDetail)
	s.mux.HandleFunc("GET /api/media/{mediaType}/{tmdbID}/episodes", s.handleSeasonEpisodes)
	s.mux.HandleFunc("GET /api/media/{mediaType}/{tmdbID}/seasons/{seasonNumber}/episodes/{episodeNumber}", s.handleSeasonEpisode)
	s.mux.HandleFunc("GET /api/people/{personID}", s.handlePersonDetail)
	s.mux.HandleFunc("GET /api/reviews/{reviewID}", s.handleReviewGet)
	s.mux.HandleFunc("DELETE /api/reviews/{reviewID}", s.handleReviewDelete)
	s.mux.HandleFunc("PUT /api/reviews/{reviewID}/vote", s.handleReviewVote)
	s.mux.HandleFunc("DELETE /api/reviews/{reviewID}/vote", s.handleReviewClearVote)
	s.mux.HandleFunc("GET /api/users", s.handleUserSearch)
	s.mux.HandleFunc("GET /api/users/{username}", s.handleUserProfile)
	s.mux.HandleFunc("GET /api/users/{username}/following", s.handleUserFollowing)
	s.mux.HandleFunc("GET /api/users/{username}/followers", s.handleUserFollowers)
	s.mux.HandleFunc("POST /api/users/{username}/follow", s.handleUserFollow)
	s.mux.HandleFunc("DELETE /api/users/{username}/follow", s.handleUserUnfollow)
	s.mux.HandleFunc("GET /api/users/{username}/collections", s.handleUserCollections)
	s.mux.HandleFunc("GET /api/users/{username}/collections/{slug}", s.handleUserCollectionDetail)
	s.mux.HandleFunc("GET /api/users/{username}/reviews", s.handleUserReviews)
	s.mux.HandleFunc("GET /api/collections", s.handleCollectionListMine)
	s.mux.HandleFunc("POST /api/collections", s.handleCollectionCreate)
	s.mux.HandleFunc("PATCH /api/collections/{collectionID}", s.handleCollectionUpdate)
	s.mux.HandleFunc("DELETE /api/collections/{collectionID}", s.handleCollectionDelete)
	s.mux.HandleFunc("POST /api/collections/{collectionID}/items", s.handleCollectionAddItem)
	s.mux.HandleFunc("DELETE /api/collections/{collectionID}/items/{itemID}", s.handleCollectionRemoveItem)
	s.mux.HandleFunc("PUT /api/collections/{collectionID}/items/order", s.handleCollectionReorderItems)
	s.mux.HandleFunc("GET /api/notifications", s.handleNotificationList)
	s.mux.HandleFunc("GET /api/notifications/unread-count", s.handleNotificationUnreadCount)
	s.mux.HandleFunc("PATCH /api/notifications/{notificationID}/read", s.handleNotificationMarkRead)
	s.mux.HandleFunc("PATCH /api/notifications/read-all", s.handleNotificationMarkAllRead)
	s.mux.HandleFunc("GET /api/feed", s.handleFeedList)
	s.mux.HandleFunc("POST /api/feed", s.handleFeedCreatePost)
	s.mux.HandleFunc("GET /api/posts/{postID}", s.handlePostGet)
	s.mux.HandleFunc("DELETE /api/posts/{postID}", s.handlePostDelete)
	s.mux.HandleFunc("PUT /api/posts/{postID}/like", s.handlePostLike)
	s.mux.HandleFunc("DELETE /api/posts/{postID}/like", s.handlePostUnlike)
	s.mux.HandleFunc("GET /api/posts/{postID}/comments", s.handlePostComments)
	s.mux.HandleFunc("POST /api/posts/{postID}/comments", s.handlePostCreateComment)
	s.mux.HandleFunc("POST /api/reports", s.handleReportCreate)
	s.mux.HandleFunc("GET /api/announcements/active", s.handleAnnouncementActive)
	s.mux.HandleFunc("GET /api/admin/stats", s.handleAdminStats)
	s.mux.HandleFunc("GET /api/admin/report-groups", s.handleAdminReportGroups)
	s.mux.HandleFunc("POST /api/admin/report-groups/action", s.handleAdminReportGroupAction)
	s.mux.HandleFunc("GET /api/admin/users/lookup", s.handleAdminUserLookup)
	s.mux.HandleFunc("POST /api/admin/users/{userID}/warn", s.handleAdminWarnUser)
	s.mux.HandleFunc("POST /api/admin/users/{userID}/suspend", s.handleAdminSuspendUser)
	s.mux.HandleFunc("POST /api/admin/users/{userID}/ban", s.handleAdminBanUser)
	s.mux.HandleFunc("POST /api/admin/users/{userID}/clear-restriction", s.handleAdminClearRestriction)
	s.mux.HandleFunc("POST /api/admin/users/{userID}/anonymize-after-ban", s.handleAdminAnonymizeAfterBan)
	s.mux.HandleFunc("PATCH /api/admin/users/{userID}/role", s.handleAdminChangeRole)
	s.mux.HandleFunc("GET /api/admin/announcements", s.handleAdminAnnouncementList)
	s.mux.HandleFunc("POST /api/admin/announcements", s.handleAdminAnnouncementCreate)
	s.mux.HandleFunc("PATCH /api/admin/announcements/{announcementID}", s.handleAdminAnnouncementUpdate)
	s.mux.HandleFunc("POST /api/admin/announcements/{announcementID}/publish", s.handleAdminAnnouncementPublish)
	s.mux.HandleFunc("POST /api/admin/announcements/{announcementID}/unpublish", s.handleAdminAnnouncementUnpublish)
	s.mux.HandleFunc("GET /api/admin/audit-log", s.handleAdminAuditLog)
	s.mux.HandleFunc("POST /api/admin/recommendations/refresh-neighbors", s.handleAdminRefreshRecommendationNeighbors)
	s.mux.HandleFunc("GET /api/recommendations/browse", s.handleRecommendationBrowse)
	s.mux.HandleFunc("POST /api/recommendations/events", s.handleRecommendationEvent)
	s.mux.HandleFunc("POST /api/recommendations/events/batch", s.handleRecommendationEventBatch)
	s.mux.HandleFunc("GET /api/seo/render", s.handleSEORender)
	s.mux.HandleFunc("GET /robots.txt", s.handleRobotsTxt)
	s.mux.HandleFunc("GET /sitemap_index.xml", s.handleSitemapIndex)
	s.mux.HandleFunc("GET /{seoFile}", s.handleSEOFile)
	s.mux.HandleFunc("POST /api/profile-media/upload", s.handleProfileMediaUpload)
	s.mux.HandleFunc("POST /api/profile-media/complete", s.handleProfileMediaComplete)
	s.mux.HandleFunc("GET /api/users/{username}/library", s.handleUserLibraryList)
	s.mux.HandleFunc("GET /api/users/{username}/library/counts", s.handleUserLibraryCounts)
	s.mux.HandleFunc("GET /api/users/{username}/library/page", s.handleUserLibraryPage)
	s.mux.HandleFunc("GET /api/library/airing-soon", s.handleLibraryAiringSoon)
	s.mux.HandleFunc("POST /api/library/import", s.handleLibraryImport)
	s.mux.HandleFunc("GET /api/library/calendar-feed", s.handleCalendarFeedStatus)
	s.mux.HandleFunc("POST /api/library/calendar-feed", s.handleCalendarFeedCreate)
	s.mux.HandleFunc("DELETE /api/library/calendar-feed", s.handleCalendarFeedDisable)
	s.mux.HandleFunc("GET /api/calendar/{file}", s.handleCalendarFeed)
	s.mux.HandleFunc("GET /api/library/{mediaType}/{tmdbID}", s.handleLibraryGetItem)
	s.mux.HandleFunc("GET /api/library/{mediaType}/{tmdbID}/following", s.handleLibraryFollowingStatuses)
	s.mux.HandleFunc("PUT /api/library/{mediaType}/{tmdbID}", s.handleLibraryUpsertItem)
	s.mux.HandleFunc("DELETE /api/library/{mediaType}/{tmdbID}", s.handleLibraryDeleteItem)
	s.mux.HandleFunc("POST /api/library/{mediaType}/{tmdbID}/favorite", s.handleLibraryToggleFavorite)
	s.mux.HandleFunc("POST /api/library/{mediaType}/{tmdbID}/rewatches", s.handleLibraryLogMovieRewatch)
	s.mux.HandleFunc("POST /api/library/{mediaType}/{tmdbID}/mark-next-episode", s.handleLibraryMarkNextEpisode)
	s.mux.HandleFunc("GET /api/library/{mediaType}/{tmdbID}/next-episode", s.handleLibraryPeekNextEpisode)
	s.mux.HandleFunc("GET /api/library/{mediaType}/{tmdbID}/episodes", s.handleLibraryGetEpisodeProgress)
	s.mux.HandleFunc("PUT /api/library/{mediaType}/{tmdbID}/episodes/{seasonNumber}", s.handleLibrarySetEpisodeWatchedBatch)
	s.mux.HandleFunc("PUT /api/library/{mediaType}/{tmdbID}/episodes/{seasonNumber}/{episodeNumber}", s.handleLibrarySetEpisodeWatched)
	s.mux.HandleFunc("GET /api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}", s.handleLibraryGetSeasonEntry)
	s.mux.HandleFunc("PUT /api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}", s.handleLibraryUpsertSeasonEntry)
	s.mux.HandleFunc("GET /api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}/rewatch", s.handleLibraryGetSeasonRewatch)
	s.mux.HandleFunc("POST /api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}/rewatch/start", s.handleLibraryStartSeasonRewatch)
	s.mux.HandleFunc("PUT /api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}/rewatch/episodes/{episodeNumber}", s.handleLibrarySetRewatchEpisode)
	s.mux.HandleFunc("PUT /api/library/{mediaType}/{tmdbID}/seasons/{seasonNumber}/rewatch/episodes", s.handleLibrarySetRewatchEpisodeBatch)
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

func (s *Server) requireApp() App {
	if s.config.App == nil {
		panic("httpapi: ServerConfig.App is required for auth routes")
	}
	return s.config.App
}

func (s *Server) requireCatalog() CatalogApp {
	if s.config.Catalog == nil {
		panic("httpapi: ServerConfig.Catalog is required for catalog routes")
	}
	return s.config.Catalog
}

func (s *Server) requireLibrary() LibraryApp {
	if s.config.Library == nil {
		panic("httpapi: ServerConfig.Library is required for library routes")
	}
	return s.config.Library
}

func (s *Server) requireReviews() ReviewApp {
	if s.config.Reviews == nil {
		panic("httpapi: ServerConfig.Reviews is required for review routes")
	}
	return s.config.Reviews
}

func (s *Server) requireCollections() CollectionApp {
	if s.config.Collections == nil {
		panic("httpapi: ServerConfig.Collections is required for collection routes")
	}
	return s.config.Collections
}

func (s *Server) requireNotifications() NotificationApp {
	if s.config.Notifications == nil {
		panic("httpapi: ServerConfig.Notifications is required for notification routes")
	}
	return s.config.Notifications
}

func (s *Server) requireFeed() FeedApp {
	if s.config.Feed == nil {
		panic("httpapi: ServerConfig.Feed is required for feed routes")
	}
	return s.config.Feed
}

func (s *Server) requireReports() ReportApp {
	if s.config.Reports == nil {
		panic("httpapi: ServerConfig.Reports is required for report routes")
	}
	return s.config.Reports
}

func (s *Server) requireAnnouncements() AnnouncementApp {
	if s.config.Announcements == nil {
		panic("httpapi: ServerConfig.Announcements is required for announcement routes")
	}
	return s.config.Announcements
}

func (s *Server) requireModeration() ModerationApp {
	if s.config.Moderation == nil {
		panic("httpapi: ServerConfig.Moderation is required for moderation routes")
	}
	return s.config.Moderation
}

func (s *Server) requireAdmin() AdminApp {
	if s.config.Admin == nil {
		panic("httpapi: ServerConfig.Admin is required for admin routes")
	}
	return s.config.Admin
}

func (s *Server) requireRecommendations() RecommendationApp {
	if s.config.Recommendations == nil {
		panic("httpapi: ServerConfig.Recommendations is required for recommendation routes")
	}
	return s.config.Recommendations
}

func (s *Server) requireSEO() SEOApp {
	if s.config.SEO == nil {
		panic("httpapi: ServerConfig.SEO is required for SEO routes")
	}
	return s.config.SEO
}

func (s *Server) requireProfileMedia() ProfileMediaApp {
	if s.config.ProfileMedia == nil {
		panic("httpapi: ServerConfig.ProfileMedia is required for profile media routes")
	}
	return s.config.ProfileMedia
}

func (s *Server) requireAuthenticatedUser(w http.ResponseWriter, r *http.Request) (AuthUser, bool) {
	token := s.readSessionCookie(r)
	user, err := s.requireApp().Me(r.Context(), token)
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

func (s *Server) viewerIDOrNil(r *http.Request) *string {
	token := s.readSessionCookie(r)
	if token == "" {
		return nil
	}
	user, err := s.requireApp().Me(r.Context(), token)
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
	user, err := s.requireApp().PublicUserByUsername(r.Context(), r.PathValue("username"))
	if err != nil {
		writeError(w, err)
		return AuthUser{}, false
	}
	return user, true
}

func queryString(r *http.Request, name string, fallback string) string {
	value := r.URL.Query().Get(name)
	if value == "" {
		return fallback
	}
	return value
}

func queryInt(r *http.Request, name string, fallback int) int {
	value := r.URL.Query().Get(name)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func queryOptionalInt(r *http.Request, name string) *int {
	value := r.URL.Query().Get(name)
	if value == "" {
		return nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return nil
	}
	return &parsed
}

func queryOptionalInt64(r *http.Request, name string) *int64 {
	value := r.URL.Query().Get(name)
	if value == "" {
		return nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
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

func pathIntValue(r *http.Request, name string) int {
	parsed, _ := strconv.Atoi(r.PathValue(name))
	return parsed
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
	if payload == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(payload)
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
	var httpErr HTTPError
	if !errors.As(err, &httpErr) {
		var external interface {
			HTTPStatus() int
			HTTPMessage() string
		}
		if errors.As(err, &external) {
			httpErr = NewHTTPError(external.HTTPStatus(), external.HTTPMessage())
		} else {
			httpErr = NewHTTPError(http.StatusInternalServerError, "Unexpected server error")
		}
	}
	if httpErr.Status >= http.StatusInternalServerError {
		logServerError(w, httpErr.Status, err)
	}
	writeHTTPError(w, httpErr)
}

func writeHTTPError(w http.ResponseWriter, httpErr HTTPError) {
	writeJSON(w, httpErr.Status, map[string]any{
		"status":    httpErr.Status,
		"error":     http.StatusText(httpErr.Status),
		"message":   httpErr.Message,
		"timestamp": time.Now().Format(time.RFC3339Nano),
	})
}
