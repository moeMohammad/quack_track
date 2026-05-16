package com.quacktrack.dto.response;

public record SeasonEntryResponse(
        String mediaType,
        long tmdbId,
        int seasonNumber,
        String status,
        Double score,
        int watchedEpisodeCount,
        Integer totalEpisodeCount,
        boolean isCompleted,
        String startedAt,
        String completedAt,
        int rewatches
) {
}
