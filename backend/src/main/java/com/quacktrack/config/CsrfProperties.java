package com.quacktrack.config;

import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties(prefix = "app.csrf")
public record CsrfProperties(
        boolean enabled,
        String cookieName,
        String headerName,
        boolean cookieSecure,
        String cookieSameSite
) {
    public CsrfProperties {
        cookieName = cookieName == null || cookieName.isBlank() ? "qt_csrf" : cookieName;
        headerName = headerName == null || headerName.isBlank() ? "X-XSRF-TOKEN" : headerName;
        cookieSameSite = cookieSameSite == null || cookieSameSite.isBlank() ? "Lax" : cookieSameSite;
    }
}
