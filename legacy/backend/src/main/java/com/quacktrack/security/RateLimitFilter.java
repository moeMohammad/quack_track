package com.quacktrack.security;

import com.quacktrack.config.RateLimitProperties;
import com.quacktrack.config.RateLimitProperties.Limit;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.time.OffsetDateTime;
import java.util.Set;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.security.core.Authentication;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.web.filter.OncePerRequestFilter;

public class RateLimitFilter extends OncePerRequestFilter {

    private static final Set<String> SAFE_METHODS = Set.of("GET", "HEAD", "OPTIONS", "TRACE");

    private final RateLimitProperties properties;
    private final InMemoryRateLimiter rateLimiter;
    private final ClientIpResolver clientIpResolver;

    public RateLimitFilter(
            RateLimitProperties properties,
            InMemoryRateLimiter rateLimiter,
            ClientIpResolver clientIpResolver
    ) {
        this.properties = properties;
        this.rateLimiter = rateLimiter;
        this.clientIpResolver = clientIpResolver;
    }

    @Override
    protected void doFilterInternal(
            HttpServletRequest request,
            HttpServletResponse response,
            FilterChain filterChain
    ) throws ServletException, IOException {
        RateLimitBucket bucket = bucketFor(request);
        if (!properties.enabled() || bucket == null) {
            filterChain.doFilter(request, response);
            return;
        }

        RateLimitResult result = rateLimiter.tryAcquire(
                bucket.name() + ":" + identityFor(request),
                new RateLimit(bucket.limit().permits(), bucket.limit().window())
        );
        if (!result.allowed()) {
            writeRateLimited(response, result.retryAfterSeconds(Instant.now()));
            return;
        }

        filterChain.doFilter(request, response);
    }

    private RateLimitBucket bucketFor(HttpServletRequest request) {
        String path = request.getRequestURI();
        String method = request.getMethod();

        if ("POST".equals(method) && "/api/auth/login".equals(path)) {
            return new RateLimitBucket("login", properties.login());
        }
        if ("POST".equals(method) && "/api/auth/register".equals(path)) {
            return new RateLimitBucket("register", properties.register());
        }
        if ("POST".equals(method)
                && ("/api/auth/forgot-password".equals(path) || "/api/auth/reset-password".equals(path))) {
            return new RateLimitBucket("password", properties.password());
        }
        if ("POST".equals(method) && "/api/auth/resend-verification-email".equals(path)) {
            return new RateLimitBucket("resend-verification", properties.resendVerification());
        }
        if (!SAFE_METHODS.contains(method) && path.startsWith("/api/profile-media/")) {
            return new RateLimitBucket("profile-upload", properties.profileUpload());
        }
        if (!SAFE_METHODS.contains(method) && path.startsWith("/api/admin/")) {
            return new RateLimitBucket("admin", properties.admin());
        }
        if (!SAFE_METHODS.contains(method) && path.startsWith("/api/")) {
            return new RateLimitBucket("write", properties.write());
        }
        return null;
    }

    private String identityFor(HttpServletRequest request) {
        Authentication authentication = SecurityContextHolder.getContext().getAuthentication();
        if (authentication != null && authentication.getPrincipal() instanceof SessionPrincipal principal) {
            return "user:" + principal.userId();
        }
        return "ip:" + clientIpResolver.resolve(request);
    }

    private void writeRateLimited(HttpServletResponse response, long retryAfterSeconds) throws IOException {
        response.setStatus(HttpStatus.TOO_MANY_REQUESTS.value());
        response.setHeader(HttpHeaders.RETRY_AFTER, Long.toString(retryAfterSeconds));
        response.setHeader(HttpHeaders.CACHE_CONTROL, "no-store");
        response.setContentType(MediaType.APPLICATION_JSON_VALUE);
        response.setCharacterEncoding(StandardCharsets.UTF_8.name());
        response.getWriter().write("{\"status\":429,\"error\":\"Too Many Requests\",\"message\":\"Too many requests. Please try again later.\",\"timestamp\":\""
                + OffsetDateTime.now()
                + "\"}");
    }

    private record RateLimitBucket(String name, Limit limit) {
    }
}
