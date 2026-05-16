package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.quacktrack.dto.response.ActorSummaryResponse;
import com.quacktrack.dto.response.FeedMediaSummaryResponse;
import com.quacktrack.dto.response.MediaDetailResponse;
import com.quacktrack.dto.response.MediaSeasonResponse;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.dto.response.ReviewResponse;
import com.quacktrack.dto.response.SeasonEpisodeResponse;
import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.repository.MediaRepository;
import com.quacktrack.repository.UserRepository;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpStatus;
import org.mockito.ArgumentCaptor;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.test.util.ReflectionTestUtils;
import org.springframework.web.server.ResponseStatusException;

class ReviewServiceTest {

    @Test
    void wilsonScoreDiscountsTinyPerfectSamples() {
        double onePerfectVote = ReviewService.wilsonLowerBound(1, 0);
        double manyStrongVotes = ReviewService.wilsonLowerBound(90, 10);

        assertTrue(manyStrongVotes > onePerfectVote);
    }

    @Test
    void seasonZeroReviewsAreAcceptedForTmdbSpecials() {
        ReviewService service = new ReviewService(
                mock(JdbcTemplate.class),
                mock(MediaCatalogService.class),
                mock(MediaRepository.class),
                mock(UserRepository.class),
                mock(CatalogService.class)
        );

        PagedResponse<ReviewResponse> seasonResponse = service.listReviews(
                null, "tv", 202, "season", 0, null, "top", 0, 20);
        PagedResponse<ReviewResponse> episodeResponse = service.listReviews(
                null, "tv", 202, "episode", 0, 1, "top", 0, 20);

        assertTrue(seasonResponse.content().isEmpty());
        assertTrue(episodeResponse.content().isEmpty());
    }

    @Test
    @SuppressWarnings({"unchecked", "rawtypes"})
    void reviewOwnerLookupRequiresActiveAuthor() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        when(jdbc.queryForObject(anyString(), any(RowMapper.class), any(Object[].class))).thenReturn(null);
        ReviewService service = new ReviewService(
                jdbc,
                mock(MediaCatalogService.class),
                mock(MediaRepository.class),
                mock(UserRepository.class),
                mock(CatalogService.class)
        );

        ReflectionTestUtils.invokeMethod(service, "requireReviewOwner", UUID.randomUUID());

        ArgumentCaptor<String> sql = ArgumentCaptor.forClass(String.class);
        verify(jdbc).queryForObject(sql.capture(), any(RowMapper.class), any(Object[].class));
        assertTrue(sql.getValue().contains("u.is_active = true"));
    }

    @Test
    void movieReviewsAreBlockedBeforeReleaseDate() {
        CatalogService catalogService = mock(CatalogService.class);
        ReviewService service = reviewServiceForSuccessfulWrite(catalogService, MediaKind.movie, 101, "Future Film");
        when(catalogService.getMediaDetail("movie", 101))
                .thenReturn(mediaDetail("movie", "Future Film", "In Production", "2099-01-10", List.of()));

        ResponseStatusException exception = assertThrows(ResponseStatusException.class, () ->
                service.upsertReview(UUID.randomUUID(), "movie", 101, "media", null, null, "Still waiting.", null)
        );

        assertEquals(HttpStatus.BAD_REQUEST, exception.getStatusCode());
        assertEquals("This movie has not been released yet", exception.getReason());
    }

    @Test
    void showReviewsAreBlockedBeforePremiereDate() {
        CatalogService catalogService = mock(CatalogService.class);
        ReviewService service = reviewServiceForSuccessfulWrite(catalogService, MediaKind.tv, 202, "Future Show");
        when(catalogService.getMediaDetail("tv", 202))
                .thenReturn(mediaDetail("tv", "Future Show", "Returning Series", "2099-01-10", List.of()));

        ResponseStatusException exception = assertThrows(ResponseStatusException.class, () ->
                service.upsertReview(UUID.randomUUID(), "tv", 202, "media", null, null, "Still waiting.", null)
        );

        assertEquals(HttpStatus.BAD_REQUEST, exception.getStatusCode());
        assertEquals("This show has not premiered yet", exception.getReason());
    }

    @Test
    void seasonReviewsAreBlockedUntilFirstEpisodeAirs() {
        CatalogService catalogService = mock(CatalogService.class);
        ReviewService service = reviewServiceForSuccessfulWrite(catalogService, MediaKind.tv, 202, "Future Show");
        when(catalogService.getMediaDetail("tv", 202)).thenReturn(mediaDetail(
                "tv",
                "Future Show",
                "Returning Series",
                "2026-01-10",
                List.of(new MediaSeasonResponse(1, "Season 1", 2, null, null, null, null, "2099-01-10"))
        ));

        ResponseStatusException exception = assertThrows(ResponseStatusException.class, () ->
                service.upsertReview(UUID.randomUUID(), "tv", 202, "season", 1, null, "Still waiting.", null)
        );

        assertEquals(HttpStatus.BAD_REQUEST, exception.getStatusCode());
        assertEquals("This season has not premiered yet", exception.getReason());
    }

    @Test
    void seasonReviewsUseFirstEpisodeAirDateWhenSeasonAirDateIsMissing() {
        CatalogService catalogService = mock(CatalogService.class);
        ReviewService service = reviewServiceForSuccessfulWrite(catalogService, MediaKind.tv, 202, "Future Show");
        when(catalogService.getMediaDetail("tv", 202)).thenReturn(mediaDetail(
                "tv",
                "Future Show",
                "Returning Series",
                "2026-01-10",
                List.of(new MediaSeasonResponse(1, "Season 1", 2, null, null, null, null, null))
        ));
        when(catalogService.getSeasonEpisodes("tv", 202, 1)).thenReturn(List.of(
                new SeasonEpisodeResponse(11, 1, "Pilot", "2020-01-10", 45, null, null),
                new SeasonEpisodeResponse(12, 2, "Next", "2099-01-17", 45, null, null)
        ));

        ReviewResponse response = service.upsertReview(
                UUID.randomUUID(), "tv", 202, "season", 1, null, "The premiere is enough.", "good");

        assertEquals("review body", response.body());
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private ReviewService reviewServiceForSuccessfulWrite(
            CatalogService catalogService,
            MediaKind kind,
            long tmdbId,
            String title
    ) {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        MediaCatalogService mediaCatalogService = mock(MediaCatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        MediaEntity media = new MediaEntity(kind, tmdbId, title);
        ReflectionTestUtils.setField(media, "id", UUID.randomUUID());

        when(mediaCatalogService.resolveOrCreate(kind, tmdbId)).thenReturn(media);
        when(jdbc.query(anyString(), any(RowMapper.class), any(Object[].class))).thenReturn(List.of());
        when(jdbc.queryForObject(anyString(), any(Class.class), any(Object[].class))).thenReturn(UUID.randomUUID());
        when(jdbc.queryForObject(anyString(), any(RowMapper.class), any(Object[].class))).thenReturn(reviewResponse());

        return new ReviewService(
                jdbc,
                mediaCatalogService,
                mediaRepository,
                mock(UserRepository.class),
                catalogService
        );
    }

    private MediaDetailResponse mediaDetail(
            String mediaType,
            String title,
            String status,
            String releaseDate,
            List<MediaSeasonResponse> seasons
    ) {
        return new MediaDetailResponse(
                101,
                mediaType,
                title,
                title,
                "Overview",
                status,
                releaseDate,
                List.of(),
                null,
                seasons.size(),
                0,
                null,
                null,
                null,
                null,
                null,
                null,
                null,
                null,
                null,
                null,
                List.of(),
                List.of(),
                seasons,
                "main",
                null,
                null,
                null
        );
    }

    private ReviewResponse reviewResponse() {
        UUID reviewId = UUID.randomUUID();
        return new ReviewResponse(
                reviewId,
                new ActorSummaryResponse(UUID.randomUUID(), "viewer", null),
                new FeedMediaSummaryResponse("tv", 202, "Northwind", null),
                "media",
                null,
                null,
                "good",
                "review body",
                OffsetDateTime.now(),
                OffsetDateTime.now(),
                0,
                0,
                0,
                null,
                true,
                "public"
        );
    }
}
