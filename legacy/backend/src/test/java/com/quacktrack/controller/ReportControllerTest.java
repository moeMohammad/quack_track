package com.quacktrack.controller;

import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.verify;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.ReportService;
import com.quacktrack.service.SessionService;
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
class ReportControllerTest {

    @Autowired
    private MockMvc mockMvc;

    @MockitoBean
    private ReportService reportService;

    @MockitoBean
    private SessionService sessionService;

    @Test
    void authenticatedViewerCanReportPost() throws Exception {
        UUID viewerId = UUID.randomUUID();
        UUID postId = UUID.randomUUID();
        given(sessionService.findPrincipal("raw-token")).willReturn(Optional.of(
                new SessionPrincipal(viewerId, "duck@example.com", "Duck Fan", "", null, null, "user", true)
        ));

        mockMvc.perform(post("/api/reports")
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token"))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"targetType\":\"post\",\"targetId\":\"" + postId + "\",\"reason\":\"Spam\"}"))
                .andExpect(status().isNoContent());

        verify(reportService).report(viewerId, "post", postId, "Spam");
    }

    @Test
    void reportRequiresAuthentication() throws Exception {
        mockMvc.perform(post("/api/reports")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"targetType\":\"user\",\"targetId\":\"" + UUID.randomUUID() + "\",\"reason\":\"Spam\"}"))
                .andExpect(status().isUnauthorized());
    }
}
