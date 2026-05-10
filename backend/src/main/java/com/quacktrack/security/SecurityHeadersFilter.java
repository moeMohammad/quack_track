package com.quacktrack.security;

import com.quacktrack.config.RequestSecurityProperties;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import org.springframework.web.filter.OncePerRequestFilter;

public class SecurityHeadersFilter extends OncePerRequestFilter {

    private final RequestSecurityProperties properties;

    public SecurityHeadersFilter(RequestSecurityProperties properties) {
        this.properties = properties;
    }

    @Override
    protected void doFilterInternal(
            HttpServletRequest request,
            HttpServletResponse response,
            FilterChain filterChain
    ) throws ServletException, IOException {
        response.setHeader("X-Content-Type-Options", "nosniff");
        response.setHeader("Referrer-Policy", "strict-origin-when-cross-origin");
        response.setHeader("Permissions-Policy", properties.permissionsPolicy());
        response.setHeader("Content-Security-Policy", properties.contentSecurityPolicy());
        response.setHeader("X-Frame-Options", "DENY");
        if (properties.hstsEnabled() && isSecureRequest(request)) {
            response.setHeader("Strict-Transport-Security",
                    "max-age=" + properties.hstsMaxAgeSeconds() + "; includeSubDomains");
        }

        filterChain.doFilter(request, response);
    }

    private boolean isSecureRequest(HttpServletRequest request) {
        if (request.isSecure()) {
            return true;
        }
        return properties.trustForwardedHeaders()
                && "https".equalsIgnoreCase(request.getHeader("X-Forwarded-Proto"));
    }
}
