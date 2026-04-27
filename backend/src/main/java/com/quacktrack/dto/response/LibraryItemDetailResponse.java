package com.quacktrack.dto.response;

import java.util.List;

public record LibraryItemDetailResponse(
        String mediaType,
        long tmdbId,
        String title,
        Integer releaseYear,
        String posterPath,
        String backdropPath,
        Double rating10,
        String status,
        boolean favorite,
        Double score,
        String startedAt,
        String completedAt,
        String lastInteractedAt,
        List<SeasonSummary> seasons,
        int watchedEpisodeCount,
        int rewatches,
        ActiveRewatchSummary activeRewatch,
        List<String> genres
) {
    public record SeasonSummary(
            int seasonNumber,
            String status,
            Double score,
            boolean completed,
            int watchedEpisodeCount,
            Integer totalEpisodeCount,
            String startedAt,
            String completedAt,
            int rewatches
    ) {
    }

    public record ActiveRewatchSummary(
            int seasonNumber,
            Integer nextEpisodeNumber,
            int watchedEpisodeCount,
            Integer totalEpisodeCount,
            String startedAt
    ) {
    }
}
