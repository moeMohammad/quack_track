package com.quacktrack.controller;

import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.verify;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.quacktrack.dto.response.AdminMetricCountsResponse;
import com.quacktrack.dto.response.AdminModerationSummaryResponse;
import com.quacktrack.dto.response.AdminStatsResponse;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.AdminService;
import com.quacktrack.service.SessionService;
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
class AdminControllerTest {

    @Autowired
    private MockMvc mockMvc;

    @MockitoBean
    private AdminService adminService;

    @MockitoBean
    private SessionService sessionService;

    @Test
    void adminStatsRequireAdminOrOwnerRole() throws Exception {
        UUID moderatorId = UUID.randomUUID();
        given(sessionService.findPrincipal("raw-token")).willReturn(Optional.of(
                new SessionPrincipal(moderatorId, "mod@example.com", "Mod Fan", "", null, null, "moderator", true)
        ));

        mockMvc.perform(get("/api/admin/stats?period=30d")
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token")))
                .andExpect(status().isForbidden());
    }

    @Test
    void adminCanReadStats() throws Exception {
        UUID adminId = UUID.randomUUID();
        given(sessionService.findPrincipal("raw-token")).willReturn(Optional.of(
                new SessionPrincipal(adminId, "admin@example.com", "Admin Fan", "", null, null, "admin", true)
        ));
        given(adminService.stats("30d")).willReturn(new AdminStatsResponse(
                "30d",
                new AdminMetricCountsResponse(10, 8, 1, 1, 7, 20, 12, 6, 3, 18, 2, 4, 5, 9),
                List.of(),
                List.of(),
                List.of(),
                List.of(),
                List.of(),
                List.of(),
                List.of(),
                new AdminModerationSummaryResponse(2, 4, 1, 2, 1, 1, 1, 0)
        ));

        mockMvc.perform(get("/api/admin/stats?period=30d")
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.period").value("30d"))
                .andExpect(jsonPath("$.counts.users").value(10))
                .andExpect(jsonPath("$.moderation.openReports").value(2));
    }

    @Test
    void ownerCanChangeAUserRole() throws Exception {
        UUID ownerId = UUID.randomUUID();
        UUID userId = UUID.randomUUID();
        given(sessionService.findPrincipal("raw-token")).willReturn(Optional.of(
                new SessionPrincipal(ownerId, "owner@example.com", "Owner Fan", "", null, null, "owner", true)
        ));

        mockMvc.perform(org.springframework.test.web.servlet.request.MockMvcRequestBuilders.patch(
                                "/api/admin/users/{userId}/role", userId)
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token"))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"role\":\"admin\",\"reason\":\"Promoting support lead\"}"))
                .andExpect(status().isNoContent());

        verify(adminService).changeRole(eq(ownerId), eq("owner"), eq(userId), eq("admin"), eq("Promoting support lead"));
    }

    @Test
    void suspendRevokesSessionsThroughAdminService() throws Exception {
        UUID adminId = UUID.randomUUID();
        UUID userId = UUID.randomUUID();
        given(sessionService.findPrincipal("raw-token")).willReturn(Optional.of(
                new SessionPrincipal(adminId, "admin@example.com", "Admin Fan", "", null, null, "admin", true)
        ));

        mockMvc.perform(post("/api/admin/users/{userId}/suspend", userId)
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token"))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"reason\":\"Harassment\",\"suspendedUntil\":\"2026-06-01T00:00:00Z\"}"))
                .andExpect(status().isNoContent());

        verify(adminService).suspendUser(
                eq(adminId),
                eq("admin"),
                eq(userId),
                eq("Harassment"),
                eq(java.time.OffsetDateTime.parse("2026-06-01T00:00:00Z"))
        );
    }
}
