package com.quacktrack.config;

import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties(prefix = "app.moderation")
public record ModerationProperties(
        int suspensionDays,
        int banAppealDays,
        String supportEmail
) {
    public ModerationProperties {
        if (suspensionDays <= 0) {
            suspensionDays = 7;
        }
        if (banAppealDays <= 0) {
            banAppealDays = 30;
        }
        if (supportEmail == null || supportEmail.isBlank()) {
            supportEmail = "support@quacktrack.tv";
        }
    }
}
