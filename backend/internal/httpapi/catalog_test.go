package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quacktrack/backend/internal/catalog"
)

func TestCatalogRoutesDecodeParamsAndWriteResponses(t *testing.T) {
	catalogApp := &fakeCatalog{
		searchResponse: catalog.PagedResponse[catalog.SearchResult]{
			Content: []catalog.SearchResult{{
				ResultType: "media",
				ID:         101,
				MediaType:  pointer("movie"),
				Title:      "The Quiet Hour",
			}},
			Page:          2,
			Size:          1,
			TotalElements: 3,
			TotalPages:    3,
			Last:          false,
		},
		trendingResponse: catalog.PagedResponse[catalog.MediaSummary]{
			Content: []catalog.MediaSummary{{
				ID:           101,
				MediaType:    "movie",
				Title:        "The Quiet Hour",
				MediaVariant: "main",
			}},
			Page:          1,
			Size:          1,
			TotalElements: 1,
			TotalPages:    1,
			Last:          true,
		},
	}
	server := NewServer(ServerConfig{Catalog: catalogApp})

	searchResponse := httptest.NewRecorder()
	server.ServeHTTP(searchResponse, httptest.NewRequest(http.MethodGet, "/api/search/multi?q=quiet&page=2", nil))
	if searchResponse.Code != http.StatusOK {
		t.Fatalf("search status = %d, want %d; body=%s", searchResponse.Code, http.StatusOK, searchResponse.Body.String())
	}
	if catalogApp.searchQuery != "quiet" || catalogApp.searchPage != 2 {
		t.Fatalf("search params = query %q page %d, want quiet page 2", catalogApp.searchQuery, catalogApp.searchPage)
	}
	if body := searchResponse.Body.String(); !strings.Contains(body, `"title":"The Quiet Hour"`) || !strings.Contains(body, `"page":2`) {
		t.Fatalf("search body = %s, want title and page metadata", body)
	}

	trendingResponse := httptest.NewRecorder()
	server.ServeHTTP(trendingResponse, httptest.NewRequest(http.MethodGet, "/api/media/trending?type=all&window=week&page=1", nil))
	if trendingResponse.Code != http.StatusOK {
		t.Fatalf("trending status = %d, want %d; body=%s", trendingResponse.Code, http.StatusOK, trendingResponse.Body.String())
	}
	if catalogApp.trendingMediaType != "movie" {
		t.Fatalf("trending media type = %q, want all mapped to movie", catalogApp.trendingMediaType)
	}
	if body := trendingResponse.Body.String(); !strings.Contains(body, `"mediaType":"movie"`) || !strings.Contains(body, `"last":true`) {
		t.Fatalf("trending body = %s, want media summary and page metadata", body)
	}
}

func TestWatchProvidersRouteResolvesRegionAndReturnsProviders(t *testing.T) {
	catalogApp := &fakeCatalog{}
	server := NewServer(ServerConfig{
		Catalog:                 catalogApp,
		TrustForwardedHeaders:   true,
		TMDBWatchRegion:         "US",
		TMDBWatchRegionOverride: true,
	})

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/media/tv/1396/watch-providers?region=gb", nil)
	request.Header.Set("CF-IPCountry", "US")
	server.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	if catalogApp.watchMediaType != "tv" || catalogApp.watchTmdbID != 1396 || catalogApp.watchRegion != "GB" {
		t.Fatalf("watch params = (%q, %d, %q), want tv 1396 GB", catalogApp.watchMediaType, catalogApp.watchTmdbID, catalogApp.watchRegion)
	}
	body := response.Body.String()
	if !strings.Contains(body, `"region":"GB"`) || !strings.Contains(body, `"name":"Netflix"`) {
		t.Fatalf("body = %s, want region and provider", body)
	}
}

type fakeCatalog struct {
	searchResponse    catalog.PagedResponse[catalog.SearchResult]
	trendingResponse  catalog.PagedResponse[catalog.MediaSummary]
	searchQuery       string
	searchPage        int
	trendingMediaType string
	watchMediaType    string
	watchTmdbID       int
	watchRegion       string
}

func (f *fakeCatalog) SearchMulti(_ context.Context, query string, page int) (catalog.PagedResponse[catalog.SearchResult], error) {
	f.searchQuery = query
	f.searchPage = page
	return f.searchResponse, nil
}

func (f *fakeCatalog) Trending(_ context.Context, mediaType string, _ string, _ int) (catalog.PagedResponse[catalog.MediaSummary], error) {
	f.trendingMediaType = mediaType
	return f.trendingResponse, nil
}

func (f *fakeCatalog) Discover(_ context.Context, _ string, _ string, _ *int, _ *int, _ int) (catalog.PagedResponse[catalog.MediaSummary], error) {
	return catalog.PagedResponse[catalog.MediaSummary]{}, nil
}

func (f *fakeCatalog) MediaDetail(_ context.Context, _ string, _ int) (catalog.MediaDetail, error) {
	return catalog.MediaDetail{}, nil
}

func (f *fakeCatalog) WatchProviders(_ context.Context, mediaType string, tmdbID int, region string) (catalog.WatchProviders, error) {
	f.watchMediaType = mediaType
	f.watchTmdbID = tmdbID
	f.watchRegion = region
	return catalog.WatchProviders{
		Region: region,
		Flatrate: []catalog.WatchProvider{{
			ProviderID: 8,
			Name:       "Netflix",
			LogoPath:   "/netflix.png",
		}},
	}, nil
}

func (f *fakeCatalog) SpecialsDetail(_ context.Context, _ int) (catalog.MediaDetail, error) {
	return catalog.MediaDetail{}, nil
}

func (f *fakeCatalog) SeasonEpisodes(_ context.Context, _ string, _ int, _ int) ([]catalog.SeasonEpisode, error) {
	return nil, nil
}

func (f *fakeCatalog) SeasonEpisode(_ context.Context, _ string, _ int, _ int, _ int) (catalog.EpisodeDetail, error) {
	return catalog.EpisodeDetail{}, nil
}

func (f *fakeCatalog) PersonDetail(_ context.Context, _ int) (catalog.PersonDetail, error) {
	return catalog.PersonDetail{}, nil
}

func pointer[T any](value T) *T {
	return &value
}
