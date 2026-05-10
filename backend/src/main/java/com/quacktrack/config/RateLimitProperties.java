package com.quacktrack.config;

import java.time.Duration;
import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties(prefix = "app.rate-limit")
public record RateLimitProperties(
        boolean enabled,
        Limit login,
        Limit register,
        Limit password,
        Limit resendVerification,
        Limit write,
        Limit profileUpload,
        Limit admin
) {
    public RateLimitProperties {
        login = login == null ? new Limit(10, 300) : login;
        register = register == null ? new Limit(5, 300) : register;
        password = password == null ? new Limit(5, 900) : password;
        resendVerification = resendVerification == null ? new Limit(3, 900) : resendVerification;
        write = write == null ? new Limit(60, 60) : write;
        profileUpload = profileUpload == null ? new Limit(10, 300) : profileUpload;
        admin = admin == null ? new Limit(120, 60) : admin;
    }

    public record Limit(int permits, long windowSeconds) {
        public Limit {
            permits = permits <= 0 ? 1 : permits;
            windowSeconds = windowSeconds <= 0 ? 60 : windowSeconds;
        }

        public Duration window() {
            return Duration.ofSeconds(windowSeconds);
        }
    }
}
