package httpapi

import (
	"net/http/httptest"
	"testing"
)

func TestWatchRegionUsesCloudflareHeaderWhenTrusted(t *testing.T) {
	server := NewServer(ServerConfig{
		TrustForwardedHeaders: true,
		TMDBWatchRegion:       "US",
	})
	request := httptest.NewRequest("GET", "/api/media/tv/1/watch-providers", nil)
	request.Header.Set("CF-IPCountry", "gb")

	if region := server.watchRegion(request); region != "GB" {
		t.Fatalf("region = %q, want GB", region)
	}
}

func TestWatchRegionFallsBackWhenHeaderMissing(t *testing.T) {
	server := NewServer(ServerConfig{
		TrustForwardedHeaders: true,
		TMDBWatchRegion:       "CA",
	})
	request := httptest.NewRequest("GET", "/api/media/tv/1/watch-providers", nil)

	if region := server.watchRegion(request); region != "CA" {
		t.Fatalf("region = %q, want CA", region)
	}
}

func TestWatchRegionUsesAcceptLanguageWhenCloudflareHeaderMissing(t *testing.T) {
	server := NewServer(ServerConfig{
		TrustForwardedHeaders: true,
		TMDBWatchRegion:       "US",
	})
	request := httptest.NewRequest("GET", "/api/media/tv/1/watch-providers", nil)
	request.Header.Set("Accept-Language", "en-GB,en;q=0.9")

	if region := server.watchRegion(request); region != "GB" {
		t.Fatalf("region = %q, want GB from Accept-Language", region)
	}
}

func TestWatchRegionIgnoresCloudflareHeaderWhenNotTrusted(t *testing.T) {
	server := NewServer(ServerConfig{
		TrustForwardedHeaders: false,
		TMDBWatchRegion:       "DE",
	})
	request := httptest.NewRequest("GET", "/api/media/tv/1/watch-providers", nil)
	request.Header.Set("CF-IPCountry", "GB")

	if region := server.watchRegion(request); region != "DE" {
		t.Fatalf("region = %q, want DE", region)
	}
}

func TestWatchRegionRejectsInvalidCloudflareCodes(t *testing.T) {
	server := NewServer(ServerConfig{
		TrustForwardedHeaders: true,
		TMDBWatchRegion:       "US",
	})
	request := httptest.NewRequest("GET", "/api/media/tv/1/watch-providers", nil)
	request.Header.Set("CF-IPCountry", "XX")

	if region := server.watchRegion(request); region != "US" {
		t.Fatalf("region = %q, want US fallback", region)
	}
}

func TestWatchRegionQueryOverrideWhenEnabled(t *testing.T) {
	server := NewServer(ServerConfig{
		TrustForwardedHeaders:     true,
		TMDBWatchRegion:           "US",
		TMDBWatchRegionOverride:   true,
	})
	request := httptest.NewRequest("GET", "/api/media/tv/1/watch-providers?region=fr", nil)
	request.Header.Set("CF-IPCountry", "GB")

	if region := server.watchRegion(request); region != "FR" {
		t.Fatalf("region = %q, want FR from query override", region)
	}
}

func TestWatchRegionPrefersQueryOverCloudflareWhenOverrideDisabled(t *testing.T) {
	server := NewServer(ServerConfig{
		TrustForwardedHeaders:   true,
		TMDBWatchRegion:         "US",
		TMDBWatchRegionOverride: false,
	})
	request := httptest.NewRequest("GET", "/api/media/tv/1/watch-providers?region=fr", nil)
	request.Header.Set("CF-IPCountry", "GB")

	if region := server.watchRegion(request); region != "FR" {
		t.Fatalf("region = %q, want FR from client query over CF header", region)
	}
}

func TestWatchRegionUsesRegionQueryWhenGeoHeadersMissing(t *testing.T) {
	server := NewServer(ServerConfig{
		TrustForwardedHeaders:   false,
		TMDBWatchRegion:         "US",
		TMDBWatchRegionOverride: false,
	})
	request := httptest.NewRequest("GET", "/api/media/tv/1/watch-providers?region=de", nil)

	if region := server.watchRegion(request); region != "DE" {
		t.Fatalf("region = %q, want DE from region query", region)
	}
}

func TestWatchRegionPrefersQueryOverAcceptLanguage(t *testing.T) {
	server := NewServer(ServerConfig{
		TrustForwardedHeaders:   true,
		TMDBWatchRegion:         "US",
		TMDBWatchRegionOverride: false,
	})
	request := httptest.NewRequest("GET", "/api/media/tv/1/watch-providers?region=ae", nil)
	request.Header.Set("Accept-Language", "en-US,en;q=0.9")

	if region := server.watchRegion(request); region != "AE" {
		t.Fatalf("region = %q, want AE from region query over Accept-Language", region)
	}
}

func TestNormalizeWatchRegion(t *testing.T) {
	if got := normalizeWatchRegion("  gb "); got != "GB" {
		t.Fatalf("normalizeWatchRegion(gb) = %q, want GB", got)
	}
	if got := normalizeWatchRegion("USA"); got != "" {
		t.Fatalf("normalizeWatchRegion(USA) = %q, want empty", got)
	}
}
