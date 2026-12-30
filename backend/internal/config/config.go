package config

import (
	"bufio"
	"bytes"
	"cmp"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	Addr                           string
	DatabaseURL                    string
	DatabaseMaxConns               int
	PasswordPepper                 string
	SessionCookieName              string
	SessionCookieSecure            bool
	SessionSameSite                string
	SessionDays                    int
	CSRFCookieName                 string
	CSRFEnabled                    bool
	CSRFCookieSecure               bool
	CSRFSameSite                   string
	CSRFHeaderName                 string
	TMDBReadAccessToken            string
	TMDBBaseURL                    string
	TMDBLanguage                   string
	TMDBWatchRegion                string
	TMDBWatchRegionOverride        bool
	TrustForwardedHeaders          bool
	OriginSecret                   string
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
	PasswordResetFrontendBaseURL        string
	PasswordResetTokenMinutes           int
	EmailVerificationFrontendBaseURL    string
	EmailVerificationBackendBaseURL     string
	EmailVerificationTokenMinutes       int
	ResendAPIKey                        string
	ResendFromEmail                     string
	SEOSiteURL                          string
	SEOSitemapPageSize                  int
	SEOCacheSeconds                     int64
	ProfileMediaPublicBaseURL           string
	ProfileMediaR2Endpoint              string
	ProfileMediaR2Region                string
	ProfileMediaR2Bucket                string
	ProfileMediaR2AccessKeyID           string
	ProfileMediaR2SecretAccessKey       string
	ProfileMediaUploadExpirySeconds     int64
	ProfileMediaAvatarMaxBytes          int64
	ProfileMediaBannerMaxBytes          int64
	ModerationSuspensionDays            int
	ModerationBanAppealDays             int
	ModerationSupportEmail              string
}

func Load(paths ...string) (Config, error) {
	values := map[string]string{}
	for _, path := range paths {
		bytes, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return Config{}, err
		}
		for key, value := range parseProperties(bytes) {
			values[key] = value
		}
	}
	for _, item := range os.Environ() {
		key, value, ok := strings.Cut(item, "=")
		if ok {
			values[key] = strings.TrimSpace(value)
		}
	}

	databaseURL := normalizeDatabaseURL(values["DATABASE_URL"])
	if databaseURL == "" && values["SPRING_DATASOURCE_URL"] != "" {
		var err error
		databaseURL, err = PostgresURLFromSpring(
			values["SPRING_DATASOURCE_URL"],
			values["SPRING_DATASOURCE_USERNAME"],
			values["SPRING_DATASOURCE_PASSWORD"],
		)
		if err != nil {
			return Config{}, err
		}
	}
	port := cmp.Or(values["PORT"], values["SERVER_PORT"], "8080")
	settings := settingReader{values: values}
	cfg := Config{
		Addr:                           ":" + port,
		DatabaseURL:                    databaseURL,
		DatabaseMaxConns:               settings.int("APP_DB_MAX_CONNS", 10),
		PasswordPepper:                 values["APP_AUTH_PASSWORD_PEPPER"],
		SessionCookieName:              cmp.Or(values["APP_AUTH_COOKIE_NAME"], "qt_session"),
		SessionCookieSecure:            settings.bool("APP_AUTH_COOKIE_SECURE", false),
		SessionSameSite:                cmp.Or(values["APP_AUTH_COOKIE_SAME_SITE"], "Lax"),
		SessionDays:                    settings.int("APP_AUTH_SESSION_DAYS", 7),
		CSRFCookieName:                 cmp.Or(values["APP_CSRF_COOKIE_NAME"], "qt_csrf"),
		CSRFEnabled:                    settings.bool("APP_CSRF_ENABLED", true),
		CSRFCookieSecure:               settings.bool("APP_CSRF_COOKIE_SECURE", false),
		CSRFSameSite:                   cmp.Or(values["APP_CSRF_COOKIE_SAME_SITE"], "Lax"),
		CSRFHeaderName:                 cmp.Or(values["APP_CSRF_HEADER_NAME"], "X-XSRF-TOKEN"),
		TMDBReadAccessToken:            cmp.Or(values["TMDB_READ_ACCESS_TOKEN"], values["TMDB_API_KEY"]),
		TMDBBaseURL:                    cmp.Or(values["TMDB_BASE_URL"], "https://api.themoviedb.org/3"),
		TMDBLanguage:                   cmp.Or(values["TMDB_LANGUAGE"], "en-US"),
		TMDBWatchRegion:                cmp.Or(values["TMDB_WATCH_REGION"], "US"),
		TMDBWatchRegionOverride:        settings.bool("TMDB_WATCH_REGION_OVERRIDE", false),
		TrustForwardedHeaders:          settings.bool("APP_TRUST_FORWARDED_HEADERS", false),
		OriginSecret:                   values["APP_ORIGIN_SECRET"],
		HSTSEnabled:                    settings.bool("APP_HSTS_ENABLED", false),
		HSTSMaxAgeSeconds:              int64(settings.int("APP_HSTS_MAX_AGE_SECONDS", 31536000)),
		ContentSecurityPolicy:          cmp.Or(values["APP_CONTENT_SECURITY_POLICY"], "default-src 'self'; base-uri 'self'; frame-ancestors 'none'; object-src 'none'; img-src 'self' https: data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self' https:; form-action 'self'"),
		PermissionsPolicy:              cmp.Or(values["APP_PERMISSIONS_POLICY"], "camera=(), microphone=(), geolocation=(), payment=(), usb=(), interest-cohort=()"),
		CORSAllowedOrigins:             stringList(cmp.Or(values["APP_CORS_ALLOWED_ORIGINS"], "http://localhost:5173,http://127.0.0.1:5173,http://localhost:4173,http://127.0.0.1:4173")),
		RateLimitEnabled:               settings.bool("APP_RATE_LIMIT_ENABLED", true),
		RateLimitLoginPermits:          settings.int("APP_RATE_LIMIT_LOGIN_PERMITS", 10),
		RateLimitLoginWindowSeconds:    settings.int("APP_RATE_LIMIT_LOGIN_WINDOW_SECONDS", 300),
		RateLimitRegisterPermits:       settings.int("APP_RATE_LIMIT_REGISTER_PERMITS", 5),
		RateLimitRegisterWindowSeconds: settings.int("APP_RATE_LIMIT_REGISTER_WINDOW_SECONDS", 300),
		RateLimitPasswordPermits:       settings.int("APP_RATE_LIMIT_PASSWORD_PERMITS", 5),
		RateLimitPasswordWindowSeconds: settings.int("APP_RATE_LIMIT_PASSWORD_WINDOW_SECONDS", 900),

		RateLimitResendVerificationPermits:       settings.int("APP_RATE_LIMIT_RESEND_VERIFICATION_PERMITS", 3),
		RateLimitResendVerificationWindowSeconds: settings.int("APP_RATE_LIMIT_RESEND_VERIFICATION_WINDOW_SECONDS", 900),

		RateLimitWritePermits:               settings.int("APP_RATE_LIMIT_WRITE_PERMITS", 60),
		RateLimitWriteWindowSeconds:         settings.int("APP_RATE_LIMIT_WRITE_WINDOW_SECONDS", 60),
		RateLimitProfileUploadPermits:       settings.int("APP_RATE_LIMIT_PROFILE_UPLOAD_PERMITS", 10),
		RateLimitProfileUploadWindowSeconds: settings.int("APP_RATE_LIMIT_PROFILE_UPLOAD_WINDOW_SECONDS", 300),
		RateLimitAdminPermits:               settings.int("APP_RATE_LIMIT_ADMIN_PERMITS", 120),
		RateLimitAdminWindowSeconds:         settings.int("APP_RATE_LIMIT_ADMIN_WINDOW_SECONDS", 60),
		RedisEnabled:                        settings.bool("APP_REDIS_ENABLED", false),
		RedisURL:                            values["UPSTASH_REDIS_URL"],
		PasswordResetFrontendBaseURL:        cmp.Or(values["APP_PASSWORD_RESET_FRONTEND_BASE_URL"], "http://localhost:5173"),
		PasswordResetTokenMinutes:           settings.int("APP_PASSWORD_RESET_TOKEN_MINUTES", 30),
		EmailVerificationFrontendBaseURL:    cmp.Or(values["APP_EMAIL_VERIFICATION_FRONTEND_BASE_URL"], "http://localhost:5173"),
		EmailVerificationBackendBaseURL:     cmp.Or(values["APP_EMAIL_VERIFICATION_BACKEND_BASE_URL"], "http://localhost:8080"),
		EmailVerificationTokenMinutes:       settings.int("APP_EMAIL_VERIFICATION_TOKEN_MINUTES", 60),
		ResendAPIKey:                        values["RESEND_API_KEY"],
		ResendFromEmail:                     values["RESEND_FROM_EMAIL"],
		SEOSiteURL:                          cmp.Or(values["APP_PUBLIC_SITE_URL"], "http://localhost:5173"),
		SEOSitemapPageSize:                  settings.int("APP_SEO_SITEMAP_PAGE_SIZE", 5000),
		SEOCacheSeconds:                     int64(settings.int("APP_SEO_CACHE_SECONDS", 3600)),
		ProfileMediaPublicBaseURL:           values["PROFILE_MEDIA_PUBLIC_BASE_URL"],
		ProfileMediaR2Endpoint:              values["PROFILE_MEDIA_R2_ENDPOINT"],
		ProfileMediaR2Region:                cmp.Or(values["PROFILE_MEDIA_R2_REGION"], "auto"),
		ProfileMediaR2Bucket:                values["PROFILE_MEDIA_R2_BUCKET"],
		ProfileMediaR2AccessKeyID:           values["PROFILE_MEDIA_R2_ACCESS_KEY_ID"],
		ProfileMediaR2SecretAccessKey:       values["PROFILE_MEDIA_R2_SECRET_ACCESS_KEY"],
		ProfileMediaUploadExpirySeconds:     int64(settings.int("PROFILE_MEDIA_UPLOAD_EXPIRY_SECONDS", 600)),
		ProfileMediaAvatarMaxBytes:          int64(settings.int("PROFILE_MEDIA_AVATAR_MAX_BYTES", 2*1024*1024)),
		ProfileMediaBannerMaxBytes:          int64(settings.int("PROFILE_MEDIA_BANNER_MAX_BYTES", 5*1024*1024)),
		ModerationSuspensionDays:            settings.int("APP_MODERATION_SUSPENSION_DAYS", 7),
		ModerationBanAppealDays:             settings.int("APP_MODERATION_BAN_APPEAL_DAYS", 30),
		ModerationSupportEmail:              cmp.Or(values["APP_MODERATION_SUPPORT_EMAIL"], "support@quacktrack.tv"),
	}
	if len(settings.invalid) > 0 {
		return Config{}, fmt.Errorf("settings must be true/false or a whole number: %s", strings.Join(settings.invalid, ", "))
	}
	return cfg, nil
}

func PostgresURLFromSpring(jdbcURL string, username string, password string) (string, error) {
	const prefix = "jdbc:"
	if !strings.HasPrefix(jdbcURL, prefix) {
		return "", fmt.Errorf("unsupported JDBC URL %q", jdbcURL)
	}
	parsed, err := url.Parse(strings.TrimPrefix(jdbcURL, prefix))
	if err != nil {
		return "", err
	}
	if parsed.Scheme != "postgresql" && parsed.Scheme != "postgres" {
		return "", fmt.Errorf("unsupported JDBC database scheme %q", parsed.Scheme)
	}
	parsed.Scheme = "postgres"
	if username != "" {
		parsed.User = url.UserPassword(username, password)
	}
	return parsed.String(), nil
}

func normalizeDatabaseURL(raw string) string {
	raw = strings.TrimSpace(raw)
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok || (scheme != "postgres" && scheme != "postgresql") {
		return raw
	}
	at := strings.LastIndex(rest, "@")
	if at < 0 {
		return raw
	}
	userInfo := rest[:at]
	hostAndPath := rest[at+1:]
	username, password, hasPassword := strings.Cut(userInfo, ":")
	if username == "" || hostAndPath == "" {
		return raw
	}
	username = unescapeURLUserComponent(username)
	if !hasPassword {
		return scheme + "://" + url.User(username).String() + "@" + hostAndPath
	}
	password = unescapeURLUserComponent(password)
	return scheme + "://" + url.UserPassword(username, password).String() + "@" + hostAndPath
}

func unescapeURLUserComponent(value string) string {
	decoded, err := url.PathUnescape(value)
	if err != nil {
		return value
	}
	return decoded
}

func parseProperties(contents []byte) map[string]string {
	values := map[string]string{}
	scanner := bufio.NewScanner(bytes.NewReader(contents))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		values[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return values
}

func stringList(value string) []string {
	parts := strings.Split(value, ",")
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			values = append(values, part)
		}
	}
	return values
}

// settingReader collects the names of settings it can't parse, so startup can
// stop instead of running on a default nobody chose.
type settingReader struct {
	values  map[string]string
	invalid []string
}

func (r *settingReader) bool(key string, fallback bool) bool {
	return readSetting(r, key, fallback, strconv.ParseBool)
}

func (r *settingReader) int(key string, fallback int) int {
	return readSetting(r, key, fallback, strconv.Atoi)
}

func readSetting[T any](r *settingReader, key string, fallback T, parse func(string) (T, error)) T {
	if r.values[key] == "" {
		return fallback
	}
	parsed, err := parse(r.values[key])
	if err != nil {
		r.invalid = append(r.invalid, key)
	}
	return parsed
}
