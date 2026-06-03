package httpapi

import (
	"net/http"
	"regexp"
	"strings"
)

var iso3166Alpha2Pattern = regexp.MustCompile(`^[A-Z]{2}$`)

func normalizeWatchRegion(code string) string {
	trimmed := strings.ToUpper(strings.TrimSpace(code))
	if !iso3166Alpha2Pattern.MatchString(trimmed) {
		return ""
	}
	if trimmed == "XX" || trimmed == "T1" {
		return ""
	}
	return trimmed
}

func regionFromAcceptLanguage(r *http.Request) string {
	header := r.Header.Get("Accept-Language")
	if header == "" {
		return ""
	}
	for _, part := range strings.Split(header, ",") {
		tag := strings.TrimSpace(strings.Split(part, ";")[0])
		segments := strings.Split(tag, "-")
		if len(segments) < 2 {
			continue
		}
		if region := normalizeWatchRegion(segments[len(segments)-1]); region != "" {
			return region
		}
	}
	return ""
}

func (s *Server) watchRegion(r *http.Request) string {
	if s.config.TMDBWatchRegionOverride {
		if override := normalizeWatchRegion(r.URL.Query().Get("region")); override != "" {
			return override
		}
	}
	// ?region= is only sent when the user saved a country in the UI; it must beat IP geo.
	if region := normalizeWatchRegion(r.URL.Query().Get("region")); region != "" {
		return region
	}
	if s.config.TrustForwardedHeaders {
		if region := normalizeWatchRegion(r.Header.Get("CF-IPCountry")); region != "" {
			return region
		}
	}
	if region := regionFromAcceptLanguage(r); region != "" {
		return region
	}
	fallback := normalizeWatchRegion(s.config.TMDBWatchRegion)
	if fallback == "" {
		return "US"
	}
	return fallback
}
