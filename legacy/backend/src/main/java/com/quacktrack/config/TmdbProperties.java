package com.quacktrack.config;

import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties(prefix = "tmdb")
public record TmdbProperties(
        String baseUrl,
        String readAccessToken,
        String language
) {

    public TmdbProperties {
        baseUrl = baseUrl == null || baseUrl.isBlank() ? "https://api.themoviedb.org/3" : baseUrl;
        language = language == null || language.isBlank() ? "en-US" : language;
    }
}
