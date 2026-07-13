package recommendations

import (
	"context"
	"strconv"
	"testing"

	"quacktrack/backend/internal/catalog"
)

func TestCatalogCandidateProviderDiscoversByGenreName(t *testing.T) {
	releaseYear := 2025
	rating := 8.2
	score := 82
	votes := 700
	poster := "/drama.jpg"
	backdrop := "/drama-bg.jpg"
	catalogService := &fakeRecommendationCatalog{
		genreIDs: map[string]int{"movie:Drama": 18},
		results: map[string]catalog.PagedResponse[catalog.MediaSummary]{
			"movie:18": {
				Content: []catalog.MediaSummary{
					{
						ID:                701,
						MediaType:         "movie",
						Title:             "External Drama",
						ReleaseYear:       &releaseYear,
						PosterPath:        &poster,
						BackdropPath:      &backdrop,
						GenreNames:        []string{"Drama"},
						Rating10:          &rating,
						CommunityScore100: &score,
						VoteCount:         &votes,
					},
				},
			},
		},
	}
	provider := NewCatalogCandidateProvider(catalogService)

	items, err := provider.Discover(context.Background(), "movie", "Drama")
	if err != nil {
		t.Fatalf("Discover returned error: %v", err)
	}

	if len(items) != 1 {
		t.Fatalf("items = %#v, want one candidate", items)
	}
	item := items[0]
	if item.TMDBID != 701 || item.MediaType != "movie" || item.Title != "External Drama" {
		t.Fatalf("item = %#v, want mapped movie candidate", item)
	}
	if item.CommunityScore100 == nil || *item.CommunityScore100 != 82 || item.VoteCount == nil || *item.VoteCount != 700 {
		t.Fatalf("item = %#v, want score and vote fields mapped", item)
	}
	if catalogService.discoverCalls[0] != "movie:18" {
		t.Fatalf("discover calls = %#v, want movie:18", catalogService.discoverCalls)
	}
}

func TestCatalogCandidateProviderReturnsEmptyWhenGenreIsUnknown(t *testing.T) {
	provider := NewCatalogCandidateProvider(&fakeRecommendationCatalog{
		genreIDs: map[string]int{},
		results:  map[string]catalog.PagedResponse[catalog.MediaSummary]{},
	})

	items, err := provider.Discover(context.Background(), "tv", "Drama")
	if err != nil {
		t.Fatalf("Discover returned error: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("items = %#v, want empty result for unknown genre", items)
	}
}

func TestCatalogCandidateProviderDiscoversPopularWithoutGenre(t *testing.T) {
	rating := 7.8
	votes := 4200
	catalogService := &fakeRecommendationCatalog{
		genreIDs: map[string]int{},
		results: map[string]catalog.PagedResponse[catalog.MediaSummary]{
			"tv:0": {
				Content: []catalog.MediaSummary{
					{ID: 801, MediaType: "tv", Title: "Trending Show", GenreNames: []string{"Drama"}, Rating10: &rating, VoteCount: &votes},
					{ID: 0, MediaType: "tv", Title: "Broken Row"},
				},
			},
		},
	}
	provider := NewCatalogCandidateProvider(catalogService)

	items, err := provider.DiscoverPopular(context.Background(), "tv")
	if err != nil {
		t.Fatalf("DiscoverPopular returned error: %v", err)
	}

	if len(items) != 1 || items[0].TMDBID != 801 || items[0].Title != "Trending Show" {
		t.Fatalf("items = %#v, want single mapped popular candidate", items)
	}
	if catalogService.discoverCalls[0] != "tv:0" {
		t.Fatalf("discover calls = %#v, want tv:0 (nil genre)", catalogService.discoverCalls)
	}
}

type fakeRecommendationCatalog struct {
	genreIDs      map[string]int
	results       map[string]catalog.PagedResponse[catalog.MediaSummary]
	discoverCalls []string
}

func (f *fakeRecommendationCatalog) GenreID(_ context.Context, mediaType string, genreName string) (int, bool, error) {
	id, ok := f.genreIDs[mediaType+":"+genreName]
	return id, ok, nil
}

func (f *fakeRecommendationCatalog) Discover(_ context.Context, mediaType string, _ string, genre *int, _ *int, _ int) (catalog.PagedResponse[catalog.MediaSummary], error) {
	genreID := 0
	if genre != nil {
		genreID = *genre
	}
	key := mediaType + ":" + strconv.Itoa(genreID)
	f.discoverCalls = append(f.discoverCalls, key)
	return f.results[key], nil
}
