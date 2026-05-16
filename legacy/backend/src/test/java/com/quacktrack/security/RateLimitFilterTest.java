package com.quacktrack.security;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;

import com.quacktrack.config.RateLimitProperties;
import com.quacktrack.config.RateLimitProperties.Limit;
import com.quacktrack.config.RequestSecurityProperties;
import org.junit.jupiter.api.Test;
import org.springframework.mock.web.MockFilterChain;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.mock.web.MockHttpServletResponse;

class RateLimitFilterTest {

    @Test
    void returnsTooManyRequestsWithRetryAfter() throws Exception {
        RateLimitProperties properties = new RateLimitProperties(
                true,
                new Limit(1, 60),
                null,
                null,
                null,
                null,
                null,
                null
        );
        ClientIpResolver clientIpResolver = new ClientIpResolver(new RequestSecurityProperties(false, false, 0, null, null));
        RateLimitFilter filter = new RateLimitFilter(properties, new InMemoryRateLimiter(), clientIpResolver);

        MockHttpServletRequest firstRequest = loginRequest();
        MockHttpServletResponse firstResponse = new MockHttpServletResponse();
        filter.doFilter(firstRequest, firstResponse, new MockFilterChain());

        MockHttpServletRequest secondRequest = loginRequest();
        MockHttpServletResponse secondResponse = new MockHttpServletResponse();
        filter.doFilter(secondRequest, secondResponse, new MockFilterChain());

        assertEquals(200, firstResponse.getStatus());
        assertEquals(429, secondResponse.getStatus());
        assertTrue(Integer.parseInt(secondResponse.getHeader("Retry-After")) > 0);
        assertTrue(secondResponse.getContentAsString().contains("Too many requests"));
    }

    private MockHttpServletRequest loginRequest() {
        MockHttpServletRequest request = new MockHttpServletRequest("POST", "/api/auth/login");
        request.setRemoteAddr("203.0.113.10");
        return request;
    }
}
