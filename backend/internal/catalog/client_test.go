package catalog

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"quacktrack/backend/internal/testutil"
	"strings"
	"testing"
	"time"
)

func TestTMDBClientBuildsSearchRequestWithBearerTokenAndBaseParams(t *testing.T) {
	httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/search/multi" {
			t.Fatalf("path = %q, want /search/multi", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer read-token" {
			t.Fatalf("Authorization = %q, want bearer token", got)
		}
		if got := r.URL.Query().Get("language"); got != "en-US" {
			t.Fatalf("language = %q, want en-US", got)
		}
		if got := r.URL.Query().Get("page"); got != "2" {
			t.Fatalf("page = %q, want 2", got)
		}
		if got := r.URL.Query().Get("query"); got != "quiet hour" {
			t.Fatalf("query = %q, want quiet hour", got)
		}
		return jsonResponse(`{"ok":true}`), nil
	})}

	client := NewTMDBClient(TMDBClientConfig{
		BaseURL:         "https://tmdb.test",
		ReadAccessToken: "read-token",
		Language:        "en-US",
	}, httpClient)

	payload, err := client.SearchMulti(context.Background(), "quiet hour", 2)
	if err != nil {
		t.Fatalf("SearchMulti returned error: %v", err)
	}
	var decoded map[string]bool
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("payload is not JSON: %v", err)
	}
	if !decoded["ok"] {
		t.Fatalf("payload = %s, want ok true", string(payload))
	}
}

func TestTMDBClientBuildsDiscoverAndDetailPaths(t *testing.T) {
	var seen []string
	httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seen = append(seen, r.URL.String())
		return jsonResponse(`{}`), nil
	})}

	client := NewTMDBClient(TMDBClientConfig{
		BaseURL:         "https://tmdb.test",
		ReadAccessToken: "read-token",
		Language:        "en-US",
	}, httpClient)

	genre := 18
	year := 2024
	_, _ = client.Discover(context.Background(), "movie", "popularity.desc", &genre, &year, 1)
	_, _ = client.MediaDetail(context.Background(), "tv", 202)
	_, _ = client.SeasonDetail(context.Background(), 202, 1)
	_, _ = client.PersonDetail(context.Background(), 303)
	_, _ = client.WatchProviders(context.Background(), "tv", 1396, "GB")

	joined := strings.Join(seen, "\n")
	for _, fragment := range []string{
		"/discover/movie?",
		"sort_by=popularity.desc",
		"with_genres=18",
		"primary_release_year=2024",
		"/tv/202?",
		"append_to_response=credits%2Ckeywords%2Ccontent_ratings",
		"/tv/202/season/1?",
		"/person/303?",
		"append_to_response=combined_credits",
		"/tv/1396/watch/providers?",
		"watch_region=GB",
	} {
		if !strings.Contains(joined, fragment) {
			t.Fatalf("seen URLs:\n%s\nmissing %s", joined, fragment)
		}
	}
}

func TestTMDBClientGuardsRatingAndReleaseDateSorts(t *testing.T) {
	var seen []*http.Request
	httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seen = append(seen, r)
		return jsonResponse(`{}`), nil
	})}
	client := NewTMDBClient(TMDBClientConfig{
		BaseURL:         "https://tmdb.test",
		ReadAccessToken: "read-token",
	}, httpClient)
	today := time.Now().UTC().Format("2006-01-02")

	_, _ = client.Discover(context.Background(), "movie", "vote_average.desc", nil, nil, 1)
	_, _ = client.Discover(context.Background(), "tv", "vote_average.desc", nil, nil, 1)
	_, _ = client.Discover(context.Background(), "movie", "primary_release_date.desc", nil, nil, 1)
	_, _ = client.Discover(context.Background(), "movie", "popularity.desc", nil, nil, 1)

	topRatedMovie := seen[0].URL.Query()
	if topRatedMovie.Get("vote_count.gte") != "200" || topRatedMovie.Get("primary_release_date.lte") != today {
		t.Fatalf("top-rated movie params = %v, want vote floor and release date bound", topRatedMovie)
	}
	topRatedTV := seen[1].URL.Query()
	if topRatedTV.Get("vote_count.gte") != "200" || topRatedTV.Get("first_air_date.lte") != today {
		t.Fatalf("top-rated tv params = %v, want vote floor and air date bound", topRatedTV)
	}
	recentMovie := seen[2].URL.Query()
	if recentMovie.Get("primary_release_date.lte") != today || recentMovie.Get("vote_count.gte") != "" {
		t.Fatalf("recent movie params = %v, want release date bound without vote floor", recentMovie)
	}
	popular := seen[3].URL.Query()
	if popular.Get("vote_count.gte") != "" || popular.Get("primary_release_date.lte") != "" {
		t.Fatalf("popularity params = %v, want no rating guards", popular)
	}
}

func TestTMDBClientAvoidsTransportGzipAndDecodesGzipResponses(t *testing.T) {
	var acceptEncoding string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		acceptEncoding = r.Header.Get("Accept-Encoding")
		w.Header().Set("Content-Encoding", "gzip")
		if strings.Contains(acceptEncoding, "gzip") {
			_, _ = w.Write([]byte{0x1f, 0x8b})
			return
		}
		gzipWriter := gzip.NewWriter(w)
		_, _ = gzipWriter.Write([]byte(`{"ok":true}`))
		_ = gzipWriter.Close()
	}))
	defer server.Close()

	client := NewTMDBClient(TMDBClientConfig{
		BaseURL:         server.URL,
		ReadAccessToken: "read-token",
		Language:        "en-US",
	}, nil)

	payload, err := client.SearchMulti(context.Background(), "quiet hour", 1)
	if err != nil {
		t.Fatalf("SearchMulti returned error: %v", err)
	}
	if acceptEncoding != "" {
		t.Fatalf("Accept-Encoding = %q, want empty", acceptEncoding)
	}
	var decoded map[string]bool
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("payload is not JSON: %v", err)
	}
	if !decoded["ok"] {
		t.Fatalf("payload = %s, want ok true", string(payload))
	}
}

func TestAPIErrorBlamesTheCallerOnlyForInvalidRequests(t *testing.T) {
	unavailable := "The movie and TV catalog is unavailable right now"
	for _, tc := range []struct {
		status      int
		wantStatus  int
		wantMessage string
	}{
		{http.StatusUnprocessableEntity, http.StatusBadRequest, "raw"},
		{http.StatusNotFound, http.StatusNotFound, "Catalog resource not found"},
		{http.StatusUnauthorized, http.StatusBadGateway, unavailable},
		{http.StatusForbidden, http.StatusBadGateway, unavailable},
		{http.StatusTooManyRequests, http.StatusBadGateway, unavailable},
		{http.StatusServiceUnavailable, http.StatusBadGateway, unavailable},
	} {
		testutil.AssertHTTPError(t, APIError{StatusCode: tc.status, Message: "raw"}, tc.wantStatus, tc.wantMessage)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func jsonResponse(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}
