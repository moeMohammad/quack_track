package com.quacktrack.config;

import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties(prefix = "app.auth")
public record AuthProperties(
        String cookieName,
        String cookieDomain,
        boolean cookieSecure,
        String cookieSameSite,
        int sessionDays,
        String passwordPepper
) {
}
