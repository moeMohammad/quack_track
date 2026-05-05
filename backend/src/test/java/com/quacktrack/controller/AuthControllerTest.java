package com.quacktrack.controller;

import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.doThrow;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.delete;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.header;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.quacktrack.config.EmailVerificationProperties;
import com.quacktrack.dto.response.AuthUserResponse;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.exception.GlobalExceptionHandler;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.AuthService;
import com.quacktrack.service.EmailVerificationService;
import com.quacktrack.service.PasswordResetService;
import com.quacktrack.service.SessionService;
import java.time.OffsetDateTime;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseCookie;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;
import org.springframework.web.server.ResponseStatusException;

class AuthControllerTest {

    @Test
    void registerSetsSessionCookie() throws Exception {
        AuthService authService = mock(AuthService.class);
        SessionService sessionService = mock(SessionService.class);
        PasswordResetService passwordResetService = mock(PasswordResetService.class);
        UserEntity registeredUser = new UserEntity(
                "duck@example.com",
                "Duck Fan",
                "",
                null,
                null
        );
        when(authService.register(any())).thenReturn(registeredUser);
        when(authService.toResponse(registeredUser)).thenReturn(new AuthUserResponse(
                UUID.randomUUID(),
                "duck@example.com",
                "Duck Fan",
                "",
                null,
                null
        ));
        when(sessionService.issueSession(any(), any(), any())).thenReturn(
                new SessionService.IssuedSession("raw-token", OffsetDateTime.now().plusDays(14))
        );
        when(sessionService.buildSessionCookie("raw-token")).thenReturn(
                ResponseCookie.from("qt_session", "raw-token").httpOnly(true).path("/").build()
        );

        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(controller(authService, sessionService, passwordResetService))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(post("/api/auth/register")
                        .contentType("application/json")
                        .content("""
                                {
                                  "email": "duck@example.com",
                                  "username": "Duck Fan",
                                  "password": "Password123!",
                                  "ageConfirmed": true,
                                  "acceptedTerms": true
                                }
                                """))
                .andExpect(status().isOk())
                .andExpect(header().string("Set-Cookie", org.hamcrest.Matchers.containsString("qt_session=raw-token")))
                .andExpect(jsonPath("$.username").value("Duck Fan"));
    }

    @Test
    void deleteMeDeletesAccountAndClearsSessionCookie() throws Exception {
        AuthService authService = mock(AuthService.class);
        SessionService sessionService = mock(SessionService.class);
        PasswordResetService passwordResetService = mock(PasswordResetService.class);
        UUID userId = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");
        UsernamePasswordAuthenticationToken authentication = new UsernamePasswordAuthenticationToken(
                new SessionPrincipal(userId, "duck@example.com", "Duck Fan", "", null, null),
                null
        );
        when(sessionService.cookieName()).thenReturn("qt_session");
        when(sessionService.clearSessionCookie()).thenReturn(
                ResponseCookie.from("qt_session", "").httpOnly(true).path("/").maxAge(0).build()
        );

        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(controller(authService, sessionService, passwordResetService))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(delete("/api/auth/me")
                        .principal(authentication)
                        .cookie(new jakarta.servlet.http.Cookie("qt_session", "raw-token"))
                        .contentType("application/json")
                        .content("""
                                {
                                  "password": "Password123!"
                                }
                                """))
                .andExpect(status().isNoContent())
                .andExpect(header().string("Set-Cookie", org.hamcrest.Matchers.containsString("qt_session=")))
                .andExpect(header().string("Set-Cookie", org.hamcrest.Matchers.containsString("Max-Age=0")));

        verify(authService).deleteAccount(userId, "Password123!");
        verify(sessionService).revoke("raw-token");
    }

    @Test
    void meRejectsMissingPrincipal() throws Exception {
        AuthService authService = mock(AuthService.class);
        SessionService sessionService = mock(SessionService.class);
        PasswordResetService passwordResetService = mock(PasswordResetService.class);

        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(controller(authService, sessionService, passwordResetService))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(get("/api/auth/me"))
                .andExpect(status().isUnauthorized());
    }

    @Test
    void forgotPasswordAcceptsValidEmailWithoutSession() throws Exception {
        AuthService authService = mock(AuthService.class);
        SessionService sessionService = mock(SessionService.class);
        PasswordResetService passwordResetService = mock(PasswordResetService.class);

        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(controller(authService, sessionService, passwordResetService))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(post("/api/auth/forgot-password")
                        .contentType("application/json")
                        .content("""
                                {
                                  "email": "duck@example.com"
                                }
                                """))
                .andExpect(status().isNoContent());

        verify(passwordResetService).requestPasswordReset("duck@example.com");
    }

    @Test
    void forgotPasswordReturnsNotFoundForUnknownEmail() throws Exception {
        AuthService authService = mock(AuthService.class);
        SessionService sessionService = mock(SessionService.class);
        PasswordResetService passwordResetService = mock(PasswordResetService.class);
        doThrow(new ResponseStatusException(HttpStatus.NOT_FOUND, "Email not found"))
                .when(passwordResetService)
                .requestPasswordReset("missing@example.com");

        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(controller(authService, sessionService, passwordResetService))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(post("/api/auth/forgot-password")
                        .contentType("application/json")
                        .content("""
                                {
                                  "email": "missing@example.com"
                                }
                                """))
                .andExpect(status().isNotFound())
                .andExpect(jsonPath("$.message").value("Email not found"));
    }

    @Test
    void resetPasswordAcceptsValidPayloadWithoutSession() throws Exception {
        AuthService authService = mock(AuthService.class);
        SessionService sessionService = mock(SessionService.class);
        PasswordResetService passwordResetService = mock(PasswordResetService.class);

        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(controller(authService, sessionService, passwordResetService))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(post("/api/auth/reset-password")
                        .contentType("application/json")
                        .content("""
                                {
                                  "token": "raw-token",
                                  "newPassword": "NewPassword123!",
                                  "confirmPassword": "NewPassword123!"
                                }
                                """))
                .andExpect(status().isNoContent());

        verify(passwordResetService).resetPassword(any());
    }

    @Test
    void resendVerificationEmailUsesAuthenticatedUser() throws Exception {
        AuthService authService = mock(AuthService.class);
        SessionService sessionService = mock(SessionService.class);
        PasswordResetService passwordResetService = mock(PasswordResetService.class);
        EmailVerificationService emailVerificationService = mock(EmailVerificationService.class);
        UUID userId = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");
        UsernamePasswordAuthenticationToken authentication = new UsernamePasswordAuthenticationToken(
                new SessionPrincipal(userId, "duck@example.com", "Duck Fan", "", null, null, "user", false),
                null
        );

        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new AuthController(
                        authService,
                        sessionService,
                        passwordResetService,
                        emailVerificationService,
                        new EmailVerificationProperties("http://localhost:5173", "http://localhost:8080", 60)
                ))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(post("/api/auth/resend-verification-email").principal(authentication))
                .andExpect(status().isNoContent());

        verify(emailVerificationService).resendVerificationEmail(userId);
    }

    @Test
    void verifyEmailRedirectsToSuccessStatus() throws Exception {
        AuthService authService = mock(AuthService.class);
        SessionService sessionService = mock(SessionService.class);
        PasswordResetService passwordResetService = mock(PasswordResetService.class);
        EmailVerificationService emailVerificationService = mock(EmailVerificationService.class);

        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new AuthController(
                        authService,
                        sessionService,
                        passwordResetService,
                        emailVerificationService,
                        new EmailVerificationProperties("http://localhost:5173", "http://localhost:8080", 60)
                ))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(get("/api/auth/verify-email?token=raw-token"))
                .andExpect(status().is3xxRedirection())
                .andExpect(header().string("Location", "http://localhost:5173/?emailVerification=success"));

        verify(emailVerificationService).verifyEmail("raw-token");
    }

    private AuthController controller(
            AuthService authService,
            SessionService sessionService,
            PasswordResetService passwordResetService
    ) {
        return new AuthController(
                authService,
                sessionService,
                passwordResetService,
                mock(EmailVerificationService.class),
                new EmailVerificationProperties("http://localhost:5173", "http://localhost:8080", 60)
        );
    }
}
