package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.dto.response.ReviewResponse;
import com.quacktrack.repository.MediaRepository;
import com.quacktrack.repository.UserRepository;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.test.util.ReflectionTestUtils;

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
}
