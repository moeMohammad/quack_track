package com.quacktrack.config;

import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import org.springframework.stereotype.Component;
import org.springframework.web.filter.OncePerRequestFilter;

@Component
public class ApiCacheHeaderFilter extends OncePerRequestFilter {

    private static final String PUBLIC_CATALOG_CACHE =
            "public, max-age=60, s-maxage=300, stale-while-revalidate=600";
    private static final String PRIVATE_API_CACHE =
            "no-cache, no-store, max-age=0, must-revalidate";

    @Override
    protected void doFilterInternal(
            HttpServletRequest request,
            HttpServletResponse response,
            FilterChain filterChain
    ) throws ServletException, IOException {
        filterChain.doFilter(request, response);

        String path = request.getRequestURI();
        if (path == null || !path.startsWith("/api/")) {
            return;
        }
        if (isPublicCatalogRequest(request)) {
            response.setHeader("Cache-Control", PUBLIC_CATALOG_CACHE);
            response.setHeader("Vary", "Accept-Encoding");
            response.setDateHeader("Expires", System.currentTimeMillis() + 60_000);
            response.setHeader("Pragma", "");
            return;
        }
        response.setHeader("Cache-Control", PRIVATE_API_CACHE);
        response.setHeader("Pragma", "no-cache");
        response.setDateHeader("Expires", 0);
    }

    private boolean isPublicCatalogRequest(HttpServletRequest request) {
        String method = request.getMethod();
        if (!"GET".equals(method) && !"HEAD".equals(method)) {
            return false;
        }
        String path = request.getRequestURI();
        if (path.startsWith("/api/search/") || path.startsWith("/api/people/")) {
            return true;
        }
        return path.startsWith("/api/media/") && !path.contains("/reviews");
    }
}
