package com.quacktrack.config;

import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

import jakarta.servlet.ServletException;
import java.io.IOException;
import org.junit.jupiter.api.Test;
import org.springframework.mock.web.MockFilterChain;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.mock.web.MockHttpServletResponse;

class ApiCacheHeaderFilterTest {

    private final ApiCacheHeaderFilter filter = new ApiCacheHeaderFilter();

    @Test
    void publicCatalogGetResponsesReceiveSharedCacheHeaders() throws ServletException, IOException {
        MockHttpServletResponse response = filter("GET", "/api/media/trending");

        String cacheControl = response.getHeader("Cache-Control");
        assertTrue(cacheControl.contains("public"));
        assertTrue(cacheControl.contains("s-maxage"));
        assertTrue(cacheControl.contains("stale-while-revalidate"));
        assertFalse(cacheControl.contains("no-store"));
    }

    @Test
    void mediaReviewResponsesStayPrivateBecauseTheyCanContainViewerState() throws ServletException, IOException {
        MockHttpServletResponse response = filter("GET", "/api/media/tv/202/reviews");

        String cacheControl = response.getHeader("Cache-Control");
        assertTrue(cacheControl.contains("no-store"));
        assertFalse(cacheControl.contains("public"));
    }

    @Test
    void authenticatedApiResponsesStayNonCacheable() throws ServletException, IOException {
        MockHttpServletResponse response = filter("GET", "/api/library/tv/202");

        String cacheControl = response.getHeader("Cache-Control");
        assertTrue(cacheControl.contains("no-store"));
        assertFalse(cacheControl.contains("public"));
    }

    private MockHttpServletResponse filter(String method, String path) throws ServletException, IOException {
        MockHttpServletRequest request = new MockHttpServletRequest(method, path);
        MockHttpServletResponse response = new MockHttpServletResponse();
        filter.doFilter(request, response, new MockFilterChain());
        return response;
    }
}
