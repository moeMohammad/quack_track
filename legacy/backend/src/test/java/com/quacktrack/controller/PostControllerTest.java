package com.quacktrack.controller;

import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.verify;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.delete;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.put;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.quacktrack.dto.response.ActorSummaryResponse;
import com.quacktrack.dto.response.FeedItemResponse;
import com.quacktrack.dto.response.PostCommentResponse;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.FeedService;
import com.quacktrack.service.ModerationService;
import com.quacktrack.service.PostEngagementService;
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
class PostControllerTest {

    @Autowired
    private MockMvc mockMvc;

    @MockitoBean
    private FeedService feedService;

    @MockitoBean
    private PostService postService;

    @MockitoBean
    private PostEngagementService postEngagementService;

    @MockitoBean
    private ModerationService moderationService;

    @MockitoBean
    private SessionService sessionService;

    @Test
    void getPostReturnsEngagementCountsForAnonymousViewer() throws Exception {
        UUID postId = UUID.randomUUID();
        given(postEngagementService.getPost(null, postId)).willReturn(feedItem(postId, false, 3, 2));

        mockMvc.perform(get("/api/posts/{postId}", postId))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.id").value(postId.toString()))
                .andExpect(jsonPath("$.likeCount").value(3))
                .andExpect(jsonPath("$.commentCount").value(2))
                .andExpect(jsonPath("$.likedByViewer").value(false));
    }

    @Test
    void likePostRequiresAuthentication() throws Exception {
        mockMvc.perform(put("/api/posts/{postId}/like", UUID.randomUUID()))
                .andExpect(status().isUnauthorized());
    }

    @Test
    void authenticatedViewerCanLikeAndUnlikePost() throws Exception {
        UUID userId = UUID.randomUUID();
        UUID postId = UUID.randomUUID();
        given(sessionService.findPrincipal("raw-token")).willReturn(Optional.of(
                new SessionPrincipal(userId, "duck@example.com", "Duck Fan", "", null, null)
        ));
        given(postEngagementService.likePost(userId, postId)).willReturn(feedItem(postId, true, 1, 0));
        given(postEngagementService.unlikePost(userId, postId)).willReturn(feedItem(postId, false, 0, 0));

        mockMvc.perform(put("/api/posts/{postId}/like", postId)
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.likedByViewer").value(true))
                .andExpect(jsonPath("$.likeCount").value(1));

        mockMvc.perform(delete("/api/posts/{postId}/like", postId)
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.likedByViewer").value(false))
                .andExpect(jsonPath("$.likeCount").value(0));
    }

    @Test
    void authenticatedViewerCanReplyToAComment() throws Exception {
        UUID userId = UUID.randomUUID();
        UUID postId = UUID.randomUUID();
        UUID parentCommentId = UUID.randomUUID();
        UUID commentId = UUID.randomUUID();
        ActorSummaryResponse author = new ActorSummaryResponse(userId, "Duck Fan", null);
        ActorSummaryResponse replyTo = new ActorSummaryResponse(UUID.randomUUID(), "rev2", null);
        given(sessionService.findPrincipal("raw-token")).willReturn(Optional.of(
                new SessionPrincipal(userId, "duck@example.com", "Duck Fan", "", null, null)
        ));
        given(postEngagementService.createComment(eq(userId), eq(postId), eq("Nice take"), eq(parentCommentId)))
                .willReturn(new PostCommentResponse(
                        commentId,
                        author,
                        replyTo,
                        parentCommentId,
                        "Nice take",
                        OffsetDateTime.parse("2026-04-25T08:00:00Z")
                ));

        mockMvc.perform(post("/api/posts/{postId}/comments", postId)
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token"))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"body\":\"Nice take\",\"parentCommentId\":\"" + parentCommentId + "\"}"))
                .andExpect(status().isCreated())
                .andExpect(jsonPath("$.id").value(commentId.toString()))
                .andExpect(jsonPath("$.replyToUser.username").value("rev2"))
                .andExpect(jsonPath("$.body").value("Nice take"));
    }

    @Test
    void authenticatedViewerCanDeletePostWithReasonAndWarning() throws Exception {
        UUID moderatorId = UUID.randomUUID();
        UUID postId = UUID.randomUUID();
        given(sessionService.findPrincipal("raw-token")).willReturn(Optional.of(
                new SessionPrincipal(moderatorId, "mod@example.com", "Mod Fan", "", null, null, "moderator", true)
        ));

        mockMvc.perform(delete("/api/posts/{postId}", postId)
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token"))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"reason\":\"Harassment\",\"warnUser\":true}"))
                .andExpect(status().isNoContent());

        verify(moderationService).deletePost(moderatorId, "moderator", postId, "Harassment", true);
    }

    @Test
    void ownerCanDeleteOwnPostWithoutReason() throws Exception {
        UUID userId = UUID.randomUUID();
        UUID postId = UUID.randomUUID();
        given(sessionService.findPrincipal("raw-token")).willReturn(Optional.of(
                new SessionPrincipal(userId, "duck@example.com", "Duck Fan", "", null, null, "user", true)
        ));

        mockMvc.perform(delete("/api/posts/{postId}", postId)
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token"))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{}"))
                .andExpect(status().isNoContent());

        verify(moderationService).deletePost(userId, "user", postId, null, false);
    }

    private FeedItemResponse feedItem(UUID postId, boolean likedByViewer, long likeCount, long commentCount) {
        return new FeedItemResponse(
                postId,
                "post",
                new ActorSummaryResponse(UUID.randomUUID(), "reviewer", null),
                null,
                "Hello",
                null,
                null,
                null,
                null,
                OffsetDateTime.parse("2026-04-25T08:00:00Z"),
                likeCount,
                commentCount,
                likedByViewer
        );
    }
}
