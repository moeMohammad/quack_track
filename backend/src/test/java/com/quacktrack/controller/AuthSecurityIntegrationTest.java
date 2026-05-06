package com.quacktrack.controller;

import static org.mockito.Mockito.verify;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.header;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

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

@SpringBootTest
@AutoConfigureMockMvc
class AuthSecurityIntegrationTest {

    @Autowired
    private MockMvc mockMvc;

    @MockitoBean
    private PasswordResetService passwordResetService;

    @MockitoBean
    private EmailVerificationService emailVerificationService;

    @Test
    void forgotPasswordIsPublicThroughSecurityFilterChain() throws Exception {
        mockMvc.perform(post("/api/auth/forgot-password")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"email\":\"duck@example.com\"}"))
                .andExpect(status().isNoContent());

        verify(passwordResetService).requestPasswordReset("duck@example.com");
    }

    @Test
    void resetPasswordIsPublicThroughSecurityFilterChain() throws Exception {
        mockMvc.perform(post("/api/auth/reset-password")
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
        mockMvc.perform(post("/api/auth/resend-verification-email"))
                .andExpect(status().isUnauthorized())
                .andExpect(header().doesNotExist(HttpHeaders.WWW_AUTHENTICATE))
                .andExpect(jsonPath("$.message").value("Authentication required"));
    }
}
