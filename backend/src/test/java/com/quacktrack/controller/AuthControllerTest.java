package com.quacktrack.controller;

import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.header;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.quacktrack.dto.response.AuthUserResponse;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.exception.GlobalExceptionHandler;
import com.quacktrack.service.AuthService;
import com.quacktrack.service.SessionService;
import java.time.OffsetDateTime;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.http.ResponseCookie;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;

class AuthControllerTest {

    @Test
    void registerSetsSessionCookie() throws Exception {
        AuthService authService = mock(AuthService.class);
        SessionService sessionService = mock(SessionService.class);
        UserEntity registeredUser = new UserEntity(
                "duck@example.com",
                "duckfan",
                "Duck Fan",
                "",
                null,
                null
        );
        when(authService.register(any())).thenReturn(registeredUser);
        when(authService.toResponse(registeredUser)).thenReturn(new AuthUserResponse(
                UUID.randomUUID(),
                "duck@example.com",
                "duckfan",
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

        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new AuthController(authService, sessionService))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(post("/api/auth/register")
                        .contentType("application/json")
                        .content("""
                                {
                                  "email": "duck@example.com",
                                  "handle": "duckfan",
                                  "displayName": "Duck Fan",
                                  "password": "Password123!"
                                }
                                """))
                .andExpect(status().isOk())
                .andExpect(header().string("Set-Cookie", org.hamcrest.Matchers.containsString("qt_session=raw-token")))
                .andExpect(jsonPath("$.handle").value("duckfan"));
    }

    @Test
    void meRejectsMissingPrincipal() throws Exception {
        AuthService authService = mock(AuthService.class);
        SessionService sessionService = mock(SessionService.class);

        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new AuthController(authService, sessionService))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(get("/api/auth/me"))
                .andExpect(status().isUnauthorized());
    }
}
