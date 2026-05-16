package com.quacktrack.controller;

import static org.mockito.Mockito.when;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.quacktrack.dto.response.BrowseRecommendationsResponse;
import com.quacktrack.dto.response.RecommendationItemResponse;
import com.quacktrack.exception.GlobalExceptionHandler;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.RecommendationFeedbackService;
import com.quacktrack.service.RecommendationService;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentMatchers;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.http.MediaType;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;

class RecommendationControllerTest {

    @Test
    void browseRecommendationsRequiresAuthentication() throws Exception {
        RecommendationService service = org.mockito.Mockito.mock(RecommendationService.class);
        RecommendationFeedbackService feedbackService = org.mockito.Mockito.mock(RecommendationFeedbackService.class);
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new RecommendationController(service, feedbackService))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(get("/api/recommendations/browse"))
                .andExpect(status().isUnauthorized());
    }

    @Test
    void browseRecommendationsReturnsPersonalAndSocialSections() throws Exception {
        UUID userId = UUID.randomUUID();
        RecommendationService service = org.mockito.Mockito.mock(RecommendationService.class);
        RecommendationFeedbackService feedbackService = org.mockito.Mockito.mock(RecommendationFeedbackService.class);
        when(service.browseRecommendations(userId)).thenReturn(new BrowseRecommendationsResponse(
                OffsetDateTime.parse("2026-05-02T12:00:00Z"),
                List.of(item("New Drama", "Because you like Drama")),
                List.of(item("Friend Mystery", "Watched by Goose Fan"))
        ));
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new RecommendationController(service, feedbackService))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(get("/api/recommendations/browse").principal(new UsernamePasswordAuthenticationToken(
                        new SessionPrincipal(userId, "duck@example.com", "Duck Fan", "", null, null),
                        null,
                        List.of()
                )))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.recommendedForYou[0].title").value("New Drama"))
                .andExpect(jsonPath("$.recommendedForYou[0].reason").value("Because you like Drama"))
                .andExpect(jsonPath("$.peopleYouFollowWatched[0].title").value("Friend Mystery"))
                .andExpect(jsonPath("$.peopleYouFollowWatched[0].reason").value("Watched by Goose Fan"));
    }

    @Test
    void recommendationEventsRequireAuthentication() throws Exception {
        RecommendationService service = org.mockito.Mockito.mock(RecommendationService.class);
        RecommendationFeedbackService feedbackService = org.mockito.Mockito.mock(RecommendationFeedbackService.class);
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new RecommendationController(service, feedbackService))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(post("/api/recommendations/events")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"eventType":"impression","mediaType":"movie","tmdbId":101}
                                """))
                .andExpect(status().isUnauthorized());
    }

    @Test
    void recommendationEventsAreDelegatedForAuthenticatedUsers() throws Exception {
        UUID userId = UUID.randomUUID();
        RecommendationService service = org.mockito.Mockito.mock(RecommendationService.class);
        RecommendationFeedbackService feedbackService = org.mockito.Mockito.mock(RecommendationFeedbackService.class);
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new RecommendationController(service, feedbackService))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(post("/api/recommendations/events")
                        .principal(new UsernamePasswordAuthenticationToken(
                                new SessionPrincipal(userId, "duck@example.com", "Duck Fan", "", null, null),
                                null,
                                List.of()
                        ))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {
                                  "eventType":"open",
                                  "mediaType":"movie",
                                  "tmdbId":101,
                                  "section":"personal",
                                  "rank":1,
                                  "reasonCode":"because_genre",
                                  "requestId":"11111111-1111-1111-1111-111111111111"
                                }
                                """))
                .andExpect(status().isNoContent());

        org.mockito.Mockito.verify(feedbackService).recordEvent(
                org.mockito.Mockito.eq(userId),
                ArgumentMatchers.argThat(event ->
                        "open".equals(event.eventType())
                                && "movie".equals(event.mediaType())
                                && event.tmdbId() == 101L
                                && "personal".equals(event.section())
                                && Integer.valueOf(1).equals(event.rank())
                                && "because_genre".equals(event.reasonCode())
                )
        );
    }

    private static RecommendationItemResponse item(String title, String reason) {
        return new RecommendationItemResponse(
                101,
                "movie",
                title,
                2024,
                "/poster.jpg",
                "/backdrop.jpg",
                List.of("Drama"),
                8.0,
                80,
                500,
                reason,
                1
        );
    }
}
