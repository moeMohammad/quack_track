package com.quacktrack.config;

import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties(prefix = "app.email-verification")
public record EmailVerificationProperties(
        String frontendBaseUrl,
        String backendBaseUrl,
        int tokenMinutes
) {
}
