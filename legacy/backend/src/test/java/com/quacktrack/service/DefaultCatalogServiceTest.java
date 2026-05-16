package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import com.quacktrack.dto.response.MediaDetailResponse;
import com.quacktrack.dto.response.MediaSummaryResponse;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.dto.response.PersonDetailResponse;
import com.quacktrack.dto.response.SearchResultResponse;
import com.quacktrack.dto.response.SeasonEpisodeResponse;
import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.repository.CommunityRatingRepository;
import com.quacktrack.repository.MediaRepository;
import java.lang.reflect.Field;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

class DefaultCatalogServiceTest {

    private final ObjectMapper objectMapper = new ObjectMapper();

    @Test
    void searchMultiMapsMovieTvAndPeopleResults() throws Exception {
        StubTmdbGateway gateway = new StubTmdbGateway(objectMapper)
                .withSearch("""
                        {
                          "page": 1,
                          "total_pages": 3,
                          "total_results": 32,
                          "results": [
                            {
                              "media_type": "movie",
                              "id": 101,
                              "title": "The Quiet Hour",
                              "poster_path": "/quiet.jpg",
                              "backdrop_path": "/quiet-bg.jpg",
                              "release_date": "2024-03-01",
                              "vote_average": 7.8,
                              "vote_count": 900
                            },
                            {
                              "media_type": "tv",
                              "id": 202,
                              "name": "Northwind",
                              "poster_path": "/northwind.jpg",
                              "backdrop_path": "/northwind-bg.jpg",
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
                        }
                        """);

        DefaultCatalogService service = new DefaultCatalogService(
                gateway,
                objectMapper,
                mock(MediaRepository.class),
                mock(CommunityRatingRepository.class)
        );

        PagedResponse<SearchResultResponse> response = service.searchMulti("quiet", 1);

        assertEquals(3, response.content().size());
        assertEquals(1, response.page());
        assertEquals(3, response.totalPages());
        assertFalse(response.last());

        SearchResultResponse movie = response.content().get(0);
        assertEquals("media", movie.resultType());
        assertEquals("movie", movie.mediaType());
        assertEquals("The Quiet Hour", movie.title());
        assertEquals(2024, movie.releaseYear());
        assertEquals("/quiet.jpg", movie.posterPath());
        assertEquals(78, movie.communityScore100());

        SearchResultResponse tv = response.content().get(1);
        assertEquals("tv", tv.mediaType());
        assertEquals("Northwind", tv.title());
        assertEquals(2025, tv.releaseYear());

        SearchResultResponse person = response.content().get(2);
        assertEquals("person", person.resultType());
        assertEquals("Elaine Vosse", person.title());
        assertEquals("/elaine.jpg", person.profilePath());
        assertEquals("Acting", person.knownForDepartment());
    }

    @Test
    void trendingAndDiscoverMapGenreNamesAndScores() throws Exception {
        StubTmdbGateway gateway = new StubTmdbGateway(objectMapper)
                .withMovieGenres("""
                        {
                          "genres": [
                            { "id": 18, "name": "Drama" },
                            { "id": 9648, "name": "Mystery" }
                          ]
                        }
                        """)
                .withTrending("""
                        {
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
                        }
                        """)
                .withDiscover("""
                        {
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
                        }
                        """);

        DefaultCatalogService service = new DefaultCatalogService(
                gateway,
                objectMapper,
                mock(MediaRepository.class),
                mock(CommunityRatingRepository.class)
        );

        PagedResponse<MediaSummaryResponse> trending = service.getTrending("movie", "week", 1);
        PagedResponse<MediaSummaryResponse> discover = service.discover("movie", "popularity.desc", null, 2024, 1);

        MediaSummaryResponse trendingItem = trending.content().get(0);
        assertEquals(List.of("Drama", "Mystery"), trendingItem.genreNames());
        assertEquals(7.8, trendingItem.rating10());
        assertEquals(78, trendingItem.communityScore100());

        MediaSummaryResponse discoverItem = discover.content().get(0);
        assertEquals("Lantern Road", discoverItem.title());
        assertEquals(List.of("Drama"), discoverItem.genreNames());
        assertTrue(discover.last());
    }

    @Test
    void movieAndTvDetailMappingIncludesCatalogFields() throws Exception {
        StubTmdbGateway gateway = new StubTmdbGateway(objectMapper)
                .withMovieDetail("""
                        {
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
                            ]
                          },
                          "keywords": {
                            "keywords": [{ "id": 1, "name": "small town" }]
                          }
                        }
                        """)
                .withTvDetail("""
                        {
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
                            ]
                          },
                          "keywords": {
                            "results": [{ "id": 2, "name": "ice storm" }]
                          }
                        }
                        """);

        MediaRepository mediaRepository = mock(MediaRepository.class);
        CommunityRatingRepository communityRatingRepository = mock(CommunityRatingRepository.class);
        UUID tvMediaId = UUID.randomUUID();
        MediaEntity tvMedia = new MediaEntity(MediaKind.tv, 202, "Northwind");
        setId(tvMedia, tvMediaId);
        when(mediaRepository.findByMediaTypeAndTmdbId(MediaKind.tv, 202)).thenReturn(Optional.of(tvMedia));
        when(communityRatingRepository.forMedia(tvMediaId))
                .thenReturn(new CommunityRatingRepository.RatingStats(8.7, 12));
        when(communityRatingRepository.forSeasons(tvMediaId))
                .thenReturn(Map.of(1, new CommunityRatingRepository.RatingStats(9.1, 3)));
        DefaultCatalogService service = new DefaultCatalogService(
                gateway,
                objectMapper,
                mediaRepository,
                communityRatingRepository
        );

        MediaDetailResponse movie = service.getMediaDetail("movie", 101);
        MediaDetailResponse tv = service.getMediaDetail("tv", 202);

        assertEquals("movie", movie.mediaType());
        assertEquals(2024, objectMapper.valueToTree(movie).path("releaseYear").asInt());
        assertEquals("R", movie.certification());
        assertEquals("Fieldline Pictures", movie.networkOrStudio());
        assertEquals("United States of America", movie.country());
        assertEquals(List.of("small town"), movie.tags());

        assertEquals("tv", tv.mediaType());
        assertEquals(2025, objectMapper.valueToTree(tv).path("releaseYear").asInt());
        assertEquals(2, tv.seasonCount());
        assertEquals(16, tv.episodeCount());
        assertEquals(8.4, tv.rating10());
        assertEquals(8.7, tv.communityRating10());
        assertEquals(12, tv.communityRatingCount());
        assertEquals("Lumen+", tv.networkOrStudio());
        assertEquals("TV-MA", tv.certification());
        assertEquals(1, tv.seasons().size());
        assertEquals(8.2, tv.seasons().get(0).rating10());
        assertEquals(9.1, tv.seasons().get(0).communityRating10());
        assertEquals(3, tv.seasons().get(0).communityRatingCount());
    }

    @Test
    void movieDetailMapsNextLaterMovieFromCollection() throws Exception {
        StubTmdbGateway gateway = new StubTmdbGateway(objectMapper)
                .withMovieDetail("""
                        {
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
                        }
                        """)
                .withCollectionDetail("""
                        {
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
                              "id": 101,
                              "title": "The Quiet Hour",
                              "release_date": "2024-03-01",
                              "poster_path": "/quiet.jpg",
                              "backdrop_path": "/quiet-bg.jpg",
                              "vote_average": 7.8,
                              "vote_count": 900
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
                        }
                        """);

        DefaultCatalogService service = new DefaultCatalogService(
                gateway,
                objectMapper,
                mock(MediaRepository.class),
                mock(CommunityRatingRepository.class)
        );

        MediaDetailResponse movie = service.getMediaDetail("movie", 101);

        assertNotNull(movie.nextMovie());
        assertEquals(102, movie.nextMovie().id());
        assertEquals("movie", movie.nextMovie().mediaType());
        assertEquals("The Quiet Hour Returns", movie.nextMovie().title());
        assertEquals(2025, movie.nextMovie().releaseYear());
        assertEquals("/quiet-returns.jpg", movie.nextMovie().posterPath());
    }

    @Test
    void tvDetailMappingExposesSpecialsSeparatelyFromNormalSeasons() throws Exception {
        StubTmdbGateway gateway = new StubTmdbGateway(objectMapper)
                .withTvDetail("""
                        {
                          "id": 202,
                          "name": "Northwind",
                          "original_name": "Northwind",
                          "status": "Returning Series",
                          "number_of_seasons": 1,
                          "number_of_episodes": 8,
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
                          ]
                        }
                        """);

        DefaultCatalogService service = new DefaultCatalogService(
                gateway,
                objectMapper,
                mock(MediaRepository.class),
                mock(CommunityRatingRepository.class)
        );

        MediaDetailResponse tv = service.getMediaDetail("tv", 202);

        assertEquals("main", tv.mediaVariant());
        assertEquals(1, tv.seasons().size());
        assertEquals(1, tv.seasons().get(0).seasonNumber());
        assertNotNull(tv.specials());
        assertEquals(0, tv.specials().seasonNumber());
        assertEquals("Specials", tv.specials().name());
        assertEquals(1, tv.specials().episodeCount());
        assertEquals("/specials.jpg", tv.specials().posterPath());
        assertEquals(8.6, tv.specials().rating10());

        MediaDetailResponse specials = service.getSpecialsDetail(202);

        assertEquals("Northwind: Specials", specials.title());
        assertEquals("specials", specials.mediaVariant());
        assertEquals("Northwind", specials.parentTitle());
        assertEquals(1, specials.seasons().size());
        assertEquals(0, specials.seasons().get(0).seasonNumber());
    }

    @Test
    void seasonEpisodesAndPersonDetailAreMapped() throws Exception {
        StubTmdbGateway gateway = new StubTmdbGateway(objectMapper)
                .withSeason("""
                        {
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
                        }
                        """)
                .withPerson("""
                        {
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
                        }
                        """);

        DefaultCatalogService service = new DefaultCatalogService(
                gateway,
                objectMapper,
                mock(MediaRepository.class),
                mock(CommunityRatingRepository.class)
        );

        List<SeasonEpisodeResponse> episodes = service.getSeasonEpisodes("tv", 202, 1);
        PersonDetailResponse person = service.getPersonDetail(303);

        assertEquals(1, episodes.size());
        assertEquals("Pilot", episodes.get(0).title());
        assertEquals(52, episodes.get(0).runtime());
        assertEquals("finale", episodes.get(0).episodeType());

        var episode = service.getSeasonEpisode("tv", 202, 1, 1);
        assertEquals(1, episode.seasonNumber());
        assertEquals(1, episode.episodeNumber());
        assertEquals("A cold case opens.", episode.overview());
        assertEquals("finale", episode.episodeType());

        assertEquals("Elaine Vosse", person.name());
        assertEquals("Acting", person.knownForDepartment());
        assertEquals(1, person.combinedCredits().size());
        assertEquals("Northwind", person.combinedCredits().get(0).title());
    }

    private static void setId(MediaEntity media, UUID id) throws Exception {
        Field field = MediaEntity.class.getDeclaredField("id");
        field.setAccessible(true);
        field.set(media, id);
    }

    private static final class StubTmdbGateway implements TmdbGateway {

        private final ObjectMapper objectMapper;
        private JsonNode search;
        private JsonNode trending;
        private JsonNode discover;
        private JsonNode movieDetail;
        private JsonNode tvDetail;
        private JsonNode collectionDetail;
        private JsonNode season;
        private JsonNode person;
        private JsonNode movieGenres;
        private JsonNode tvGenres;

        private StubTmdbGateway(ObjectMapper objectMapper) {
            this.objectMapper = objectMapper;
        }

        private StubTmdbGateway withSearch(String value) throws Exception {
            this.search = objectMapper.readTree(value);
            return this;
        }

        private StubTmdbGateway withTrending(String value) throws Exception {
            this.trending = objectMapper.readTree(value);
            return this;
        }

        private StubTmdbGateway withDiscover(String value) throws Exception {
            this.discover = objectMapper.readTree(value);
            return this;
        }

        private StubTmdbGateway withMovieDetail(String value) throws Exception {
            this.movieDetail = objectMapper.readTree(value);
            return this;
        }

        private StubTmdbGateway withTvDetail(String value) throws Exception {
            this.tvDetail = objectMapper.readTree(value);
            return this;
        }

        private StubTmdbGateway withCollectionDetail(String value) throws Exception {
            this.collectionDetail = objectMapper.readTree(value);
            return this;
        }

        private StubTmdbGateway withSeason(String value) throws Exception {
            this.season = objectMapper.readTree(value);
            return this;
        }

        private StubTmdbGateway withPerson(String value) throws Exception {
            this.person = objectMapper.readTree(value);
            return this;
        }

        private StubTmdbGateway withMovieGenres(String value) throws Exception {
            this.movieGenres = objectMapper.readTree(value);
            return this;
        }

        @Override
        public JsonNode searchMulti(String query, int page) {
            return search;
        }

        @Override
        public JsonNode getTrending(String mediaType, String window, int page) {
            return trending;
        }

        @Override
        public JsonNode discover(String mediaType, String sort, Integer genre, Integer year, int page) {
            return discover;
        }

        @Override
        public JsonNode getMediaDetail(String mediaType, int tmdbId) {
            return "movie".equals(mediaType) ? movieDetail : tvDetail;
        }

        @Override
        public JsonNode getCollectionDetail(int collectionId) {
            return collectionDetail;
        }

        @Override
        public JsonNode getSeasonDetail(int tmdbId, int seasonNumber) {
            return season;
        }

        @Override
        public JsonNode getPersonDetail(int personId) {
            return person;
        }

        @Override
        public JsonNode getGenres(String mediaType) {
            return "movie".equals(mediaType) ? movieGenres : tvGenres;
        }
    }
}
