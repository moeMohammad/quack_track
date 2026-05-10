package com.quacktrack.controller;

import static org.mockito.Mockito.verify;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.cookie;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.header;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import jakarta.servlet.http.Cookie;
import com.quacktrack.service.EmailVerificationService;
import com.quacktrack.service.PasswordResetService;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.webmvc.test.autoconfigure.AutoConfigureMockMvc;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import org.springframework.test.web.servlet.MockMvc;

@SpringBootTest(properties = "app.csrf.enabled=true")
@AutoConfigureMockMvc
class AuthSecurityIntegrationTest {

    @Autowired
    private MockMvc mockMvc;

    @MockitoBean
    private PasswordResetService passwordResetService;

    @MockitoBean
    private EmailVerificationService emailVerificationService;

    @Test
    void csrfEndpointIssuesTokenAndCookie() throws Exception {
        mockMvc.perform(get("/api/auth/csrf"))
                .andExpect(status().isOk())
                .andExpect(cookie().exists("qt_csrf"))
                .andExpect(jsonPath("$.headerName").value("X-XSRF-TOKEN"))
                .andExpect(jsonPath("$.token").isNotEmpty());
    }

    @Test
    void mutatingApiRequestsRequireCsrfToken() throws Exception {
        mockMvc.perform(post("/api/auth/forgot-password")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"email\":\"duck@example.com\"}"))
                .andExpect(status().isForbidden())
                .andExpect(jsonPath("$.message").value("CSRF token is missing or invalid"));
    }

    @Test
    void forgotPasswordIsPublicThroughSecurityFilterChain() throws Exception {
        mockMvc.perform(post("/api/auth/forgot-password")
                        .cookie(csrfCookie())
                        .header("X-XSRF-TOKEN", "csrf-token")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"email\":\"duck@example.com\"}"))
                .andExpect(status().isNoContent());

        verify(passwordResetService).requestPasswordReset("duck@example.com");
    }

    @Test
    void resetPasswordIsPublicThroughSecurityFilterChain() throws Exception {
        mockMvc.perform(post("/api/auth/reset-password")
                        .cookie(csrfCookie())
                        .header("X-XSRF-TOKEN", "csrf-token")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {
                                  "token": "raw-token",
                                  "newPassword": "NewPassword123!",
                                  "confirmPassword": "NewPassword123!"
                                }
                                """))
                .andExpect(status().isNoContent());

        verify(passwordResetService).resetPassword(org.mockito.ArgumentMatchers.any());
    }

    @Test
    void verifyEmailIsPublicThroughSecurityFilterChain() throws Exception {
        mockMvc.perform(get("/api/auth/verify-email?token=raw-token"))
                .andExpect(status().is3xxRedirection());

        verify(emailVerificationService).verifyEmail("raw-token");
    }

    @Test
    void resendVerificationEmailRequiresAuthenticationThroughSecurityFilterChain() throws Exception {
        mockMvc.perform(post("/api/auth/resend-verification-email")
                        .cookie(csrfCookie())
                        .header("X-XSRF-TOKEN", "csrf-token"))
                .andExpect(status().isUnauthorized())
                .andExpect(header().doesNotExist(HttpHeaders.WWW_AUTHENTICATE))
                .andExpect(jsonPath("$.message").value("Authentication required"));
    }

    private Cookie csrfCookie() {
        return new Cookie("qt_csrf", "csrf-token");
    }
}
