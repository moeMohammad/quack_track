package com.quacktrack.config;

import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties(prefix = "app.request-security")
public record RequestSecurityProperties(
        boolean trustForwardedHeaders,
        boolean hstsEnabled,
        long hstsMaxAgeSeconds,
        String contentSecurityPolicy,
        String permissionsPolicy
) {
    public RequestSecurityProperties {
        hstsMaxAgeSeconds = hstsMaxAgeSeconds <= 0 ? 31_536_000L : hstsMaxAgeSeconds;
        contentSecurityPolicy = contentSecurityPolicy == null || contentSecurityPolicy.isBlank()
                ? "default-src 'self'; base-uri 'self'; frame-ancestors 'none'; object-src 'none'; img-src 'self' https: data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self' https:; form-action 'self'"
                : contentSecurityPolicy;
        permissionsPolicy = permissionsPolicy == null || permissionsPolicy.isBlank()
                ? "camera=(), microphone=(), geolocation=(), payment=(), usb=(), interest-cohort=()"
                : permissionsPolicy;
    }
}
