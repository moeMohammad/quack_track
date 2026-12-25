package httpapi

import (
	"net/http/httptest"
	"testing"
)

func TestWatchRegion(t *testing.T) {
	cases := []struct {
		name           string
		trustForwarded bool
		defaultRegion  string
		query          string
		headers        map[string]string
		want           string
	}{
		{name: "trusted Cloudflare header", trustForwarded: true, defaultRegion: "US", headers: map[string]string{"CF-IPCountry": "gb"}, want: "GB"},
		{name: "falls back when headers are missing", trustForwarded: true, defaultRegion: "CA", want: "CA"},
		{name: "Accept-Language when Cloudflare header is missing", trustForwarded: true, defaultRegion: "US", headers: map[string]string{"Accept-Language": "en-GB,en;q=0.9"}, want: "GB"},
		{name: "ignores untrusted Cloudflare header", defaultRegion: "DE", headers: map[string]string{"CF-IPCountry": "GB"}, want: "DE"},
		{name: "rejects invalid Cloudflare code", trustForwarded: true, defaultRegion: "US", headers: map[string]string{"CF-IPCountry": "XX"}, want: "US"},
		{name: "query beats Cloudflare header", trustForwarded: true, defaultRegion: "US", query: "?region=fr", headers: map[string]string{"CF-IPCountry": "GB"}, want: "FR"},
		{name: "query when geo headers are missing", defaultRegion: "US", query: "?region=de", want: "DE"},
		{name: "query beats Accept-Language", trustForwarded: true, defaultRegion: "US", query: "?region=ae", headers: map[string]string{"Accept-Language": "en-US,en;q=0.9"}, want: "AE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := NewServer(ServerConfig{TrustForwardedHeaders: tc.trustForwarded, TMDBWatchRegion: tc.defaultRegion})
			request := httptest.NewRequest("GET", "/api/media/tv/1/watch-providers"+tc.query, nil)
			for key, value := range tc.headers {
				request.Header.Set(key, value)
			}

			if region := server.watchRegion(request); region != tc.want {
				t.Fatalf("region = %q, want %q", region, tc.want)
			}
		})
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
