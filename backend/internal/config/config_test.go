package config

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPostgresURLFromSpringJDBCURL(t *testing.T) {
	got, err := PostgresURLFromSpring("jdbc:postgresql://localhost:54322/postgres?sslmode=disable", "postgres", "postgres")
	if err != nil {
		t.Fatalf("PostgresURLFromSpring() error = %v", err)
	}
	want := "postgres://postgres:postgres@localhost:54322/postgres?sslmode=disable"
	if got != want {
		t.Fatalf("PostgresURLFromSpring() = %q, want %q", got, want)
	}
}

func TestLoadPropertiesKeepsEmptyValues(t *testing.T) {
	values := parseProperties([]byte("APP_AUTH_COOKIE_DOMAIN=\nSERVER_PORT=8080\n# ignored\nAPP_AUTH_COOKIE_SECURE=false\n"))
	if got, ok := values["APP_AUTH_COOKIE_DOMAIN"]; !ok || got != "" {
		t.Fatalf("empty value = %q/%v, want present empty string", got, ok)
	}
	if values["SERVER_PORT"] != "8080" || values["APP_AUTH_COOKIE_SECURE"] != "false" {
		t.Fatalf("parsed values = %#v", values)
	}
}

func TestLoadReadsDatabaseMaxConns(t *testing.T) {
	cfg := loadEnv(t, "")
	if cfg.DatabaseMaxConns != 10 {
		t.Fatalf("default DatabaseMaxConns = %d, want 10", cfg.DatabaseMaxConns)
	}

	t.Setenv("APP_DB_MAX_CONNS", "6")
	cfg = loadEnv(t, "")
	if cfg.DatabaseMaxConns != 6 {
		t.Fatalf("DatabaseMaxConns = %d, want 6", cfg.DatabaseMaxConns)
	}
}

func TestLoadReadsTMDBConfig(t *testing.T) {
	cfg := loadEnv(t, "TMDB_READ_ACCESS_TOKEN=read-token\nTMDB_BASE_URL=https://tmdb.test/3\nTMDB_LANGUAGE=fr-FR\nRESEND_API_KEY=re_test\nRESEND_FROM_EMAIL=QuackTrack <noreply@quacktrack.test>\nPROFILE_MEDIA_R2_ENDPOINT=https://account.r2.cloudflarestorage.com\nPROFILE_MEDIA_R2_REGION=auto\nPROFILE_MEDIA_R2_BUCKET=quack-media\nPROFILE_MEDIA_R2_ACCESS_KEY_ID=access-key\nPROFILE_MEDIA_R2_SECRET_ACCESS_KEY=secret-key\n")

	if cfg.TMDBReadAccessToken != "read-token" {
		t.Fatalf("TMDBReadAccessToken = %q, want read-token", cfg.TMDBReadAccessToken)
	}
	if cfg.TMDBBaseURL != "https://tmdb.test/3" {
		t.Fatalf("TMDBBaseURL = %q, want https://tmdb.test/3", cfg.TMDBBaseURL)
	}
	if cfg.TMDBLanguage != "fr-FR" {
		t.Fatalf("TMDBLanguage = %q, want fr-FR", cfg.TMDBLanguage)
	}
	if cfg.ResendAPIKey != "re_test" || cfg.ResendFromEmail != "QuackTrack <noreply@quacktrack.test>" {
		t.Fatalf("resend config = %q/%q, want env values", cfg.ResendAPIKey, cfg.ResendFromEmail)
	}
	if cfg.ProfileMediaR2Endpoint != "https://account.r2.cloudflarestorage.com" ||
		cfg.ProfileMediaR2Region != "auto" ||
		cfg.ProfileMediaR2Bucket != "quack-media" ||
		cfg.ProfileMediaR2AccessKeyID != "access-key" ||
		cfg.ProfileMediaR2SecretAccessKey != "secret-key" {
		t.Fatalf("profile media R2 config = %#v, want env values", cfg)
	}
}

func TestLoadReadsCloudRunPortAndTMDBAPIKeyFallback(t *testing.T) {
	cfg := loadEnv(t, "SERVER_PORT=8081\nPORT=9090\nTMDB_API_KEY=api-key-token\n")

	if cfg.Addr != ":9090" {
		t.Fatalf("Addr = %q, want :9090", cfg.Addr)
	}
	if cfg.TMDBReadAccessToken != "api-key-token" {
		t.Fatalf("TMDBReadAccessToken = %q, want api-key-token", cfg.TMDBReadAccessToken)
	}
}

func TestLoadTrimsEnvironmentValues(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgresql://postgres:secret@db.example.supabase.co:5432/postgres?sslmode=require\n")
	t.Setenv("TMDB_READ_ACCESS_TOKEN", " tmdb-token\n")
	t.Setenv("APP_ORIGIN_SECRET", "origin-secret\n")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.OriginSecret != "origin-secret" {
		t.Fatalf("OriginSecret = %q, want trimmed value", cfg.OriginSecret)
	}
	if cfg.DatabaseURL != "postgresql://postgres:secret@db.example.supabase.co:5432/postgres?sslmode=require" {
		t.Fatalf("DatabaseURL = %q, want trimmed value", cfg.DatabaseURL)
	}
	if cfg.TMDBReadAccessToken != "tmdb-token" {
		t.Fatalf("TMDBReadAccessToken = %q, want trimmed value", cfg.TMDBReadAccessToken)
	}
}

func TestLoadNormalizesDirectDatabaseURLUserinfo(t *testing.T) {
	rawPassword := "pa@ss%word"
	t.Setenv("DATABASE_URL", "postgresql://postgres:"+rawPassword+"@db.example.supabase.co:5432/postgres?sslmode=require")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	parsed, err := url.Parse(cfg.DatabaseURL)
	if err != nil {
		t.Fatalf("normalized DatabaseURL did not parse: %v", err)
	}
	if parsed.Host != "db.example.supabase.co:5432" {
		t.Fatalf("DatabaseURL host = %q, want Supabase direct host", parsed.Host)
	}
	if gotPassword, ok := parsed.User.Password(); !ok || gotPassword != rawPassword {
		t.Fatalf("DatabaseURL password = %q/%v, want original raw password", gotPassword, ok)
	}
}

func TestLoadReadsCSRFEnabled(t *testing.T) {
	cfg := loadEnv(t, "APP_CSRF_ENABLED=false\n")

	if cfg.CSRFEnabled {
		t.Fatalf("CSRFEnabled = true, want false")
	}
}

func TestLoadReadsRequestSecurityConfig(t *testing.T) {
	cfg := loadEnv(t, "APP_TRUST_FORWARDED_HEADERS=true\nAPP_HSTS_ENABLED=true\nAPP_HSTS_MAX_AGE_SECONDS=123\nAPP_CONTENT_SECURITY_POLICY=default-src 'none'\nAPP_PERMISSIONS_POLICY=geolocation=()\n")

	if !cfg.TrustForwardedHeaders || !cfg.HSTSEnabled {
		t.Fatalf("security booleans = trust %v hsts %v, want both true", cfg.TrustForwardedHeaders, cfg.HSTSEnabled)
	}
	if cfg.HSTSMaxAgeSeconds != 123 {
		t.Fatalf("HSTSMaxAgeSeconds = %d, want 123", cfg.HSTSMaxAgeSeconds)
	}
	if cfg.ContentSecurityPolicy != "default-src 'none'" {
		t.Fatalf("ContentSecurityPolicy = %q, want override", cfg.ContentSecurityPolicy)
	}
	if cfg.PermissionsPolicy != "geolocation=()" {
		t.Fatalf("PermissionsPolicy = %q, want override", cfg.PermissionsPolicy)
	}
}

func TestLoadReadsCORSAllowedOrigins(t *testing.T) {
	cfg := loadEnv(t, "APP_CORS_ALLOWED_ORIGINS=http://localhost:5173, http://127.0.0.1:5173,\n")

	want := []string{"http://localhost:5173", "http://127.0.0.1:5173"}
	if !slices.Equal(cfg.CORSAllowedOrigins, want) {
		t.Fatalf("CORSAllowedOrigins = %#v, want %#v", cfg.CORSAllowedOrigins, want)
	}
}

func TestLoadReadsLoginRateLimitConfig(t *testing.T) {
	cfg := loadEnv(t, "APP_RATE_LIMIT_ENABLED=true\nAPP_RATE_LIMIT_LOGIN_PERMITS=2\nAPP_RATE_LIMIT_LOGIN_WINDOW_SECONDS=30\n")

	if !cfg.RateLimitEnabled {
		t.Fatalf("RateLimitEnabled = false, want true")
	}
	if cfg.RateLimitLoginPermits != 2 || cfg.RateLimitLoginWindowSeconds != 30 {
		t.Fatalf("login rate limit = %d/%d, want 2/30", cfg.RateLimitLoginPermits, cfg.RateLimitLoginWindowSeconds)
	}
}

func TestLoadReadsModerationConfig(t *testing.T) {
	cfg := loadEnv(t, "APP_MODERATION_SUSPENSION_DAYS=14\nAPP_MODERATION_BAN_APPEAL_DAYS=45\nAPP_MODERATION_SUPPORT_EMAIL=appeals@example.com\n")

	if cfg.ModerationSuspensionDays != 14 || cfg.ModerationBanAppealDays != 45 || cfg.ModerationSupportEmail != "appeals@example.com" {
		t.Fatalf("moderation config = %d/%d/%q, want env values", cfg.ModerationSuspensionDays, cfg.ModerationBanAppealDays, cfg.ModerationSupportEmail)
	}
}

func TestLoadReadsRateLimitAndRedisConfig(t *testing.T) {
	cfg := loadEnv(t, strings.Join([]string{
		"APP_RATE_LIMIT_REGISTER_PERMITS=4",
		"APP_RATE_LIMIT_REGISTER_WINDOW_SECONDS=120",
		"APP_RATE_LIMIT_PASSWORD_PERMITS=6",
		"APP_RATE_LIMIT_PASSWORD_WINDOW_SECONDS=600",
		"APP_RATE_LIMIT_RESEND_VERIFICATION_PERMITS=2",
		"APP_RATE_LIMIT_RESEND_VERIFICATION_WINDOW_SECONDS=300",
		"APP_RATE_LIMIT_WRITE_PERMITS=30",
		"APP_RATE_LIMIT_WRITE_WINDOW_SECONDS=15",
		"APP_RATE_LIMIT_PROFILE_UPLOAD_PERMITS=5",
		"APP_RATE_LIMIT_PROFILE_UPLOAD_WINDOW_SECONDS=200",
		"APP_RATE_LIMIT_ADMIN_PERMITS=90",
		"APP_RATE_LIMIT_ADMIN_WINDOW_SECONDS=45",
		"APP_REDIS_ENABLED=true",
		"UPSTASH_REDIS_URL=rediss://default:secret@example.upstash.io:6379",
		"",
	}, "\n"))

	if cfg.RateLimitRegisterPermits != 4 || cfg.RateLimitRegisterWindowSeconds != 120 {
		t.Fatalf("register rate limit = %d/%d, want 4/120", cfg.RateLimitRegisterPermits, cfg.RateLimitRegisterWindowSeconds)
	}
	if cfg.RateLimitPasswordPermits != 6 || cfg.RateLimitPasswordWindowSeconds != 600 {
		t.Fatalf("password rate limit = %d/%d, want 6/600", cfg.RateLimitPasswordPermits, cfg.RateLimitPasswordWindowSeconds)
	}
	if cfg.RateLimitResendVerificationPermits != 2 || cfg.RateLimitResendVerificationWindowSeconds != 300 {
		t.Fatalf("resend rate limit = %d/%d, want 2/300", cfg.RateLimitResendVerificationPermits, cfg.RateLimitResendVerificationWindowSeconds)
	}
	if cfg.RateLimitWritePermits != 30 || cfg.RateLimitWriteWindowSeconds != 15 {
		t.Fatalf("write rate limit = %d/%d, want 30/15", cfg.RateLimitWritePermits, cfg.RateLimitWriteWindowSeconds)
	}
	if cfg.RateLimitProfileUploadPermits != 5 || cfg.RateLimitProfileUploadWindowSeconds != 200 {
		t.Fatalf("profile upload rate limit = %d/%d, want 5/200", cfg.RateLimitProfileUploadPermits, cfg.RateLimitProfileUploadWindowSeconds)
	}
	if cfg.RateLimitAdminPermits != 90 || cfg.RateLimitAdminWindowSeconds != 45 {
		t.Fatalf("admin rate limit = %d/%d, want 90/45", cfg.RateLimitAdminPermits, cfg.RateLimitAdminWindowSeconds)
	}
	if !cfg.RedisEnabled || cfg.RedisURL != "rediss://default:secret@example.upstash.io:6379" {
		t.Fatalf("redis config = %v/%q, want enabled with env URL", cfg.RedisEnabled, cfg.RedisURL)
	}
}

func TestLoadRedisDisabledByDefault(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.env"))
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if cfg.RedisEnabled {
		t.Fatal("RedisEnabled = true, want false by default")
	}
}

func TestLoadNamesEverySettingItCannotRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	contents := "APP_AUTH_COOKIE_SECURE=yes\nAPP_AUTH_SESSION_DAYS=7d\nAPP_HSTS_ENABLED=true\n"
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}

	_, err := Load(path)

	if err == nil || !strings.HasSuffix(err.Error(), ": APP_AUTH_COOKIE_SECURE, APP_AUTH_SESSION_DAYS") {
		t.Fatalf("Load() error = %v, want it to name the two bad settings", err)
	}
}

func TestLoadAcceptsTheDeployedAndExampleSettings(t *testing.T) {
	for _, name := range []string{".env.example", ".env.development.example", ".env.production.example"} {
		contents, err := os.ReadFile(filepath.Join("..", "..", name))
		if err != nil {
			t.Fatal(err)
		}
		loadEnv(t, string(contents))
	}

	build, err := os.ReadFile(filepath.Join("..", "..", "..", "cloudbuild.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	_, settings, ok := strings.Cut(string(build), "--update-env-vars=^|^")
	if !ok {
		t.Fatal("cloudbuild.yaml has no --update-env-vars list")
	}
	settings, _, _ = strings.Cut(settings, "\n")
	if cfg := loadEnv(t, strings.ReplaceAll(settings, "|", "\n")); !cfg.SessionCookieSecure || cfg.SessionDays != 7 {
		t.Fatalf("deployed session settings = secure %v, %d days, want true, 7", cfg.SessionCookieSecure, cfg.SessionDays)
	}
}

func loadEnv(t *testing.T, contents string) Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	return cfg
}
