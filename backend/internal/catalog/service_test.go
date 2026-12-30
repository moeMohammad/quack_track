package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"quacktrack/backend/internal/testutil"
	"slices"
	"strconv"
	"sync"
	"testing"
)

func TestSearchMultiMapsMovieTVAndPersonResults(t *testing.T) {
	gateway := &stubGateway{
		search: json.RawMessage(`{
			"page": 1,
			"total_pages": 3,
			"total_results": 32,
			"results": [
				{
					"media_type": "movie",
					"id": 101,
					"title": "The Quiet Hour",
					"poster_path": "/quiet.jpg",
					"release_date": "2024-03-01",
					"vote_average": 7.8,
					"vote_count": 900
				},
				{
					"media_type": "tv",
					"id": 202,
					"name": "Northwind",
					"poster_path": "/northwind.jpg",
					"first_air_date": "2025-01-10",
					"vote_average": 8.4,
					"vote_count": 1200
				},
				{
					"media_type": "person",
					"id": 303,
					"name": "Elaine Vosse",
					"profile_path": "/elaine.jpg",
					"known_for_department": "Acting"
				}
			]
		}`),
	}
	service := NewService(gateway)

	response, err := service.SearchMulti(context.Background(), "quiet", 1)
	if err != nil {
		t.Fatalf("SearchMulti returned error: %v", err)
	}

	if response.Page != 1 || response.TotalPages != 3 || response.Last {
		t.Fatalf("page metadata = %#v, want page 1 of 3 and not last", response)
	}
	if len(response.Content) != 3 {
		t.Fatalf("content length = %d, want 3", len(response.Content))
	}

	movie := response.Content[0]
	if movie.ResultType != "media" || movie.MediaType == nil || *movie.MediaType != "movie" {
		t.Fatalf("movie result = %#v, want media movie", movie)
	}
	if movie.Title != "The Quiet Hour" || movie.ReleaseYear == nil || *movie.ReleaseYear != 2024 {
		t.Fatalf("movie result = %#v, want title and 2024 release year", movie)
	}
	if movie.CommunityScore100 == nil || *movie.CommunityScore100 != 78 {
		t.Fatalf("movie result = %#v, want communityScore100 78", movie)
	}

	tv := response.Content[1]
	if tv.MediaType == nil || *tv.MediaType != "tv" || tv.Title != "Northwind" {
		t.Fatalf("tv result = %#v, want tv Northwind", tv)
	}
	if tv.ReleaseYear == nil || *tv.ReleaseYear != 2025 {
		t.Fatalf("tv result = %#v, want 2025 release year", tv)
	}

	person := response.Content[2]
	if person.ResultType != "person" || person.Title != "Elaine Vosse" {
		t.Fatalf("person result = %#v, want person Elaine Vosse", person)
	}
	if person.ProfilePath == nil || *person.ProfilePath != "/elaine.jpg" || person.KnownForDepartment == nil || *person.KnownForDepartment != "Acting" {
		t.Fatalf("person result = %#v, want profile path and department", person)
	}
}

func TestTrendingAndDiscoverMapGenreNamesAndScores(t *testing.T) {
	gateway := &stubGateway{
		movieGenres: json.RawMessage(`{
			"genres": [
				{ "id": 18, "name": "Drama" },
				{ "id": 9648, "name": "Mystery" }
			]
		}`),
		trending: json.RawMessage(`{
			"page": 1,
			"total_pages": 1,
			"total_results": 1,
			"results": [
				{
					"id": 101,
					"media_type": "movie",
					"title": "The Quiet Hour",
					"poster_path": "/quiet.jpg",
					"backdrop_path": "/quiet-bg.jpg",
					"release_date": "2024-03-01",
					"genre_ids": [18, 9648],
					"vote_average": 7.8,
					"vote_count": 900
				}
			]
		}`),
		discover: json.RawMessage(`{
			"page": 1,
			"total_pages": 1,
			"total_results": 1,
			"results": [
				{
					"id": 202,
					"title": "Lantern Road",
					"poster_path": "/lantern.jpg",
					"backdrop_path": "/lantern-bg.jpg",
					"release_date": "2024-02-15",
					"genre_ids": [18],
					"vote_average": 8.2,
					"vote_count": 400
				}
			]
		}`),
	}
	service := NewService(gateway)

	trending, err := service.Trending(context.Background(), "movie", "week", 1)
	if err != nil {
		t.Fatalf("Trending returned error: %v", err)
	}
	discover, err := service.Discover(context.Background(), "movie", "popularity.desc", nil, new(2024), 1)
	if err != nil {
		t.Fatalf("Discover returned error: %v", err)
	}

	trendingItem := trending.Content[0]
	if got, want := trendingItem.GenreNames, []string{"Drama", "Mystery"}; !slices.Equal(got, want) {
		t.Fatalf("genre names = %#v, want %#v", got, want)
	}
	if trendingItem.Rating10 == nil || *trendingItem.Rating10 != 7.8 {
		t.Fatalf("trending item = %#v, want rating10 7.8", trendingItem)
	}
	if trendingItem.CommunityScore100 == nil || *trendingItem.CommunityScore100 != 78 {
		t.Fatalf("trending item = %#v, want communityScore100 78", trendingItem)
	}

	discoverItem := discover.Content[0]
	if discoverItem.Title != "Lantern Road" {
		t.Fatalf("discover item title = %q, want Lantern Road", discoverItem.Title)
	}
	if got, want := discoverItem.GenreNames, []string{"Drama"}; !slices.Equal(got, want) {
		t.Fatalf("discover genre names = %#v, want %#v", got, want)
	}
	if !discover.Last {
		t.Fatalf("discover.Last = false, want true")
	}
}

func TestGenreIDResolvesCatalogGenreName(t *testing.T) {
	gateway := &stubGateway{
		movieGenres: json.RawMessage(`{
			"genres": [
				{ "id": 18, "name": "Drama" },
				{ "id": 9648, "name": "Mystery" }
			]
		}`),
	}
	service := NewService(gateway)

	id, ok, err := service.GenreID(context.Background(), "movie", "Drama")
	if err != nil {
		t.Fatalf("GenreID returned error: %v", err)
	}
	if !ok || id != 18 {
		t.Fatalf("GenreID = (%d, %v), want (18, true)", id, ok)
	}

	_, ok, err = service.GenreID(context.Background(), "movie", "Comedy")
	if err != nil {
		t.Fatalf("GenreID returned error for unknown genre: %v", err)
	}
	if ok {
		t.Fatalf("GenreID ok = true, want false for unknown genre")
	}
}

func TestMediaDetailMapsMovieAndTVCatalogFields(t *testing.T) {
	gateway := &stubGateway{
		movieDetail: json.RawMessage(`{
			"id": 101,
			"title": "The Quiet Hour",
			"original_title": "The Quiet Hour",
			"overview": "A haunting mystery.",
			"status": "Released",
			"release_date": "2024-03-01",
			"genres": [{ "id": 18, "name": "Drama" }],
			"runtime": 121,
			"poster_path": "/quiet.jpg",
			"backdrop_path": "/quiet-bg.jpg",
			"vote_average": 7.8,
			"vote_count": 900,
			"production_companies": [{ "name": "Fieldline Pictures" }],
			"production_countries": [{ "iso_3166_1": "US", "name": "United States of America" }],
			"release_dates": {
				"results": [
					{
						"iso_3166_1": "US",
						"release_dates": [{ "certification": "R" }]
					}
				]
			},
			"credits": {
				"cast": [
					{
						"id": 1,
						"name": "Elaine Vosse",
						"character": "Marin Cole",
						"profile_path": "/elaine.jpg"
					}
				],
				"crew": [
					{
						"id": 10,
						"name": "Nora Vance",
						"job": "Producer",
						"profile_path": "/nora.jpg"
					},
					{
						"id": 11,
						"name": "Anthony Russo",
						"job": "Director",
						"profile_path": "/anthony.jpg"
					},
					{
						"id": 11,
						"name": "Anthony Russo",
						"job": "Director",
						"profile_path": "/anthony.jpg"
					},
					{
						"id": 12,
						"name": "Joe Russo",
						"job": "Director",
						"profile_path": "/joe.jpg"
					}
				]
			},
			"keywords": {
				"keywords": [{ "id": 1, "name": "small town" }]
			}
		}`),
		tvDetail: json.RawMessage(`{
			"id": 202,
			"name": "Northwind",
			"original_name": "Northwind",
			"overview": "Cold open mystery.",
			"status": "Returning Series",
			"first_air_date": "2025-01-10",
			"genres": [{ "id": 9648, "name": "Mystery" }],
			"episode_run_time": [52],
			"number_of_seasons": 2,
			"number_of_episodes": 16,
			"poster_path": "/northwind.jpg",
			"backdrop_path": "/northwind-bg.jpg",
			"vote_average": 8.4,
			"vote_count": 1200,
			"networks": [{ "name": "Lumen+" }],
			"origin_country": ["US"],
			"content_ratings": {
				"results": [
					{ "iso_3166_1": "US", "rating": "TV-MA" }
				]
			},
			"seasons": [
				{
					"season_number": 0,
					"episode_count": 1,
					"poster_path": "/specials.jpg",
					"name": "Specials",
					"vote_average": 8.6
				},
				{
					"season_number": 1,
					"episode_count": 8,
					"poster_path": "/s1.jpg",
					"name": "Season 1",
					"vote_average": 8.2
				}
			],
			"credits": {
				"cast": [
					{
						"id": 2,
						"name": "Jude Okafor",
						"character": "Samuel Reyes",
						"profile_path": "/jude.jpg"
					}
				],
				"crew": [
					{
						"id": 20,
						"name": "Hana Sato",
						"job": "Director",
						"profile_path": "/hana.jpg"
					}
				]
			},
			"keywords": {
				"results": [{ "id": 2, "name": "ice storm" }]
			}
		}`),
	}
	service := NewService(gateway)

	movie, err := service.MediaDetail(context.Background(), "movie", 101)
	if err != nil {
		t.Fatalf("movie MediaDetail returned error: %v", err)
	}
	tv, err := service.MediaDetail(context.Background(), "tv", 202)
	if err != nil {
		t.Fatalf("tv MediaDetail returned error: %v", err)
	}

	if movie.MediaType != "movie" || movie.Title != "The Quiet Hour" || movie.ReleaseYear == nil || *movie.ReleaseYear != 2024 {
		t.Fatalf("movie detail = %#v, want movie title and 2024 release year", movie)
	}
	if movie.Certification == nil || *movie.Certification != "R" {
		t.Fatalf("movie certification = %#v, want R", movie.Certification)
	}
	if movie.NetworkOrStudio == nil || *movie.NetworkOrStudio != "Fieldline Pictures" {
		t.Fatalf("movie network/studio = %#v, want Fieldline Pictures", movie.NetworkOrStudio)
	}
	if movie.Country == nil || *movie.Country != "United States of America" {
		t.Fatalf("movie country = %#v, want United States of America", movie.Country)
	}
	if got, want := movie.Tags, []string{"small town"}; !slices.Equal(got, want) {
		t.Fatalf("movie tags = %#v, want %#v", got, want)
	}
	if len(movie.Directors) != 2 || movie.Directors[0].ID != 11 || movie.Directors[0].Name != "Anthony Russo" || movie.Directors[0].ProfilePath == nil || *movie.Directors[0].ProfilePath != "/anthony.jpg" || movie.Directors[1].Name != "Joe Russo" {
		t.Fatalf("movie directors = %#v, want deduplicated Anthony Russo and Joe Russo", movie.Directors)
	}
	if len(movie.Cast) != 1 || movie.Cast[0].Name != "Elaine Vosse" {
		t.Fatalf("movie cast = %#v, want Elaine Vosse", movie.Cast)
	}

	if tv.MediaType != "tv" || tv.Title != "Northwind" || tv.ReleaseYear == nil || *tv.ReleaseYear != 2025 {
		t.Fatalf("tv detail = %#v, want tv title and 2025 release year", tv)
	}
	if tv.SeasonCount == nil || *tv.SeasonCount != 2 || tv.EpisodeCount == nil || *tv.EpisodeCount != 16 {
		t.Fatalf("tv counts = seasons %#v episodes %#v, want 2 and 16", tv.SeasonCount, tv.EpisodeCount)
	}
	if tv.Runtime == nil || *tv.Runtime != 52 {
		t.Fatalf("tv runtime = %#v, want 52", tv.Runtime)
	}
	if tv.Certification == nil || *tv.Certification != "TV-MA" {
		t.Fatalf("tv certification = %#v, want TV-MA", tv.Certification)
	}
	if len(tv.Directors) != 1 || tv.Directors[0].ID != 20 || tv.Directors[0].Name != "Hana Sato" {
		t.Fatalf("tv directors = %#v, want Hana Sato", tv.Directors)
	}
	if len(tv.Seasons) != 1 || tv.Seasons[0].SeasonNumber != 1 || tv.Seasons[0].Rating10 == nil || *tv.Seasons[0].Rating10 != 8.2 {
		t.Fatalf("tv seasons = %#v, want normal season 1 only with rating", tv.Seasons)
	}
	if tv.Specials == nil || tv.Specials.SeasonNumber != 0 || tv.Specials.Name != "Specials" {
		t.Fatalf("tv specials = %#v, want season 0 Specials", tv.Specials)
	}
}

func TestMediaDetailAppliesCommunityStats(t *testing.T) {
	gateway := &stubGateway{
		movieDetail: json.RawMessage(`{
			"id": 101,
			"title": "The Quiet Hour",
			"release_date": "2024-03-01",
			"genres": [],
			"vote_average": 7.8,
			"vote_count": 900
		}`),
		tvDetail: json.RawMessage(`{
			"id": 202,
			"name": "Northwind",
			"first_air_date": "2025-01-10",
			"genres": [],
			"vote_average": 8.4,
			"vote_count": 1200,
			"seasons": [
				{
					"season_number": 0,
					"episode_count": 1,
					"name": "Specials",
					"vote_average": 8.6
				},
				{
					"season_number": 1,
					"episode_count": 8,
					"name": "Season 1",
					"vote_average": 8.2
				}
			]
		}`),
	}
	movieRating := 8.6
	showRating := 8.7
	seasonRating := 9.1
	specialsRating := 7.9
	service := NewService(gateway, WithCommunityStats(fakeCommunityStats{
		media: map[string]CommunityStats{
			"movie:101:main":  {Rating10: &movieRating, RatingCount: 4},
			"tv:202:main":     {Rating10: &showRating, RatingCount: 12},
			"tv:202:specials": {Rating10: &specialsRating, RatingCount: 2},
		},
		seasons: map[string]map[int]CommunityStats{
			"tv:202:main": {
				1: {Rating10: &seasonRating, RatingCount: 3},
			},
			"tv:202:specials": {
				0: {Rating10: &specialsRating, RatingCount: 2},
			},
		},
	}))

	movie, err := service.MediaDetail(context.Background(), "movie", 101)
	if err != nil {
		t.Fatalf("movie MediaDetail returned error: %v", err)
	}
	if movie.CommunityRating10 == nil || *movie.CommunityRating10 != 8.6 || movie.CommunityRatingCount != 4 {
		t.Fatalf("movie community stats = rating %#v count %d, want 8.6 and 4", movie.CommunityRating10, movie.CommunityRatingCount)
	}

	tv, err := service.MediaDetail(context.Background(), "tv", 202)
	if err != nil {
		t.Fatalf("tv MediaDetail returned error: %v", err)
	}
	if tv.CommunityRating10 == nil || *tv.CommunityRating10 != 8.7 || tv.CommunityRatingCount != 12 {
		t.Fatalf("tv community stats = rating %#v count %d, want 8.7 and 12", tv.CommunityRating10, tv.CommunityRatingCount)
	}
	if len(tv.Seasons) != 1 || tv.Seasons[0].CommunityRating10 == nil || *tv.Seasons[0].CommunityRating10 != 9.1 || tv.Seasons[0].CommunityRatingCount != 3 {
		t.Fatalf("tv season stats = %#v, want season 1 rating 9.1 count 3", tv.Seasons)
	}

	specials, err := service.SpecialsDetail(context.Background(), 202)
	if err != nil {
		t.Fatalf("SpecialsDetail returned error: %v", err)
	}
	if specials.CommunityRating10 == nil || *specials.CommunityRating10 != 7.9 || specials.CommunityRatingCount != 2 {
		t.Fatalf("specials community stats = rating %#v count %d, want 7.9 and 2", specials.CommunityRating10, specials.CommunityRatingCount)
	}
	if len(specials.Seasons) != 1 || specials.Seasons[0].CommunityRating10 == nil || *specials.Seasons[0].CommunityRating10 != 7.9 || specials.Seasons[0].CommunityRatingCount != 2 {
		t.Fatalf("specials season stats = %#v, want season 0 rating 7.9 count 2", specials.Seasons)
	}
}

func TestMediaDetailRefreshesCachedMedia(t *testing.T) {
	gateway := &stubGateway{
		movieDetail: json.RawMessage(`{
			"id": 101,
			"title": "The Quiet Hour",
			"release_date": "2024-03-01",
			"poster_path": "/quiet-new.jpg",
			"backdrop_path": "/quiet-bg.jpg",
			"genres": []
		}`),
		tvDetail: json.RawMessage(`{
			"id": 202,
			"name": "Northwind",
			"first_air_date": "2025-01-10",
			"poster_path": "/northwind-new.jpg",
			"genres": [],
			"seasons": [
				{
					"season_number": 0,
					"episode_count": 1,
					"name": "Specials",
					"air_date": "2025-06-01",
					"poster_path": "/northwind-specials-new.jpg"
				}
			]
		}`),
	}
	refresher := &fakeMediaCacheRefresher{}
	service := NewService(gateway, WithMediaCacheRefresher(refresher))

	if _, err := service.MediaDetail(context.Background(), "movie", 101); err != nil {
		t.Fatalf("MediaDetail returned error: %v", err)
	}
	if _, err := service.SpecialsDetail(context.Background(), 202); err != nil {
		t.Fatalf("SpecialsDetail returned error: %v", err)
	}
	// Repeat calls with identical metadata are deduplicated in memory.
	if _, err := service.MediaDetail(context.Background(), "movie", 101); err != nil {
		t.Fatalf("second MediaDetail returned error: %v", err)
	}
	want := []string{
		"movie:101:main:2024-03-01:/quiet-new.jpg",
		"tv:202:specials:2025-06-01:/northwind-specials-new.jpg",
	}
	if !slices.Equal(refresher.calls, want) {
		t.Fatalf("refresher calls = %#v, want %#v", refresher.calls, want)
	}

	failing := NewService(gateway, WithMediaCacheRefresher(&fakeMediaCacheRefresher{err: errors.New("db down")}))
	if _, err := failing.MediaDetail(context.Background(), "movie", 101); err != nil {
		t.Fatalf("MediaDetail with failing refresher returned error: %v, want nil", err)
	}
}

func TestMovieDetailMapsNextLaterMovieFromCollection(t *testing.T) {
	gateway := &stubGateway{
		movieDetail: json.RawMessage(`{
			"id": 101,
			"title": "The Quiet Hour",
			"original_title": "The Quiet Hour",
			"status": "Released",
			"release_date": "2024-03-01",
			"genres": [{ "id": 18, "name": "Drama" }],
			"runtime": 104,
			"vote_average": 7.8,
			"vote_count": 900,
			"belongs_to_collection": {
				"id": 55,
				"name": "The Quiet Hour Collection"
			}
		}`),
		collectionDetail: json.RawMessage(`{
			"id": 55,
			"name": "The Quiet Hour Collection",
			"parts": [
				{
					"id": 100,
					"title": "The Earlier Hour",
					"release_date": "2022-02-01",
					"poster_path": "/earlier.jpg",
					"backdrop_path": "/earlier-bg.jpg",
					"vote_average": 7.1,
					"vote_count": 300
				},
				{
					"id": 102,
					"title": "The Quiet Hour Returns",
					"release_date": "2025-06-13",
					"poster_path": "/quiet-returns.jpg",
					"backdrop_path": "/quiet-returns-bg.jpg",
					"vote_average": 8.1,
					"vote_count": 500
				},
				{
					"id": 103,
					"title": "The Loud Hour",
					"release_date": "2027-09-10",
					"poster_path": "/loud.jpg",
					"backdrop_path": "/loud-bg.jpg",
					"vote_average": 6.8,
					"vote_count": 200
				}
			]
		}`),
	}
	service := NewService(gateway)

	movie, err := service.MediaDetail(context.Background(), "movie", 101)
	if err != nil {
		t.Fatalf("MediaDetail returned error: %v", err)
	}

	if movie.NextMovie == nil {
		t.Fatalf("NextMovie = nil, want The Quiet Hour Returns")
	}
	if movie.NextMovie.ID != 102 || movie.NextMovie.Title != "The Quiet Hour Returns" {
		t.Fatalf("NextMovie = %#v, want id 102 The Quiet Hour Returns", movie.NextMovie)
	}
	if movie.NextMovie.ReleaseYear == nil || *movie.NextMovie.ReleaseYear != 2025 {
		t.Fatalf("NextMovie release year = %#v, want 2025", movie.NextMovie.ReleaseYear)
	}
}

func TestSpecialsSeasonEpisodesAndPersonDetailAreMapped(t *testing.T) {
	gateway := &stubGateway{
		tvDetail: json.RawMessage(`{
			"id": 202,
			"name": "Northwind",
			"original_name": "Northwind",
			"overview": "Cold open mystery.",
			"status": "Returning Series",
			"first_air_date": "2025-01-10",
			"genres": [{ "id": 9648, "name": "Mystery" }],
			"episode_run_time": [52],
			"number_of_seasons": 1,
			"number_of_episodes": 8,
			"poster_path": "/northwind.jpg",
			"backdrop_path": "/northwind-bg.jpg",
			"vote_average": 8.4,
			"vote_count": 1200,
			"networks": [{ "name": "Lumen+" }],
			"origin_country": ["US"],
			"seasons": [
				{
					"season_number": 0,
					"episode_count": 1,
					"poster_path": "/specials.jpg",
					"name": "Specials",
					"vote_average": 8.6,
					"air_date": "2025-12-20"
				},
				{
					"season_number": 1,
					"episode_count": 8,
					"poster_path": "/s1.jpg",
					"name": "Season 1"
				}
			]
		}`),
		season: json.RawMessage(`{
			"id": 500,
			"season_number": 1,
			"episodes": [
				{
					"id": 1,
					"episode_number": 1,
					"name": "Pilot",
					"overview": "A cold case opens.",
					"air_date": "2024-01-01",
					"runtime": 52,
					"vote_average": 8.1,
					"still_path": "/ep1.jpg",
					"episode_type": "finale"
				}
			]
		}`),
		person: json.RawMessage(`{
			"id": 303,
			"name": "Elaine Vosse",
			"profile_path": "/elaine.jpg",
			"known_for_department": "Acting",
			"biography": "Award-winning actor.",
			"combined_credits": {
				"cast": [
					{
						"id": 202,
						"media_type": "tv",
						"name": "Northwind",
						"poster_path": "/northwind.jpg",
						"first_air_date": "2025-01-10",
						"vote_average": 8.4,
						"vote_count": 1200
					}
				]
			}
		}`),
	}
	service := NewService(gateway)

	specials, err := service.SpecialsDetail(context.Background(), 202)
	if err != nil {
		t.Fatalf("SpecialsDetail returned error: %v", err)
	}
	if specials.Title != "Northwind: Specials" || specials.MediaVariant != "specials" {
		t.Fatalf("specials detail = %#v, want specials variant title", specials)
	}
	if specials.ParentTitle == nil || *specials.ParentTitle != "Northwind" {
		t.Fatalf("specials parentTitle = %#v, want Northwind", specials.ParentTitle)
	}
	if len(specials.Seasons) != 1 || specials.Seasons[0].SeasonNumber != 0 {
		t.Fatalf("specials seasons = %#v, want season 0 only", specials.Seasons)
	}

	episodes, err := service.SeasonEpisodes(context.Background(), "tv", 202, 1)
	if err != nil {
		t.Fatalf("SeasonEpisodes returned error: %v", err)
	}
	if len(episodes) != 1 || episodes[0].Title != "Pilot" || episodes[0].Runtime == nil || *episodes[0].Runtime != 52 {
		t.Fatalf("episodes = %#v, want Pilot with runtime 52", episodes)
	}
	episode, err := service.SeasonEpisode(context.Background(), "tv", 202, 1, 1)
	if err != nil {
		t.Fatalf("SeasonEpisode returned error: %v", err)
	}
	if episode.SeasonNumber != 1 || episode.EpisodeNumber != 1 || episode.Overview == nil || *episode.Overview != "A cold case opens." {
		t.Fatalf("episode detail = %#v, want season/episode and overview", episode)
	}

	person, err := service.PersonDetail(context.Background(), 303)
	if err != nil {
		t.Fatalf("PersonDetail returned error: %v", err)
	}
	if person.Name != "Elaine Vosse" || person.KnownForDepartment == nil || *person.KnownForDepartment != "Acting" {
		t.Fatalf("person = %#v, want Elaine Vosse Acting", person)
	}
	if len(person.CombinedCredits) != 1 || person.CombinedCredits[0].Title != "Northwind" {
		t.Fatalf("person credits = %#v, want Northwind", person.CombinedCredits)
	}

	directorGateway := &stubGateway{
		person: json.RawMessage(`{
			"id": 404,
			"name": "Nora Vance",
			"profile_path": "/nora.jpg",
			"known_for_department": "Directing",
			"biography": "Director.",
			"combined_credits": {
				"cast": [
					{
						"id": 101,
						"media_type": "movie",
						"title": "The Quiet Hour",
						"poster_path": "/quiet.jpg",
						"release_date": "2024-03-01",
						"vote_average": 7.8
					}
				],
				"crew": [
					{
						"id": 101,
						"media_type": "movie",
						"title": "The Quiet Hour",
						"job": "Director",
						"poster_path": "/quiet.jpg",
						"release_date": "2024-03-01",
						"vote_average": 7.8
					},
					{
						"id": 102,
						"media_type": "movie",
						"title": "Second Feature",
						"job": "Director",
						"poster_path": "/second.jpg",
						"release_date": "2025-05-01",
						"vote_average": 8.1
					},
					{
						"id": 103,
						"media_type": "movie",
						"title": "Only Produced",
						"job": "Producer"
					}
				]
			}
		}`),
	}
	director, err := NewService(directorGateway).PersonDetail(context.Background(), 404)
	if err != nil {
		t.Fatalf("director PersonDetail returned error: %v", err)
	}
	if len(director.CombinedCredits) != 2 || director.CombinedCredits[0].ID != 101 || director.CombinedCredits[1].ID != 102 {
		t.Fatalf("director combined credits = %#v, want deduplicated directed credits 101 and 102", director.CombinedCredits)
	}
}

type stubGateway struct {
	search           json.RawMessage
	searchByQuery    map[string]json.RawMessage
	trending         json.RawMessage
	discover         json.RawMessage
	movieGenres      json.RawMessage
	movieDetail      json.RawMessage
	tvDetail         json.RawMessage
	collectionDetail json.RawMessage
	season           json.RawMessage
	person           json.RawMessage

	mu            sync.Mutex
	searchQueries []string
}

func (s *stubGateway) SearchMulti(_ context.Context, query string, _ int) (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.searchQueries = append(s.searchQueries, query)
	if s.searchByQuery != nil {
		if payload, ok := s.searchByQuery[query]; ok {
			return payload, nil
		}
		return json.RawMessage(`{"page":1,"total_pages":0,"total_results":0,"results":[]}`), nil
	}
	return s.search, nil
}

func (s *stubGateway) Trending(_ context.Context, _ string, _ string, _ int) (json.RawMessage, error) {
	return s.trending, nil
}

func (s *stubGateway) Discover(_ context.Context, _ string, _ string, _ *int, _ *int, _ int) (json.RawMessage, error) {
	return s.discover, nil
}

func (s *stubGateway) Genres(_ context.Context, _ string) (json.RawMessage, error) {
	return s.movieGenres, nil
}

func (s *stubGateway) FindByIMDbID(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

func (s *stubGateway) SearchTitle(context.Context, string, string, *int) (json.RawMessage, error) {
	return json.RawMessage(`{"results":[]}`), nil
}

func (s *stubGateway) MediaDetail(_ context.Context, mediaType string, _ int) (json.RawMessage, error) {
	if mediaType == "movie" {
		return s.movieDetail, nil
	}
	return s.tvDetail, nil
}

func (s *stubGateway) CollectionDetail(_ context.Context, _ int) (json.RawMessage, error) {
	return s.collectionDetail, nil
}

func (s *stubGateway) SeasonDetail(_ context.Context, _ int, _ int) (json.RawMessage, error) {
	return s.season, nil
}

func (s *stubGateway) PersonDetail(_ context.Context, _ int) (json.RawMessage, error) {
	return s.person, nil
}

func (s *stubGateway) WatchProviders(_ context.Context, _ string, _ int, _ string) (json.RawMessage, error) {
	return json.RawMessage(`{"id":1,"results":{}}`), nil
}

type fakeMediaCacheRefresher struct {
	err          error
	calls        []string
	artworkCalls [][]MediaArtworkSync
}

func (f *fakeMediaCacheRefresher) SyncMedia(_ context.Context, mediaType string, tmdbID int64, variant string, detail MediaDetail) error {
	date := "nil"
	if detail.ReleaseDate != nil {
		date = *detail.ReleaseDate
	}
	poster := "nil"
	if detail.PosterPath != nil {
		poster = *detail.PosterPath
	}
	f.calls = append(f.calls, mediaType+":"+strconv.FormatInt(tmdbID, 10)+":"+variant+":"+date+":"+poster)
	return f.err
}

func (f *fakeMediaCacheRefresher) SyncMediaArtworkBatch(_ context.Context, items []MediaArtworkSync) error {
	copied := make([]MediaArtworkSync, len(items))
	copy(copied, items)
	f.artworkCalls = append(f.artworkCalls, copied)
	return f.err
}

type fakeCommunityStats struct {
	media   map[string]CommunityStats
	seasons map[string]map[int]CommunityStats
}

func (f fakeCommunityStats) MediaCommunityStats(_ context.Context, mediaType string, tmdbID int64, variant string) (CommunityStats, error) {
	return f.media[communityStatsKey(mediaType, tmdbID, variant)], nil
}

func (f fakeCommunityStats) SeasonCommunityStats(_ context.Context, mediaType string, tmdbID int64, variant string) (map[int]CommunityStats, error) {
	return f.seasons[communityStatsKey(mediaType, tmdbID, variant)], nil
}

func communityStatsKey(mediaType string, tmdbID int64, variant string) string {
	return mediaType + ":" + strconv.FormatInt(tmdbID, 10) + ":" + variant
}

func TestInvalidCatalogParametersAreBadRequests(t *testing.T) {
	service := NewService(&stubGateway{})
	ctx := context.Background()

	_, err := service.Discover(ctx, "", "popularity.desc", nil, nil, 1)
	testutil.AssertHTTPError(t, err, http.StatusBadRequest, "mediaType must be movie or tv")
	_, err = service.MediaDetail(ctx, "foo", 1)
	testutil.AssertHTTPError(t, err, http.StatusBadRequest, "mediaType must be movie or tv")
	_, err = service.SeasonEpisodes(ctx, "movie", 1, 1)
	testutil.AssertHTTPError(t, err, http.StatusBadRequest, "Episodes are only available for TV media")
	_, err = service.SeasonEpisode(ctx, "movie", 1, 1, 1)
	testutil.AssertHTTPError(t, err, http.StatusBadRequest, "Episodes are only available for TV media")
	_, err = service.Trending(ctx, "movie", "month", 1)
	testutil.AssertHTTPError(t, err, http.StatusBadRequest, "window must be day or week")
}
