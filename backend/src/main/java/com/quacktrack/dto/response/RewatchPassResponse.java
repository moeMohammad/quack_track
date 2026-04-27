package com.quacktrack.dto.response;

public record RewatchPassResponse(
        String mediaType,
        long tmdbId,
        String scope,
        Integer seasonNumber,
        String status,
        String startedAt,
        String completedAt,
        int rewatches,
        int showRewatches
) {
}
