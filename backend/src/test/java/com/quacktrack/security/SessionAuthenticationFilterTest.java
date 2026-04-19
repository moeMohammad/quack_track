package com.quacktrack.security;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import com.quacktrack.service.SessionService;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.Test;
import org.springframework.mock.web.MockFilterChain;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.mock.web.MockHttpServletResponse;
import org.springframework.security.core.context.SecurityContextHolder;

class SessionAuthenticationFilterTest {

    @AfterEach
    void clearSecurityContext() {
        SecurityContextHolder.clearContext();
    }

    @Test
    void validCookiePopulatesSecurityContext() throws Exception {
        SessionService sessionService = mock(SessionService.class);
        when(sessionService.findPrincipal("raw-token")).thenReturn(Optional.of(
                new SessionPrincipal(UUID.randomUUID(), "duck@example.com", "duckfan", "Duck Fan", "", null, null)
        ));

        SessionAuthenticationFilter filter = new SessionAuthenticationFilter(sessionService, "qt_session");
        MockHttpServletRequest request = new MockHttpServletRequest();
        request.setCookies(new jakarta.servlet.http.Cookie("qt_session", "raw-token"));

        filter.doFilter(request, new MockHttpServletResponse(), new MockFilterChain());

        SessionPrincipal principal = (SessionPrincipal) SecurityContextHolder.getContext().getAuthentication().getPrincipal();
        assertEquals("duckfan", principal.handle());
    }

    @Test
    void missingCookieLeavesSecurityContextEmpty() throws Exception {
        SessionService sessionService = mock(SessionService.class);
        SessionAuthenticationFilter filter = new SessionAuthenticationFilter(sessionService, "qt_session");

        filter.doFilter(new MockHttpServletRequest(), new MockHttpServletResponse(), new MockFilterChain());

        assertNull(SecurityContextHolder.getContext().getAuthentication());
    }
}
