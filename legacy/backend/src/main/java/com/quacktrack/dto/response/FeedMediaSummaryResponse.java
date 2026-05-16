package com.quacktrack.dto.response;

public record FeedMediaSummaryResponse(
        String mediaType,
        long tmdbId,
        String title,
        String posterPath,
        String mediaVariant,
        String parentTitle
) {
    public FeedMediaSummaryResponse(String mediaType, long tmdbId, String title, String posterPath) {
        this(mediaType, tmdbId, title, posterPath, "main", null);
    }
}
