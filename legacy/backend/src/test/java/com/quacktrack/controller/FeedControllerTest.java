package com.quacktrack.controller;

import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.quacktrack.dto.response.ActorSummaryResponse;
import com.quacktrack.dto.response.FeedItemResponse;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.FeedService;
import com.quacktrack.service.PostService;
import com.quacktrack.service.SessionService;
import java.time.OffsetDateTime;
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
class FeedControllerTest {

    @Autowired
    private MockMvc mockMvc;

    @MockitoBean
    private FeedService feedService;

    @MockitoBean
    private PostService postService;

    @MockitoBean
    private SessionService sessionService;

    @Test
    void createFeedPostReturnsCreatedForAuthenticatedUser() throws Exception {
        UUID userId = UUID.randomUUID();
        given(sessionService.findPrincipal("raw-token")).willReturn(Optional.of(
                new SessionPrincipal(userId, "duck@example.com", "Duck Fan", "", null, null)
        ));
        given(postService.createPost(eq(userId), eq("**hello**"))).willReturn(new FeedItemResponse(
                UUID.randomUUID(),
                "post",
                new ActorSummaryResponse(userId, "Duck Fan", null),
                null,
                "**hello**",
                null,
                null,
                null,
                null,
                OffsetDateTime.parse("2026-04-22T18:00:00Z"),
                0,
                0,
                false
        ));

        mockMvc.perform(post("/api/feed")
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token"))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"body\":\"**hello**\"}"))
                .andExpect(status().isCreated())
                .andExpect(jsonPath("$.feedItemType").value("post"))
                .andExpect(jsonPath("$.body").value("**hello**"))
                .andExpect(jsonPath("$.actor.username").value("Duck Fan"));
    }

    @Test
    void createFeedPostRequiresAuthentication() throws Exception {
        mockMvc.perform(post("/api/feed")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"body\":\"**hello**\"}"))
                .andExpect(status().isUnauthorized());
    }
}
