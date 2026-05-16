package com.quacktrack.controller;

import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.verify;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.patch;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.quacktrack.dto.response.ActorSummaryResponse;
import com.quacktrack.dto.response.NotificationPageResponse;
import com.quacktrack.dto.response.NotificationResponse;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.FeedService;
import com.quacktrack.service.NotificationService;
import com.quacktrack.service.PostService;
import com.quacktrack.service.SessionService;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.webmvc.test.autoconfigure.AutoConfigureMockMvc;
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import org.springframework.test.web.servlet.MockMvc;

@SpringBootTest
@AutoConfigureMockMvc
class NotificationControllerTest {

    @Autowired
    private MockMvc mockMvc;

    @MockitoBean
    private FeedService feedService;

    @MockitoBean
    private PostService postService;

    @MockitoBean
    private NotificationService notificationService;

    @MockitoBean
    private SessionService sessionService;

    @Test
    void listNotificationsRequiresAuthentication() throws Exception {
        mockMvc.perform(get("/api/notifications"))
                .andExpect(status().isUnauthorized());
    }

    @Test
    void listNotificationsReturnsMostRecentItemsAndUnreadCount() throws Exception {
        UUID userId = UUID.randomUUID();
        UUID notificationId = UUID.randomUUID();
        UUID postId = UUID.randomUUID();
        UUID commentId = UUID.randomUUID();
        given(sessionService.findPrincipal("raw-token")).willReturn(Optional.of(
                new SessionPrincipal(userId, "duck@example.com", "Duck Fan", "", null, null)
        ));
        given(notificationService.listNotifications(eq(userId), eq(0), eq(10))).willReturn(
                new NotificationPageResponse(
                        List.of(new NotificationResponse(
                                notificationId,
                                "comment_replied",
                                new ActorSummaryResponse(UUID.randomUUID(), "rev2", null),
                                postId,
                                commentId,
                                "I agree with this",
                                null,
                                OffsetDateTime.parse("2026-04-25T08:00:00Z")
                        )),
                        0,
                        10,
                        1,
                        1,
                        true,
                        4
                )
        );

        mockMvc.perform(get("/api/notifications?page=0&size=10")
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.unreadCount").value(4))
                .andExpect(jsonPath("$.content[0].notificationType").value("comment_replied"))
                .andExpect(jsonPath("$.content[0].preview").value("I agree with this"))
                .andExpect(jsonPath("$.content[0].postId").value(postId.toString()))
                .andExpect(jsonPath("$.content[0].commentId").value(commentId.toString()));
    }

    @Test
    void markNotificationReadAndMarkAllReadUseAuthenticatedViewer() throws Exception {
        UUID userId = UUID.randomUUID();
        UUID notificationId = UUID.randomUUID();
        given(sessionService.findPrincipal("raw-token")).willReturn(Optional.of(
                new SessionPrincipal(userId, "duck@example.com", "Duck Fan", "", null, null)
        ));

        mockMvc.perform(patch("/api/notifications/{id}/read", notificationId)
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token")))
                .andExpect(status().isNoContent());

        mockMvc.perform(patch("/api/notifications/read-all")
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token")))
                .andExpect(status().isNoContent());

        verify(notificationService).markRead(userId, notificationId);
        verify(notificationService).markAllRead(userId);
    }
}
