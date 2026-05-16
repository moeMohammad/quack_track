package com.quacktrack.controller;

import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.quacktrack.dto.response.MediaDetailResponse;
import com.quacktrack.dto.response.MediaSummaryResponse;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.dto.response.PersonCreditResponse;
import com.quacktrack.dto.response.PersonDetailResponse;
import com.quacktrack.dto.response.SearchResultResponse;
import com.quacktrack.exception.GlobalExceptionHandler;
import com.quacktrack.exception.UpstreamApiException;
import com.quacktrack.service.CatalogService;
import java.util.List;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpStatus;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;

class CatalogControllerTest {

    @Test
    void searchEndpointReturnsPagedMixedResults() throws Exception {
        CatalogService service = new StubCatalogService();
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new CatalogController(service))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(get("/api/search/multi").param("q", "quiet").param("page", "2"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.page").value(2))
                .andExpect(jsonPath("$.content[0].resultType").value("media"))
                .andExpect(jsonPath("$.content[1].resultType").value("person"));
    }

    @Test
    void mediaDetailEndpointMapsServiceResponse() throws Exception {
        CatalogService service = new StubCatalogService();
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new CatalogController(service))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(get("/api/media/movie/101"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.mediaType").value("movie"))
                .andExpect(jsonPath("$.title").value("The Quiet Hour"))
                .andExpect(jsonPath("$.communityRating10").value(8.6))
                .andExpect(jsonPath("$.communityRatingCount").value(4));
    }

    @Test
    void upstreamErrorsAreMappedByGlobalHandler() throws Exception {
        CatalogService service = new FailingCatalogService();
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new CatalogController(service))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(get("/api/media/movie/999"))
                .andExpect(status().isNotFound())
                .andExpect(jsonPath("$.message").value("TMDB item not found"));
    }

    private static class StubCatalogService implements CatalogService {

        @Override
        public PagedResponse<SearchResultResponse> searchMulti(String query, int page) {
            return new PagedResponse<>(
                    List.of(
                            new SearchResultResponse("media", 101, "movie", "The Quiet Hour", 2024, "/quiet.jpg", null, 7.8, 78, 900, null),
                            new SearchResultResponse("person", 303, null, "Elaine Vosse", null, null, "/elaine.jpg", null, null, null, "Acting")
                    ),
                    page,
                    2,
                    4,
                    2,
                    true
            );
        }

        @Override
        public PagedResponse<MediaSummaryResponse> getTrending(String mediaType, String window, int page) {
            throw new UnsupportedOperationException();
        }

        @Override
        public PagedResponse<MediaSummaryResponse> discover(String mediaType, String sort, Integer genre, Integer year, int page) {
            throw new UnsupportedOperationException();
        }

        @Override
        public MediaDetailResponse getMediaDetail(String mediaType, int tmdbId) {
            return new MediaDetailResponse(
                    101,
                    "movie",
                    "The Quiet Hour",
                    "The Quiet Hour",
                    "A haunting mystery.",
                    "Released",
                    List.of("Drama"),
                    121,
                    0,
                    1,
                    "Fieldline Pictures",
                    "United States of America",
                    "R",
                    "/quiet.jpg",
                    "/quiet-bg.jpg",
                    7.8,
                    78,
                    900,
                    8.6,
                    4L,
                    List.of(),
                    List.of("small town"),
                    List.of()
            );
        }

        @Override
        public MediaDetailResponse getSpecialsDetail(int tmdbId) {
            return getMediaDetail("tv", tmdbId);
        }

        @Override
        public List<com.quacktrack.dto.response.SeasonEpisodeResponse> getSeasonEpisodes(String mediaType, int tmdbId, int seasonNumber) {
            throw new UnsupportedOperationException();
        }

        @Override
        public com.quacktrack.dto.response.EpisodeDetailResponse getSeasonEpisode(
                String mediaType,
                int tmdbId,
                int seasonNumber,
                int episodeNumber
        ) {
            throw new UnsupportedOperationException();
        }

        @Override
        public PersonDetailResponse getPersonDetail(int personId) {
            return new PersonDetailResponse(
                    303,
                    "Elaine Vosse",
                    "/elaine.jpg",
                    "Acting",
                    "Award-winning actor.",
                    List.of(new PersonCreditResponse(202, "tv", "Northwind", 2025, "/northwind.jpg", 8.4, 84))
            );
        }
    }

    private static final class FailingCatalogService extends StubCatalogService {

        @Override
        public MediaDetailResponse getMediaDetail(String mediaType, int tmdbId) {
            throw new UpstreamApiException(HttpStatus.NOT_FOUND, "TMDB item not found");
        }
    }
}
