package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.quacktrack.config.AuthProperties;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.entity.UserSessionEntity;
import com.quacktrack.repository.UserSessionRepository;
import java.time.OffsetDateTime;
import java.util.Optional;
import org.junit.jupiter.api.Test;
import org.springframework.http.ResponseCookie;

class SessionServiceTest {

    @Test
    void createsOpaqueCookieAndResolvesPrincipal() {
        UserSessionRepository sessionRepository = mock(UserSessionRepository.class);
        AuthProperties properties = new AuthProperties("qt_session", "", false, "Lax", 14, "pepper");
        SessionService service = new SessionService(sessionRepository, properties);

        UserEntity user = new UserEntity("duck@example.com", "duckfan", "Duck Fan", "", null, null);
        String rawToken = service.issueSession(user, "127.0.0.1", "JUnit").token();
        String tokenHash = service.hashToken(rawToken);

        when(sessionRepository.findActiveSession(any(), any())).thenReturn(Optional.of(
                new UserSessionEntity(user, tokenHash, OffsetDateTime.now().plusDays(7), null, "127.0.0.1", "JUnit")
        ));

        ResponseCookie cookie = service.buildSessionCookie(rawToken);

        assertTrue(cookie.toString().contains("HttpOnly"));
        assertEquals("duckfan", service.findPrincipal(rawToken).orElseThrow().handle());
        verify(sessionRepository).findActiveSession(any(), any());
    }

    @Test
    void clearsCookieAndRejectsMissingSession() {
        UserSessionRepository sessionRepository = mock(UserSessionRepository.class);
        AuthProperties properties = new AuthProperties("qt_session", "", false, "Lax", 14, "pepper");
        SessionService service = new SessionService(sessionRepository, properties);

        when(sessionRepository.findActiveSession(any(), any())).thenReturn(Optional.empty());

        assertFalse(service.findPrincipal("missing").isPresent());
        assertTrue(service.clearSessionCookie().toString().contains("Max-Age=0"));
    }
}
