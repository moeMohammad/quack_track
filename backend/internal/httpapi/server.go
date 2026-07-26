package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"quacktrack/backend/internal/admin"
	"quacktrack/backend/internal/announcements"
	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/collections"
	"quacktrack/backend/internal/feed"
	"quacktrack/backend/internal/library"
	"quacktrack/backend/internal/moderation"
	"quacktrack/backend/internal/notifications"
	"quacktrack/backend/internal/profilemedia"
	"quacktrack/backend/internal/recommendations"
	"quacktrack/backend/internal/reports"
	"quacktrack/backend/internal/reviews"
	"quacktrack/backend/internal/seo"
)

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
	config      ServerConfig
	mux         *http.ServeMux
	limits      *rateLimiter
	redisLimits RateLimiter
}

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
}

type CatalogApp interface {
	SearchMulti(context.Context, string, int) (catalog.PagedResponse[catalog.SearchResult], error)
	Trending(context.Context, string, string, int) (catalog.PagedResponse[catalog.MediaSummary], error)
	Discover(context.Context, string, string, *int, *int, int) (catalog.PagedResponse[catalog.MediaSummary], error)
	MediaDetail(context.Context, string, int) (catalog.MediaDetail, error)
	WatchProviders(context.Context, string, int, string) (catalog.WatchProviders, error)
	SpecialsDetail(context.Context, int) (catalog.MediaDetail, error)
	SeasonEpisodes(context.Context, string, int, int) ([]catalog.SeasonEpisode, error)
	SeasonEpisode(context.Context, string, int, int, int) (catalog.EpisodeDetail, error)
	PersonDetail(context.Context, int) (catalog.PersonDetail, error)
}

type LibraryApp interface {
	GetItem(context.Context, string, string, int64, string) (library.ItemResponse, error)
	UpsertItem(context.Context, string, string, int64, string, library.UpsertItemRequest) (library.ItemResponse, error)
	DeleteItem(context.Context, string, string, int64, string) error
	ToggleFavorite(context.Context, string, string, int64, string) (library.FavoriteResponse, error)
	LogMovieRewatch(context.Context, string, string, int64) (library.RewatchPassResponse, error)
	AiringSoon(context.Context, string) ([]library.AiringSoonResponse, error)
	ListForUser(context.Context, string, string, string) ([]library.LibraryItemDetailResponse, error)
	CountsForUser(context.Context, string, string) (library.LibraryStatusCountsResponse, error)
	PageForUser(context.Context, string, string, string, string, string, int, int) (library.PagedResponse[library.LibraryItemDetailResponse], error)
	GetEpisodeProgress(context.Context, string, string, int64, int, string) (library.EpisodeProgressResponse, error)
	SetEpisodeWatched(context.Context, string, string, int64, int, int, string, library.EpisodeProgressRequest) (library.EpisodeProgressEntry, error)
	SetEpisodeWatchedBatch(context.Context, string, string, int64, int, string, library.EpisodeProgressBatchRequest) (library.EpisodeProgressBatchResponse, error)
	GetSeasonEntry(context.Context, string, string, int64, int, string) (library.SeasonEntryResponse, error)
	UpsertSeasonEntry(context.Context, string, string, int64, int, string, library.SeasonEntryRequest) (library.SeasonEntryResponse, error)
	PeekNextEpisode(context.Context, string, string, int64, string) (library.NextEpisodeInfoResponse, error)
	MarkNextEpisode(context.Context, string, string, int64, string) (library.EpisodeProgressEntry, bool, error)
	GetSeasonRewatch(context.Context, string, string, int64, int, string) (library.RewatchProgressResponse, error)
	StartSeasonRewatch(context.Context, string, string, int64, int, string) (library.RewatchProgressResponse, error)
	SetRewatchEpisodeWatched(context.Context, string, string, int64, int, int, string, library.EpisodeProgressRequest) (library.RewatchEpisodeProgressEntry, error)
	SetRewatchEpisodeWatchedBatch(context.Context, string, string, int64, int, string, library.EpisodeProgressBatchRequest) (library.RewatchEpisodeProgressBatchResponse, error)
}

type ReviewApp interface {
	ListReviews(context.Context, *string, string, int64, string, string, *int, *int, string, int, int) (reviews.PagedResponse[reviews.ReviewResponse], error)
	UpsertReview(context.Context, string, string, int64, string, string, *int, *int, reviews.CreateReviewRequest) (reviews.ReviewResponse, error)
	GetReview(context.Context, *string, string) (reviews.ReviewResponse, error)
	VoteReview(context.Context, string, string, string) (reviews.ReviewResponse, error)
	ClearVote(context.Context, string, string) error
	ListUserReviews(context.Context, *string, string, int, int) (reviews.PagedResponse[reviews.ReviewResponse], error)
}

type CollectionApp interface {
	ListUserCollections(context.Context, string, *string) ([]collections.CollectionSummaryResponse, error)
	GetUserCollection(context.Context, string, string, *string) (collections.CollectionDetailResponse, error)
	ListCurrentUserCollections(context.Context, string, string, *int64, string) ([]collections.CollectionSummaryResponse, error)
	CreateCollection(context.Context, string, collections.CreateCollectionRequest) (collections.CollectionSummaryResponse, error)
	UpdateCollection(context.Context, string, string, collections.UpdateCollectionRequest) (collections.CollectionSummaryResponse, error)
	DeleteCollection(context.Context, string, string) error
	AddItem(context.Context, string, string, collections.AddCollectionItemRequest) (collections.CollectionItemResponse, error)
	RemoveItem(context.Context, string, string, string) error
	ReorderItems(context.Context, string, string, collections.ReorderCollectionItemsRequest) (collections.CollectionDetailResponse, error)
}

type NotificationApp interface {
	ListNotifications(context.Context, string, int, int) (notifications.PageResponse, error)
	UnreadCount(context.Context, string) (notifications.UnreadCountResponse, error)
	MarkRead(context.Context, string, string) error
	MarkAllRead(context.Context, string) error
}

type FeedApp interface {
	ListFeed(context.Context, *string, string, int, int, string) (feed.PagedResponse[feed.FeedItemResponse], error)
	CreatePost(context.Context, string, feed.CreatePostRequest) (feed.FeedItemResponse, error)
	GetPost(context.Context, *string, string) (feed.FeedItemResponse, error)
	LikePost(context.Context, string, string) (feed.FeedItemResponse, error)
	UnlikePost(context.Context, string, string) (feed.FeedItemResponse, error)
	ListComments(context.Context, string, int, int, string) (feed.PagedResponse[feed.PostCommentResponse], error)
	CreateComment(context.Context, string, string, feed.CreateCommentRequest) (feed.PostCommentResponse, error)
}

type ReportApp interface {
	Report(context.Context, string, reports.CreateReportRequest) error
}

type AnnouncementApp interface {
	Active(context.Context, string) ([]announcements.Response, error)
	ListAll(context.Context) ([]announcements.Response, error)
	Create(context.Context, string, announcements.Request) (announcements.Response, error)
	Update(context.Context, string, string, announcements.Request) (announcements.Response, error)
	Publish(context.Context, string, string) (announcements.Response, error)
	Unpublish(context.Context, string, string) (announcements.Response, error)
}

type ModerationApp interface {
	DeletePost(context.Context, string, string, string, moderation.ActionRequest) error
	DeleteReview(context.Context, string, string, string, moderation.ActionRequest) error
}

type AdminApp interface {
	Stats(context.Context, string) (admin.StatsResponse, error)
	ActionReportGroup(context.Context, string, string, admin.ReportGroupActionRequest) error
	LookupUser(context.Context, string, string) (admin.UserDetailResponse, error)
	WarnUser(context.Context, string, string, string, string) error
	SuspendUser(context.Context, string, string, string, string, *time.Time) error
	BanUser(context.Context, string, string, string, string) error
	ClearRestriction(context.Context, string, string, string, string) error
	AnonymizeAfterBan(context.Context, string, string, string, string) error
	ChangeRole(context.Context, string, string, string, string, string) error
	ReportGroups(context.Context, string, string, int, int) (admin.PagedResponse[admin.ReportGroupResponse], error)
	AuditLog(context.Context, string, string, string, int, int) (admin.PagedResponse[admin.AuditLogResponse], error)
	RefreshRecommendationNeighbors(context.Context, string, string) (admin.RecommendationNeighborsRefreshResponse, error)
}

type RecommendationApp interface {
	Browse(context.Context, string) (recommendations.BrowseResponse, error)
	RecordEvent(context.Context, string, recommendations.RecommendationEventRequest) error
}

type SEOApp interface {
	CacheSeconds() int64
	RobotsTxt() string
	SitemapIndex(context.Context) (string, error)
	MediaSitemap(context.Context, string, int) (string, error)
	UserSitemap(context.Context, int) (string, error)
	RenderForPath(context.Context, string) (seo.RenderResponse, error)
}

type ProfileMediaApp interface {
	CreateUpload(context.Context, string, profilemedia.CreateUploadRequest) (profilemedia.UploadResponse, error)
	CompleteUpload(context.Context, string, profilemedia.CompleteUploadRequest) (profilemedia.User, error)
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
			log.Printf("ERROR rate limit: invalid redis URL, using in-memory limiter: %v", err)
		} else {
			server.redisLimits = redisLimits
		}
	}
	server.routes()
	return server
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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
	s.mux.ServeHTTP(w, r)
}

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
	if isPublicCatalogRequest(r) {
		w.Header().Set("Cache-Control", "public, max-age=60, s-maxage=300, stale-while-revalidate=600")
		w.Header().Set("Vary", "Accept-Encoding")
		w.Header().Set("Expires", time.Now().Add(time.Minute).UTC().Format(http.TimeFormat))
		w.Header().Set("Pragma", "")
		return
	}
	w.Header().Set("Cache-Control", "no-cache, no-store, max-age=0, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
}

func isPublicCatalogRequest(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	path := r.URL.Path
	if strings.HasPrefix(path, "/api/search/") || strings.HasPrefix(path, "/api/people/") {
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
	s.mux.HandleFunc("GET /api/library/{mediaType}/{tmdbID}", s.handleLibraryGetItem)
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

func (s *Server) handleSearchMulti(w http.ResponseWriter, r *http.Request) {
	page := queryInt(r, "page", 1)
	response, err := s.requireCatalog().SearchMulti(r.Context(), r.URL.Query().Get("q"), page)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleTrending(w http.ResponseWriter, r *http.Request) {
	mediaType := queryString(r, "type", "all")
	if mediaType == "all" {
		mediaType = "movie"
	}
	response, err := s.requireCatalog().Trending(r.Context(), mediaType, queryString(r, "window", "week"), queryInt(r, "page", 1))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleDiscover(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireCatalog().Discover(
		r.Context(),
		r.URL.Query().Get("type"),
		queryString(r, "sort", "popularity.desc"),
		queryOptionalInt(r, "genre"),
		queryOptionalInt(r, "year"),
		queryInt(r, "page", 1),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleMediaDetail(w http.ResponseWriter, r *http.Request) {
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireCatalog().MediaDetail(r.Context(), r.PathValue("mediaType"), tmdbID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleWatchProviders(w http.ResponseWriter, r *http.Request) {
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	mediaType := r.PathValue("mediaType")
	if mediaType != "movie" && mediaType != "tv" {
		writeError(w, NewHTTPError(http.StatusBadRequest, "mediaType must be movie or tv"))
		return
	}
	response, err := s.requireCatalog().WatchProviders(r.Context(), mediaType, tmdbID, s.watchRegion(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleSpecialsDetail(w http.ResponseWriter, r *http.Request) {
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireCatalog().SpecialsDetail(r.Context(), tmdbID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleSeasonEpisodes(w http.ResponseWriter, r *http.Request) {
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireCatalog().SeasonEpisodes(r.Context(), r.PathValue("mediaType"), tmdbID, queryInt(r, "season", 0))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleSeasonEpisode(w http.ResponseWriter, r *http.Request) {
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	seasonNumber, ok := pathInt(w, r, "seasonNumber")
	if !ok {
		return
	}
	episodeNumber, ok := pathInt(w, r, "episodeNumber")
	if !ok {
		return
	}
	response, err := s.requireCatalog().SeasonEpisode(r.Context(), r.PathValue("mediaType"), tmdbID, seasonNumber, episodeNumber)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handlePersonDetail(w http.ResponseWriter, r *http.Request) {
	personID, ok := pathInt(w, r, "personID")
	if !ok {
		return
	}
	response, err := s.requireCatalog().PersonDetail(r.Context(), personID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleReviewList(w http.ResponseWriter, r *http.Request) {
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireReviews().ListReviews(
		r.Context(),
		s.viewerIDOrNil(r),
		r.PathValue("mediaType"),
		int64(tmdbID),
		queryString(r, "variant", "main"),
		queryString(r, "target", "media"),
		queryOptionalInt(r, "season"),
		queryOptionalInt(r, "episode"),
		queryString(r, "sort", "top"),
		queryInt(r, "page", 0),
		queryInt(r, "size", 20),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleReviewUpsert(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	var request reviews.CreateReviewRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireReviews().UpsertReview(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		queryString(r, "variant", "main"),
		queryString(r, "target", "media"),
		queryOptionalInt(r, "season"),
		queryOptionalInt(r, "episode"),
		request,
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleReviewGet(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireReviews().GetReview(r.Context(), s.viewerIDOrNil(r), r.PathValue("reviewID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleReviewDelete(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request moderation.ActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireModeration().DeleteReview(r.Context(), user.ID, user.Role, r.PathValue("reviewID"), request); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleReviewVote(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request reviews.ReviewVoteRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireReviews().VoteReview(r.Context(), user.ID, r.PathValue("reviewID"), request.Vote)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleReviewClearVote(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	if err := s.requireReviews().ClearVote(r.Context(), user.ID, r.PathValue("reviewID")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUserSearch(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireApp().SearchUsers(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserProfile(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireApp().GetProfile(r.Context(), r.PathValue("username"), s.viewerIDOrNil(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserFollowing(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireApp().ListFollowing(r.Context(), r.PathValue("username"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserFollowers(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireApp().ListFollowers(r.Context(), r.PathValue("username"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserFollow(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireApp().Follow(r.Context(), r.PathValue("username"), user.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserUnfollow(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireApp().Unfollow(r.Context(), r.PathValue("username"), user.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserCollections(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireCollections().ListUserCollections(r.Context(), r.PathValue("username"), s.viewerIDOrNil(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserCollectionDetail(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireCollections().GetUserCollection(r.Context(), r.PathValue("username"), r.PathValue("slug"), s.viewerIDOrNil(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleCollectionListMine(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireCollections().ListCurrentUserCollections(
		r.Context(),
		user.ID,
		r.URL.Query().Get("mediaType"),
		queryOptionalInt64(r, "tmdbId"),
		queryString(r, "mediaVariant", "main"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleCollectionCreate(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request collections.CreateCollectionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireCollections().CreateCollection(r.Context(), user.ID, request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, response)
}

func (s *Server) handleCollectionUpdate(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request collections.UpdateCollectionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireCollections().UpdateCollection(r.Context(), user.ID, r.PathValue("collectionID"), request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleCollectionDelete(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	if err := s.requireCollections().DeleteCollection(r.Context(), user.ID, r.PathValue("collectionID")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCollectionAddItem(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request collections.AddCollectionItemRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireCollections().AddItem(r.Context(), user.ID, r.PathValue("collectionID"), request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleCollectionRemoveItem(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	if err := s.requireCollections().RemoveItem(r.Context(), user.ID, r.PathValue("collectionID"), r.PathValue("itemID")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCollectionReorderItems(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request collections.ReorderCollectionItemsRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireCollections().ReorderItems(r.Context(), user.ID, r.PathValue("collectionID"), request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleNotificationList(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireNotifications().ListNotifications(
		r.Context(),
		user.ID,
		queryInt(r, "page", 0),
		queryInt(r, "size", 10),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleNotificationUnreadCount(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireNotifications().UnreadCount(r.Context(), user.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleNotificationMarkRead(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	if err := s.requireNotifications().MarkRead(r.Context(), user.ID, r.PathValue("notificationID")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleNotificationMarkAllRead(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	if err := s.requireNotifications().MarkAllRead(r.Context(), user.ID); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleFeedList(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireFeed().ListFeed(
		r.Context(),
		s.viewerIDOrNil(r),
		queryString(r, "scope", "following"),
		queryInt(r, "page", 0),
		queryInt(r, "size", 20),
		r.URL.Query().Get("types"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleFeedCreatePost(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request feed.CreatePostRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireFeed().CreatePost(r.Context(), user.ID, request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, response)
}

func (s *Server) handlePostGet(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireFeed().GetPost(r.Context(), s.viewerIDOrNil(r), r.PathValue("postID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handlePostDelete(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request moderation.ActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireModeration().DeletePost(r.Context(), user.ID, user.Role, r.PathValue("postID"), request); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handlePostLike(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireFeed().LikePost(r.Context(), user.ID, r.PathValue("postID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handlePostUnlike(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireFeed().UnlikePost(r.Context(), user.ID, r.PathValue("postID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handlePostComments(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireFeed().ListComments(
		r.Context(),
		r.PathValue("postID"),
		queryInt(r, "page", 0),
		queryInt(r, "size", 20),
		queryString(r, "sort", "oldest"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handlePostCreateComment(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request feed.CreateCommentRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireFeed().CreateComment(r.Context(), user.ID, r.PathValue("postID"), request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, response)
}

func (s *Server) handleReportCreate(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request reports.CreateReportRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireReports().Report(r.Context(), user.ID, request); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAnnouncementActive(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireAnnouncements().Active(r.Context(), r.URL.Query().Get("placement"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAdminStats(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdminUser(w, r); !ok {
		return
	}
	response, err := s.requireAdmin().Stats(r.Context(), r.URL.Query().Get("period"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAdminRefreshRecommendationNeighbors(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireAdmin().RefreshRecommendationNeighbors(r.Context(), user.ID, user.Role)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAdminReportGroupAction(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	var request admin.ReportGroupActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireAdmin().ActionReportGroup(r.Context(), user.ID, user.Role, request); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminUserLookup(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireAdmin().LookupUser(r.Context(), r.URL.Query().Get("identifier"), user.Role)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAdminWarnUser(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	var request admin.UserActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireAdmin().WarnUser(r.Context(), user.ID, user.Role, r.PathValue("userID"), request.Reason); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminSuspendUser(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	var request admin.UserActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireAdmin().SuspendUser(r.Context(), user.ID, user.Role, r.PathValue("userID"), request.Reason, request.SuspendedUntil); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminBanUser(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	var request admin.UserActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireAdmin().BanUser(r.Context(), user.ID, user.Role, r.PathValue("userID"), request.Reason); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminClearRestriction(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	var request admin.UserActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireAdmin().ClearRestriction(r.Context(), user.ID, user.Role, r.PathValue("userID"), request.Reason); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminAnonymizeAfterBan(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	var request admin.UserActionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireAdmin().AnonymizeAfterBan(r.Context(), user.ID, user.Role, r.PathValue("userID"), request.Reason); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminChangeRole(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireOwnerUser(w, r)
	if !ok {
		return
	}
	var request admin.RoleChangeRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireAdmin().ChangeRole(r.Context(), user.ID, user.Role, r.PathValue("userID"), request.Role, request.Reason); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminAnnouncementList(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdminUser(w, r); !ok {
		return
	}
	response, err := s.requireAnnouncements().ListAll(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAdminAnnouncementCreate(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	var request announcements.Request
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireAnnouncements().Create(r.Context(), user.ID, request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, response)
}

func (s *Server) handleAdminAnnouncementUpdate(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	var request announcements.Request
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireAnnouncements().Update(r.Context(), user.ID, r.PathValue("announcementID"), request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAdminAnnouncementPublish(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireAnnouncements().Publish(r.Context(), user.ID, r.PathValue("announcementID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAdminAnnouncementUnpublish(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireAnnouncements().Unpublish(r.Context(), user.ID, r.PathValue("announcementID"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAdminReportGroups(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdminUser(w, r); !ok {
		return
	}
	response, err := s.requireAdmin().ReportGroups(
		r.Context(),
		r.URL.Query().Get("status"),
		r.URL.Query().Get("targetType"),
		queryInt(r, "page", 0),
		queryInt(r, "size", 20),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAdminAuditLog(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAdminUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireAdmin().AuditLog(
		r.Context(),
		user.Role,
		r.URL.Query().Get("actionType"),
		r.URL.Query().Get("targetType"),
		queryInt(r, "page", 0),
		queryInt(r, "size", 25),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleRecommendationBrowse(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireRecommendations().Browse(r.Context(), user.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleRecommendationEvent(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request recommendations.RecommendationEventRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if err := s.requireRecommendations().RecordEvent(r.Context(), user.ID, request); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSEORender(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireSEO().RenderForPath(r.Context(), r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleRobotsTxt(w http.ResponseWriter, _ *http.Request) {
	s.writeCachedText(w, "text/plain; charset=utf-8", s.requireSEO().RobotsTxt())
}

func (s *Server) handleSitemapIndex(w http.ResponseWriter, r *http.Request) {
	body, err := s.requireSEO().SitemapIndex(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeCachedText(w, "application/xml; charset=utf-8", body)
}

func (s *Server) handleSEOFile(w http.ResponseWriter, r *http.Request) {
	file := r.PathValue("seoFile")
	switch {
	case strings.HasPrefix(file, "sitemap_movies_") && strings.HasSuffix(file, ".xml"):
		s.handleMediaSitemapFile(w, r, "movie", file, "sitemap_movies_")
	case strings.HasPrefix(file, "sitemap_tv_") && strings.HasSuffix(file, ".xml"):
		s.handleMediaSitemapFile(w, r, "tv", file, "sitemap_tv_")
	case strings.HasPrefix(file, "sitemap_users_") && strings.HasSuffix(file, ".xml"):
		page := sitemapPageFromFile(file, "sitemap_users_")
		body, err := s.requireSEO().UserSitemap(r.Context(), page)
		if err != nil {
			writeError(w, err)
			return
		}
		s.writeCachedText(w, "application/xml; charset=utf-8", body)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleMovieSitemap(w http.ResponseWriter, r *http.Request) {
	s.handleMediaSitemap(w, r, "movie")
}

func (s *Server) handleTVSitemap(w http.ResponseWriter, r *http.Request) {
	s.handleMediaSitemap(w, r, "tv")
}

func (s *Server) handleMediaSitemap(w http.ResponseWriter, r *http.Request, mediaType string) {
	body, err := s.requireSEO().MediaSitemap(r.Context(), mediaType, pathIntValue(r, "page"))
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeCachedText(w, "application/xml; charset=utf-8", body)
}

func (s *Server) handleMediaSitemapFile(w http.ResponseWriter, r *http.Request, mediaType string, file string, prefix string) {
	body, err := s.requireSEO().MediaSitemap(r.Context(), mediaType, sitemapPageFromFile(file, prefix))
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeCachedText(w, "application/xml; charset=utf-8", body)
}

func (s *Server) handleUserSitemap(w http.ResponseWriter, r *http.Request) {
	body, err := s.requireSEO().UserSitemap(r.Context(), pathIntValue(r, "page"))
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeCachedText(w, "application/xml; charset=utf-8", body)
}

func (s *Server) handleProfileMediaUpload(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request profilemedia.CreateUploadRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireProfileMedia().CreateUpload(r.Context(), user.ID, request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleProfileMediaComplete(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request profilemedia.CompleteUploadRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireProfileMedia().CompleteUpload(r.Context(), user.ID, request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserReviews(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.publicUser(w, r); !ok {
		return
	}
	response, err := s.requireReviews().ListUserReviews(
		r.Context(),
		s.viewerIDOrNil(r),
		r.PathValue("username"),
		queryInt(r, "page", 0),
		queryInt(r, "size", 20),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserLibraryList(w http.ResponseWriter, r *http.Request) {
	user, ok := s.publicUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireLibrary().ListForUser(
		r.Context(),
		user.ID,
		r.URL.Query().Get("mediaType"),
		r.URL.Query().Get("status"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserLibraryCounts(w http.ResponseWriter, r *http.Request) {
	user, ok := s.publicUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireLibrary().CountsForUser(
		r.Context(),
		user.ID,
		r.URL.Query().Get("mediaType"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserLibraryPage(w http.ResponseWriter, r *http.Request) {
	user, ok := s.publicUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireLibrary().PageForUser(
		r.Context(),
		user.ID,
		r.URL.Query().Get("mediaType"),
		r.URL.Query().Get("status"),
		queryString(r, "sort", "default"),
		queryString(r, "direction", "desc"),
		queryInt(r, "page", 0),
		queryInt(r, "size", 50),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryAiringSoon(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireLibrary().AiringSoon(r.Context(), user.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryGetItem(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireLibrary().GetItem(r.Context(), user.ID, r.PathValue("mediaType"), int64(tmdbID), queryString(r, "variant", "main"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryUpsertItem(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	var request library.UpsertItemRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireLibrary().UpsertItem(r.Context(), user.ID, r.PathValue("mediaType"), int64(tmdbID), queryString(r, "variant", "main"), request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryDeleteItem(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	if err := s.requireLibrary().DeleteItem(r.Context(), user.ID, r.PathValue("mediaType"), int64(tmdbID), queryString(r, "variant", "main")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleLibraryToggleFavorite(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireLibrary().ToggleFavorite(r.Context(), user.ID, r.PathValue("mediaType"), int64(tmdbID), queryString(r, "variant", "main"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryLogMovieRewatch(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireLibrary().LogMovieRewatch(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryPeekNextEpisode(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireLibrary().PeekNextEpisode(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		queryString(r, "variant", "main"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryMarkNextEpisode(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, marked, err := s.requireLibrary().MarkNextEpisode(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		queryString(r, "variant", "main"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	if !marked {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryGetEpisodeProgress(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireLibrary().GetEpisodeProgress(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		queryInt(r, "season", 0),
		queryString(r, "variant", "main"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibrarySetEpisodeWatched(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	seasonNumber, ok := pathInt(w, r, "seasonNumber")
	if !ok {
		return
	}
	episodeNumber, ok := pathInt(w, r, "episodeNumber")
	if !ok {
		return
	}
	var request library.EpisodeProgressRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireLibrary().SetEpisodeWatched(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		seasonNumber,
		episodeNumber,
		queryString(r, "variant", "main"),
		request,
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibrarySetEpisodeWatchedBatch(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	seasonNumber, ok := pathInt(w, r, "seasonNumber")
	if !ok {
		return
	}
	var request library.EpisodeProgressBatchRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireLibrary().SetEpisodeWatchedBatch(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		seasonNumber,
		queryString(r, "variant", "main"),
		request,
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryGetSeasonEntry(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	seasonNumber, ok := pathInt(w, r, "seasonNumber")
	if !ok {
		return
	}
	response, err := s.requireLibrary().GetSeasonEntry(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		seasonNumber,
		queryString(r, "variant", "main"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryUpsertSeasonEntry(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	seasonNumber, ok := pathInt(w, r, "seasonNumber")
	if !ok {
		return
	}
	var request library.SeasonEntryRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireLibrary().UpsertSeasonEntry(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		seasonNumber,
		queryString(r, "variant", "main"),
		request,
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryGetSeasonRewatch(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	seasonNumber, ok := pathInt(w, r, "seasonNumber")
	if !ok {
		return
	}
	response, err := s.requireLibrary().GetSeasonRewatch(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		seasonNumber,
		queryString(r, "variant", "main"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryStartSeasonRewatch(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	seasonNumber, ok := pathInt(w, r, "seasonNumber")
	if !ok {
		return
	}
	response, err := s.requireLibrary().StartSeasonRewatch(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		seasonNumber,
		queryString(r, "variant", "main"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibrarySetRewatchEpisode(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	seasonNumber, ok := pathInt(w, r, "seasonNumber")
	if !ok {
		return
	}
	episodeNumber, ok := pathInt(w, r, "episodeNumber")
	if !ok {
		return
	}
	var request library.EpisodeProgressRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireLibrary().SetRewatchEpisodeWatched(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		seasonNumber,
		episodeNumber,
		queryString(r, "variant", "main"),
		request,
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibrarySetRewatchEpisodeBatch(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	seasonNumber, ok := pathInt(w, r, "seasonNumber")
	if !ok {
		return
	}
	var request library.EpisodeProgressBatchRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireLibrary().SetRewatchEpisodeWatchedBatch(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		seasonNumber,
		queryString(r, "variant", "main"),
		request,
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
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
	user, err := s.requireApp().Me(r.Context(), s.readSessionCookie(r))
	if err != nil {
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

func sitemapPageFromFile(file string, prefix string) int {
	pagePart := strings.TrimSuffix(strings.TrimPrefix(file, prefix), ".xml")
	page, _ := strconv.Atoi(pagePart)
	return page
}

func (s *Server) writeCachedText(w http.ResponseWriter, contentType string, body string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age="+strconv.FormatInt(s.requireSEO().CacheSeconds(), 10))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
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
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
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
	writeJSON(w, httpErr.Status, map[string]any{
		"status":    httpErr.Status,
		"error":     http.StatusText(httpErr.Status),
		"message":   httpErr.Message,
		"timestamp": time.Now().Format(time.RFC3339Nano),
	})
}
