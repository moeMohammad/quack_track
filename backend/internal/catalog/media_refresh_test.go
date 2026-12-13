package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"
)

type fakeStaleMediaStore struct {
	mu           sync.Mutex
	refs         []StaleMediaRef
	synced       map[string]MediaDetail
	marked       []string
	listErr      error
	syncErrByKey map[string]error
}

func (f *fakeStaleMediaStore) ListStaleMedia(_ context.Context, _ time.Time, limit int) ([]StaleMediaRef, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	if limit > 0 && len(f.refs) > limit {
		return f.refs[:limit], nil
	}
	return f.refs, nil
}

func (f *fakeStaleMediaStore) SyncMediaAndMarkChecked(_ context.Context, mediaType string, tmdbID int64, variant string, detail MediaDetail) error {
	key := mediaType + ":" + variant + ":" + string(rune('0'+tmdbID%10))
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.syncErrByKey != nil {
		if err := f.syncErrByKey[key]; err != nil {
			return err
		}
	}
	if f.synced == nil {
		f.synced = map[string]MediaDetail{}
	}
	f.synced[mediaType+":"+variant] = detail
	return nil
}

func (f *fakeStaleMediaStore) MarkMediaMetadataSynced(_ context.Context, mediaType string, tmdbID int64, variant string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.marked = append(f.marked, mediaType+":"+variant)
	return nil
}

type refreshStubGateway struct {
	stubGateway
	mu         sync.Mutex
	basicCalls int
	byKey      map[string]json.RawMessage
	errByKey   map[string]error
}

func (g *refreshStubGateway) BasicMediaDetail(_ context.Context, mediaType string, tmdbID int) (json.RawMessage, error) {
	key := mediaType + ":" + itoa(tmdbID)
	g.mu.Lock()
	g.basicCalls++
	err := g.errByKey[key]
	payload := g.byKey[key]
	g.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if len(payload) == 0 {
		return nil, APIError{StatusCode: http.StatusNotFound, Message: "not found"}
	}
	return payload, nil
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

func TestRefreshStaleMediaUpdatesPostersMarksMissingAndHandlesErrors(t *testing.T) {
	oldMoviePoster := "/dune-teaser.jpg"
	sameTVPoster := "/silo-current.jpg"
	oldSpecialsPoster := "/silo-specials-old.jpg"

	gateway := &refreshStubGateway{
		byKey: map[string]json.RawMessage{
			"movie:101": json.RawMessage(`{
				"id": 101,
				"title": "Dune: Part Three",
				"release_date": "2026-12-18",
				"poster_path": "/dune-final.jpg",
				"backdrop_path": "/dune-bg.jpg",
				"vote_average": 8.4,
				"genres": [{"id": 878, "name": "Science Fiction"}]
			}`),
			"tv:202": json.RawMessage(`{
				"id": 202,
				"name": "Silo",
				"first_air_date": "2023-05-05",
				"poster_path": "/silo-current.jpg",
				"backdrop_path": "/silo-bg.jpg",
				"vote_average": 8.2,
				"genres": [{"id": 18, "name": "Drama"}],
				"seasons": [
					{
						"season_number": 0,
						"name": "Specials",
						"episode_count": 2,
						"air_date": "2024-01-01",
						"poster_path": "/silo-specials-new.jpg"
					}
				]
			}`),
		},
		errByKey: map[string]error{
			"movie:404": APIError{StatusCode: http.StatusNotFound, Message: "not found"},
			"movie:500": errors.New("tmdb timeout"),
		},
	}
	store := &fakeStaleMediaStore{
		refs: []StaleMediaRef{
			{MediaType: "movie", TMDBID: 101, Variant: "main", PosterPath: &oldMoviePoster},
			{MediaType: "tv", TMDBID: 202, Variant: "main", PosterPath: &sameTVPoster},
			{MediaType: "tv", TMDBID: 202, Variant: "specials", PosterPath: &oldSpecialsPoster},
			{MediaType: "movie", TMDBID: 404, Variant: "main"},
			{MediaType: "movie", TMDBID: 500, Variant: "main"},
		},
	}

	service := NewService(gateway)
	result, err := service.RefreshStaleMedia(context.Background(), store, 7*24*time.Hour, 40)
	if err != nil {
		t.Fatalf("RefreshStaleMedia returned error: %v", err)
	}
	if result.Checked != 3 || result.PosterUpdated != 2 || result.NotFound != 1 || result.Failed != 1 {
		t.Fatalf("result = %+v, want Checked=3 PosterUpdated=2 NotFound=1 Failed=1", result)
	}
	if got := store.synced["movie:main"].PosterPath; got == nil || *got != "/dune-final.jpg" {
		t.Fatalf("synced movie poster = %#v, want /dune-final.jpg", got)
	}
	if got := store.synced["tv:specials"].PosterPath; got == nil || *got != "/silo-specials-new.jpg" {
		t.Fatalf("synced specials poster = %#v, want /silo-specials-new.jpg", got)
	}
	if len(store.marked) != 1 || store.marked[0] != "movie:main" {
		t.Fatalf("marked missing = %#v, want [movie:main]", store.marked)
	}
	// tv:202 main and specials share the same basicDetailCache entry (1 TMDB call for both).
	if gateway.basicCalls != 4 {
		t.Fatalf("basicCalls = %d, want 4 (1 movie + 1 coalesced tv + 1 404 + 1 500)", gateway.basicCalls)
	}
}

func TestTrendingAndSearchSyncMediaArtworkBatchDeduplicated(t *testing.T) {
	gateway := &stubGateway{
		movieGenres: json.RawMessage(`{"genres":[{"id":18,"name":"Drama"}]}`),
		trending: json.RawMessage(`{
			"page": 1,
			"total_pages": 1,
			"total_results": 1,
			"results": [
				{
					"id": 101,
					"title": "Dune: Part Three",
					"release_date": "2026-12-18",
					"poster_path": "/dune-final.jpg",
					"backdrop_path": "/dune-bg.jpg",
					"genre_ids": [18]
				}
			]
		}`),
		search: json.RawMessage(`{
			"page": 1,
			"total_pages": 1,
			"total_results": 2,
			"results": [
				{
					"id": 101,
					"media_type": "movie",
					"title": "Dune: Part Three",
					"poster_path": "/dune-final.jpg"
				},
				{
					"id": 202,
					"media_type": "tv",
					"name": "Silo",
					"poster_path": "/silo-new.jpg"
				}
			]
		}`),
	}
	refresher := &fakeMediaCacheRefresher{}
	service := NewService(gateway, WithMediaCacheRefresher(refresher))

	if _, err := service.Trending(context.Background(), "movie", "week", 1); err != nil {
		t.Fatalf("Trending returned error: %v", err)
	}
	if len(refresher.artworkCalls) != 1 || len(refresher.artworkCalls[0]) != 1 {
		t.Fatalf("artworkCalls after Trending = %#v, want 1 batch of 1 item", refresher.artworkCalls)
	}
	if got := refresher.artworkCalls[0][0].PosterPath; got == nil || *got != "/dune-final.jpg" {
		t.Fatalf("Trending synced poster = %#v, want /dune-final.jpg", got)
	}

	// Search returns movie:101 with the same poster (already synced) plus tv:202 (new).
	// Only tv:202 should be sent in the batch.
	if _, err := service.SearchMulti(context.Background(), "silo", 1); err != nil {
		t.Fatalf("SearchMulti returned error: %v", err)
	}
	if len(refresher.artworkCalls) != 2 || len(refresher.artworkCalls[1]) != 1 {
		t.Fatalf("artworkCalls after SearchMulti = %#v, want second batch with only tv:202", refresher.artworkCalls)
	}
	if refresher.artworkCalls[1][0].MediaType != "tv" || refresher.artworkCalls[1][0].TMDBID != 202 {
		t.Fatalf("second artwork batch item = %+v, want tv:202", refresher.artworkCalls[1][0])
	}
}
