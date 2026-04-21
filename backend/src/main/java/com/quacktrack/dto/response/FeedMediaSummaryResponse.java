package com.quacktrack.dto.response;

public record FeedMediaSummaryResponse(
        String mediaType,
        long tmdbId,
        String title,
        String posterPath
) {
}
