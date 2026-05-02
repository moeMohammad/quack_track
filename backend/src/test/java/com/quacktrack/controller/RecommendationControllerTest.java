package com.quacktrack.controller;

import static org.mockito.Mockito.when;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.quacktrack.dto.response.BrowseRecommendationsResponse;
import com.quacktrack.dto.response.RecommendationItemResponse;
import com.quacktrack.exception.GlobalExceptionHandler;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.RecommendationService;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;

class RecommendationControllerTest {

    @Test
    void browseRecommendationsRequiresAuthentication() throws Exception {
        RecommendationService service = org.mockito.Mockito.mock(RecommendationService.class);
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new RecommendationController(service))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(get("/api/recommendations/browse"))
                .andExpect(status().isUnauthorized());
    }

    @Test
    void browseRecommendationsReturnsPersonalAndSocialSections() throws Exception {
        UUID userId = UUID.randomUUID();
        RecommendationService service = org.mockito.Mockito.mock(RecommendationService.class);
        when(service.browseRecommendations(userId)).thenReturn(new BrowseRecommendationsResponse(
                OffsetDateTime.parse("2026-05-02T12:00:00Z"),
                List.of(item("New Drama", "Because you like Drama")),
                List.of(item("Friend Mystery", "Watched by Goose Fan"))
        ));
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new RecommendationController(service))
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
