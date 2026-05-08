package com.quacktrack.config;

import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties(prefix = "app.seo")
public record SeoProperties(
        String siteUrl,
        int sitemapPageSize,
        long cacheSeconds
) {
    public SeoProperties {
        if (siteUrl == null || siteUrl.isBlank()) {
            siteUrl = "http://localhost:5173";
        }
        siteUrl = siteUrl.replaceAll("/+$", "");
        if (sitemapPageSize <= 0) {
            sitemapPageSize = 5000;
        }
        if (cacheSeconds <= 0) {
            cacheSeconds = 3600;
        }
    }
}
