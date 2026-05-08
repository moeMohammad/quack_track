package com.quacktrack.controller;

import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.verify;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.delete;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.put;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.quacktrack.dto.response.ActorSummaryResponse;
import com.quacktrack.dto.response.FeedMediaSummaryResponse;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.dto.response.ReviewResponse;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.ModerationService;
import com.quacktrack.service.ReviewService;
import com.quacktrack.service.SessionService;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.webmvc.test.autoconfigure.AutoConfigureMockMvc;
import org.springframework.http.MediaType;
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import org.springframework.test.web.servlet.MockMvc;

@SpringBootTest
@AutoConfigureMockMvc
class ReviewControllerTest {

    @Autowired
    private MockMvc mockMvc;

    @MockitoBean
    private ReviewService reviewService;

    @MockitoBean
    private ModerationService moderationService;

    @MockitoBean
    private SessionService sessionService;

    @Test
    void listsEpisodeReviewsWithVotesForAnonymousViewer() throws Exception {
        UUID reviewId = UUID.randomUUID();
        given(reviewService.listReviews(
                null, "tv", 202L, "episode", 1, 2, "top", 0, 20
        )).willReturn(new PagedResponse<>(
                List.of(review(reviewId, "episode", 1, 2, "good", null, false, 12, 2)),
                0,
                20,
                1,
                1,
                true
        ));

        mockMvc.perform(get("/api/media/tv/202/reviews")
                        .param("target", "episode")
                        .param("season", "1")
                        .param("episode", "2")
                        .param("sort", "top"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.content[0].id").value(reviewId.toString()))
                .andExpect(jsonPath("$.content[0].targetType").value("episode"))
                .andExpect(jsonPath("$.content[0].sentiment").value("good"))
                .andExpect(jsonPath("$.content[0].body").value("**Sharp** review"))
                .andExpect(jsonPath("$.content[0].upvoteCount").value(12))
                .andExpect(jsonPath("$.content[0].downvoteCount").value(2))
                .andExpect(jsonPath("$.content[0].viewerVote").doesNotExist())
                .andExpect(jsonPath("$.content[0].ownedByViewer").value(false));
    }

    @Test
    void authenticatedViewerCanUpsertOwnSeasonReview() throws Exception {
        UUID userId = UUID.randomUUID();
        UUID reviewId = UUID.randomUUID();
        given(sessionService.findPrincipal("raw-token")).willReturn(Optional.of(
                new SessionPrincipal(userId, "duck@example.com", "Duck Fan", "", null, null)
        ));
        given(reviewService.upsertReview(
                eq(userId), eq("tv"), eq(202L), eq("season"), eq(1), eq(null), eq("Loved it"), eq("good")
        )).willReturn(review(reviewId, "season", 1, null, "good", null, true, 0, 0));

        mockMvc.perform(put("/api/media/tv/202/reviews")
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token"))
                        .param("target", "season")
                        .param("season", "1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"body\":\"Loved it\",\"sentiment\":\"good\"}"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.id").value(reviewId.toString()))
                .andExpect(jsonPath("$.targetType").value("season"))
                .andExpect(jsonPath("$.ownedByViewer").value(true));
    }

    @Test
    void getsSharedReviewForAnonymousViewer() throws Exception {
        UUID reviewId = UUID.randomUUID();
        given(reviewService.getReview(null, reviewId))
                .willReturn(review(reviewId, "episode", 1, 3, "good", null, false, 7, 1));

        mockMvc.perform(get("/api/reviews/{reviewId}", reviewId))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.id").value(reviewId.toString()))
                .andExpect(jsonPath("$.media.title").value("Northwind"))
                .andExpect(jsonPath("$.targetType").value("episode"))
                .andExpect(jsonPath("$.seasonNumber").value(1))
                .andExpect(jsonPath("$.episodeNumber").value(3));

        verify(reviewService).getReview(null, reviewId);
    }

    @Test
    void votingRequiresAuthenticationAndSupportsVoteRemoval() throws Exception {
        UUID userId = UUID.randomUUID();
        UUID reviewId = UUID.randomUUID();
        given(sessionService.findPrincipal("raw-token")).willReturn(Optional.of(
                new SessionPrincipal(userId, "duck@example.com", "Duck Fan", "", null, null)
        ));
        given(reviewService.voteReview(userId, reviewId, "upvote"))
                .willReturn(review(reviewId, "media", null, null, null, "upvote", false, 1, 0));

        mockMvc.perform(put("/api/reviews/{reviewId}/vote", reviewId)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"vote\":\"upvote\"}"))
                .andExpect(status().isUnauthorized());

        mockMvc.perform(put("/api/reviews/{reviewId}/vote", reviewId)
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token"))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"vote\":\"upvote\"}"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.viewerVote").value("upvote"))
                .andExpect(jsonPath("$.upvoteCount").value(1));

        mockMvc.perform(delete("/api/reviews/{reviewId}/vote", reviewId)
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token")))
                .andExpect(status().isNoContent());

        verify(reviewService).clearVote(userId, reviewId);
    }

    @Test
    void authenticatedViewerCanDeleteReviewWithReasonAndWarning() throws Exception {
        UUID moderatorId = UUID.randomUUID();
        UUID reviewId = UUID.randomUUID();
        given(sessionService.findPrincipal("raw-token")).willReturn(Optional.of(
                new SessionPrincipal(moderatorId, "mod@example.com", "Mod Fan", "", null, null, "admin", true)
        ));

        mockMvc.perform(delete("/api/reviews/{reviewId}", reviewId)
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token"))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"reason\":\"Spoilers outside spoiler tags\",\"warnUser\":true}"))
                .andExpect(status().isNoContent());

        verify(moderationService).deleteReview(
                moderatorId,
                "admin",
                reviewId,
                "Spoilers outside spoiler tags",
                true
        );
    }

    @Test
    void authenticatedViewerCanDeleteOwnReviewWithoutReason() throws Exception {
        UUID userId = UUID.randomUUID();
        UUID reviewId = UUID.randomUUID();
        given(sessionService.findPrincipal("raw-token")).willReturn(Optional.of(
                new SessionPrincipal(userId, "duck@example.com", "Duck Fan", "", null, null)
        ));

        mockMvc.perform(delete("/api/reviews/{reviewId}", reviewId)
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token"))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"reason\":null,\"warnUser\":false}"))
                .andExpect(status().isNoContent());

        verify(moderationService).deleteReview(
                userId,
                "user",
                reviewId,
                null,
                false
        );
    }

    private ReviewResponse review(
            UUID id,
            String targetType,
            Integer seasonNumber,
            Integer episodeNumber,
            String sentiment,
            String viewerVote,
            boolean ownedByViewer,
            long upvotes,
            long downvotes
    ) {
        return new ReviewResponse(
                id,
                new ActorSummaryResponse(UUID.randomUUID(), "reviewer", null),
                new FeedMediaSummaryResponse("tv", 202, "Northwind", "/northwind.jpg"),
                targetType,
                seasonNumber,
                episodeNumber,
                sentiment,
                "**Sharp** review",
                OffsetDateTime.parse("2026-05-01T12:00:00Z"),
                OffsetDateTime.parse("2026-05-01T12:00:00Z"),
                upvotes,
                downvotes,
                0.72,
                viewerVote,
                ownedByViewer,
                "public"
        );
    }
}
