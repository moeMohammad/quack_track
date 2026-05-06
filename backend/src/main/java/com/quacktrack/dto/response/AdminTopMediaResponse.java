package com.quacktrack.dto.response;

public record AdminTopMediaResponse(
        String mediaType,
        long tmdbId,
        String title,
        String posterPath,
        long count
) {
}
