package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"quacktrack/backend/internal/admin"
	"quacktrack/backend/internal/announcements"
	"quacktrack/backend/internal/app"
	"quacktrack/backend/internal/calendar"
	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/collections"
	"quacktrack/backend/internal/config"
	"quacktrack/backend/internal/email"
	"quacktrack/backend/internal/feed"
	"quacktrack/backend/internal/httpapi"
	"quacktrack/backend/internal/library"
	"quacktrack/backend/internal/moderation"
	"quacktrack/backend/internal/notifications"
	"quacktrack/backend/internal/postgres"
	"quacktrack/backend/internal/profilemedia"
	"quacktrack/backend/internal/recommendations"
	"quacktrack/backend/internal/reports"
	"quacktrack/backend/internal/reviews"
	"quacktrack/backend/internal/seo"
)

// Cloud Run freezes idle instances and can stop them after a few minutes, so the
// purge runs soon after startup as well as hourly. Overlapping runs from several
// instances are harmless because each delete rechecks the ban.
const (
	banPurgeFirstRunDelay     = time.Minute
	banPurgeInterval          = time.Hour
	banPurgeTimeout           = 2 * time.Minute
	mediaRefreshFirstRunDelay = 2 * time.Minute
	mediaRefreshInterval      = 30 * time.Minute
	mediaRefreshTimeout       = 2 * time.Minute
	mediaRefreshStaleAfter    = 7 * 24 * time.Hour
	mediaRefreshBatchSize     = 40
)

func main() {
	slog.SetDefault(httpapi.NewLogger(os.Stderr))

	cfg, err := config.Load(defaultConfigPaths()...)
	if err != nil {
		fatal("load config", err)
	}
	if cfg.DatabaseURL == "" {
		fatal("load config", errors.New("database URL is required"))
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.Connect(ctx, cfg.DatabaseURL, cfg.DatabaseMaxConns)
	if err != nil {
		fatal("connect database", err)
	}
	defer pool.Close()

	store := postgres.New(pool)
	emailSender := app.EmailSender(app.NoopEmailSender{})
	moderationEmailSender := moderation.EmailSender(moderation.NoopEmailSender{})
	adminEmailSender := admin.EmailSender(admin.NoopEmailSender{})
	resendSender := email.NewResendSender(email.Config{
		APIKey:    cfg.ResendAPIKey,
		FromEmail: cfg.ResendFromEmail,
	})
	if resendSender.Enabled() {
		emailSender = resendSender
		moderationEmailSender = resendSender
		adminEmailSender = resendSender
	}
	profileStorage := profilemedia.StorageClient(profilemedia.DisabledStorage{})
	r2Config := profilemedia.R2Config{
		Endpoint:        cfg.ProfileMediaR2Endpoint,
		Region:          cfg.ProfileMediaR2Region,
		Bucket:          cfg.ProfileMediaR2Bucket,
		AccessKeyID:     cfg.ProfileMediaR2AccessKeyID,
		SecretAccessKey: cfg.ProfileMediaR2SecretAccessKey,
	}
	if profilemedia.R2Configured(r2Config) {
		r2Storage, err := profilemedia.NewR2Storage(r2Config)
		if err != nil {
			fatal("configure profile media R2 storage", err)
		}
		profileStorage = r2Storage
	}
	profileMediaService := profilemedia.NewService(profilemedia.Config{
		PublicBaseURL:       cfg.ProfileMediaPublicBaseURL,
		UploadExpirySeconds: cfg.ProfileMediaUploadExpirySeconds,
		AvatarMaxBytes:      cfg.ProfileMediaAvatarMaxBytes,
		BannerMaxBytes:      cfg.ProfileMediaBannerMaxBytes,
	}, store, profileStorage)
	service := app.NewService(app.ServiceConfig{
		PasswordPepper:                   cfg.PasswordPepper,
		SessionDays:                      cfg.SessionDays,
		PasswordResetFrontendBaseURL:     cfg.PasswordResetFrontendBaseURL,
		PasswordResetTokenMinutes:        cfg.PasswordResetTokenMinutes,
		EmailVerificationFrontendBaseURL: cfg.EmailVerificationFrontendBaseURL,
		EmailVerificationBackendBaseURL:  cfg.EmailVerificationBackendBaseURL,
		EmailVerificationTokenMinutes:    cfg.EmailVerificationTokenMinutes,
		EmailSender:                      emailSender,
		ProfileMedia:                     profileMediaService,
	}, store)
	catalogService := catalog.NewService(catalog.NewTMDBClient(catalog.TMDBClientConfig{
		BaseURL:         cfg.TMDBBaseURL,
		ReadAccessToken: cfg.TMDBReadAccessToken,
		Language:        cfg.TMDBLanguage,
	}, nil), catalog.WithCommunityStats(store), catalog.WithMediaCacheRefresher(store))
	libraryService := library.NewService(store, catalogService)
	reviewService := reviews.NewService(store, catalogService)
	collectionService := collections.NewService(store, catalogService)
	notificationService := notifications.NewService(store)
	feedService := feed.NewService(store)
	reportService := reports.NewService(store)
	announcementService := announcements.NewService(store)
	moderationService := moderation.NewService(store, moderation.Config{
		EmailSender:    moderationEmailSender,
		SuspensionDays: cfg.ModerationSuspensionDays,
		BanAppealDays:  cfg.ModerationBanAppealDays,
		SupportEmail:   cfg.ModerationSupportEmail,
	})
	adminService := admin.NewService(store, admin.Config{
		EmailSender:  adminEmailSender,
		SupportEmail: cfg.ModerationSupportEmail,
	})
	recommendationService := recommendations.NewService(store, recommendations.NewCatalogCandidateProvider(catalogService))
	seoService := seo.NewService(seo.Config{
		SiteURL:         cfg.SEOSiteURL,
		SitemapPageSize: cfg.SEOSitemapPageSize,
		CacheSeconds:    cfg.SEOCacheSeconds,
	}, store, seo.Dependencies{
		Catalog:     catalogService,
		Profiles:    seoProfileProvider{service: service},
		Reviews:     reviewService,
		Collections: collectionService,
	})
	apiServer := httpapi.NewServer(httpapi.ServerConfig{
			CSRFCookieName:                 cfg.CSRFCookieName,
			CSRFEnabled:                    cfg.CSRFEnabled,
			CSRFHeaderName:                 cfg.CSRFHeaderName,
			CSRFSameSite:                   cfg.CSRFSameSite,
			CSRFCookieSecure:               cfg.CSRFCookieSecure,
			SessionCookieName:              cfg.SessionCookieName,
			SessionSameSite:                cfg.SessionSameSite,
			SessionSecure:                  cfg.SessionCookieSecure,
			SessionDays:                    cfg.SessionDays,
			App:                            service,
			Catalog:                        catalogService,
			Library:                        libraryService,
			Calendar:                       calendar.NewService(store, libraryService, cfg.SEOSiteURL),
			Reviews:                        reviewService,
			Collections:                    collectionService,
			Notifications:                  notificationService,
			Feed:                           feedService,
			Reports:                        reportService,
			Announcements:                  announcementService,
			Moderation:                     moderationService,
			Admin:                          adminService,
			Recommendations:                recommendationService,
			SEO:                            seoService,
			ProfileMedia:                   profileMediaService,
			TrustForwardedHeaders:          cfg.TrustForwardedHeaders,
			TMDBWatchRegion:                cfg.TMDBWatchRegion,
			TMDBWatchRegionOverride:        cfg.TMDBWatchRegionOverride,
			HSTSEnabled:                    cfg.HSTSEnabled,
			HSTSMaxAgeSeconds:              cfg.HSTSMaxAgeSeconds,
			ContentSecurityPolicy:          cfg.ContentSecurityPolicy,
			PermissionsPolicy:              cfg.PermissionsPolicy,
			CORSAllowedOrigins:             cfg.CORSAllowedOrigins,
			RateLimitEnabled:               cfg.RateLimitEnabled,
			RateLimitLoginPermits:          cfg.RateLimitLoginPermits,
			RateLimitLoginWindowSeconds:    cfg.RateLimitLoginWindowSeconds,
			RateLimitRegisterPermits:       cfg.RateLimitRegisterPermits,
			RateLimitRegisterWindowSeconds: cfg.RateLimitRegisterWindowSeconds,
			RateLimitPasswordPermits:       cfg.RateLimitPasswordPermits,
			RateLimitPasswordWindowSeconds: cfg.RateLimitPasswordWindowSeconds,

			RateLimitResendVerificationPermits:       cfg.RateLimitResendVerificationPermits,
			RateLimitResendVerificationWindowSeconds: cfg.RateLimitResendVerificationWindowSeconds,

			RateLimitWritePermits:               cfg.RateLimitWritePermits,
			RateLimitWriteWindowSeconds:         cfg.RateLimitWriteWindowSeconds,
			RateLimitProfileUploadPermits:       cfg.RateLimitProfileUploadPermits,
			RateLimitProfileUploadWindowSeconds: cfg.RateLimitProfileUploadWindowSeconds,
			RateLimitAdminPermits:               cfg.RateLimitAdminPermits,
			RateLimitAdminWindowSeconds:         cfg.RateLimitAdminWindowSeconds,
			RedisEnabled:                        cfg.RedisEnabled,
			RedisURL:                            cfg.RedisURL,
			EmailVerificationFrontendBaseURL:    cfg.EmailVerificationFrontendBaseURL,
		})
	defer func() {
		_ = apiServer.Close()
	}()
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           apiServer,
		Protocols:         protocols,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go runPeriodically(ctx, banPurgeFirstRunDelay, banPurgeInterval, func(ctx context.Context) {
		liftExpiredSuspensions(ctx, service)
		purgeExpiredBans(ctx, service)
	})
	if cfg.TMDBReadAccessToken != "" {
		go runPeriodically(ctx, mediaRefreshFirstRunDelay, mediaRefreshInterval, func(ctx context.Context) {
			refreshStaleMedia(ctx, catalogService, store)
		})
	}

	go func() {
		slog.Info("quacktrack go backend listening", "addr", cfg.Addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fatal("listen", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown", "error", err)
	}
}

func liftExpiredSuspensions(ctx context.Context, service *app.Service) {
	ctx, cancel := context.WithTimeout(ctx, banPurgeTimeout)
	defer cancel()
	lifted, err := service.LiftExpiredSuspensions(ctx, time.Now().UTC())
	if lifted > 0 {
		slog.Info("lifted expired suspensions", "count", lifted)
	}
	if err != nil {
		slog.Error("lift expired suspensions", "error", err)
	}
}

func purgeExpiredBans(ctx context.Context, service *app.Service) {
	ctx, cancel := context.WithTimeout(ctx, banPurgeTimeout)
	defer cancel()
	purged, err := service.PurgeExpiredBans(ctx, time.Now().UTC())
	if purged > 0 {
		slog.Info("purged banned accounts past their appeal deadline", "count", purged)
	}
	if err != nil {
		slog.Error("purge banned accounts", "error", err)
	}
}

func refreshStaleMedia(ctx context.Context, service *catalog.Service, store catalog.StaleMediaStore) {
	ctx, cancel := context.WithTimeout(ctx, mediaRefreshTimeout)
	defer cancel()
	result, err := service.RefreshStaleMedia(ctx, store, mediaRefreshStaleAfter, mediaRefreshBatchSize)
	if result.Checked > 0 || result.NotFound > 0 || result.Failed > 0 {
		slog.Info(
			"refreshed stale media metadata",
			"checked", result.Checked,
			"posterUpdated", result.PosterUpdated,
			"notFound", result.NotFound,
			"failed", result.Failed,
		)
	}
	if err != nil {
		slog.Error("refresh stale media metadata", "error", err)
	}
}

// runPeriodically waits firstDelay, then runs task every interval until ctx ends.
func runPeriodically(ctx context.Context, firstDelay time.Duration, interval time.Duration, task func(context.Context)) {
	timer := time.NewTimer(firstDelay)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		task(ctx)
		timer.Reset(interval)
	}
}

func fatal(message string, err error) {
	slog.Error(message, "error", err)
	os.Exit(1)
}

func defaultConfigPaths() []string {
	return []string{".env", "backend/.env", "../backend/.env"}
}

type seoProfileProvider struct {
	service *app.Service
}

func (p seoProfileProvider) GetProfile(ctx context.Context, username string) (seo.Profile, error) {
	profile, err := p.service.GetProfile(ctx, username, nil)
	if err != nil {
		return seo.Profile{}, err
	}
	return seo.Profile{
		Username:       profile.Username,
		Bio:            profile.Bio,
		AvatarURL:      profile.AvatarURL,
		FollowersCount: profile.FollowersCount,
		FollowingCount: profile.FollowingCount,
		Visibility:     profile.Visibility,
		Stats: seo.ProfileStats{
			TotalShows:     profile.Stats.TotalShows,
			TotalMovies:    profile.Stats.TotalMovies,
			ReviewsWritten: profile.Stats.ReviewsWritten,
		},
	}, nil
}
