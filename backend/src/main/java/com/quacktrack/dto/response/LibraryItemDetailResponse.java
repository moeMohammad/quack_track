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
}
