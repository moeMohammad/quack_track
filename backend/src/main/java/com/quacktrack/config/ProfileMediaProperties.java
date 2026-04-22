package com.quacktrack.config;

import com.quacktrack.service.ProfileMediaSlot;
import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties(prefix = "app.profile-media")
public record ProfileMediaProperties(
        R2Properties r2,
        String publicBaseUrl,
        long uploadExpirySeconds,
        long avatarMaxBytes,
        long bannerMaxBytes
) {

    public ProfileMediaProperties {
        publicBaseUrl = normalize(publicBaseUrl);
        uploadExpirySeconds = positiveOrDefault(uploadExpirySeconds, 600);
        avatarMaxBytes = positiveOrDefault(avatarMaxBytes, 2 * 1024 * 1024);
        bannerMaxBytes = positiveOrDefault(bannerMaxBytes, 5 * 1024 * 1024);
    }

    public long maxBytesFor(ProfileMediaSlot slot) {
        return slot == ProfileMediaSlot.AVATAR ? avatarMaxBytes : bannerMaxBytes;
    }

    public record R2Properties(
            String endpoint,
            String region,
            String bucket,
            String accessKeyId,
            String secretAccessKey
    ) {

        public R2Properties {
            endpoint = normalize(endpoint);
            region = region == null || region.isBlank() ? "auto" : region.trim();
            bucket = trim(bucket);
            accessKeyId = trim(accessKeyId);
            secretAccessKey = trim(secretAccessKey);
        }
    }

    private static long positiveOrDefault(long value, long fallback) {
        return value > 0 ? value : fallback;
    }

    private static String normalize(String value) {
        String trimmed = trim(value);
        if (trimmed == null) {
            return null;
        }
        return trimmed.endsWith("/") ? trimmed.substring(0, trimmed.length() - 1) : trimmed;
    }

    private static String trim(String value) {
        if (value == null) {
            return null;
        }
        String trimmed = value.trim();
        return trimmed.isEmpty() ? null : trimmed;
    }
}
