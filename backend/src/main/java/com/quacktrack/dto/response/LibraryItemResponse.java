package com.quacktrack.dto.response;

public record LibraryItemResponse(
        String mediaType,
        long tmdbId,
        String status,
        boolean favorite,
        Double score,
        String startedAt,
        String completedAt,
        int rewatches
) {
}
