package com.quacktrack.dto.response;

import java.util.List;

public record LibraryItemDetailResponse(
        String mediaType,
        long tmdbId,
        String title,
        Integer releaseYear,
        String releaseDate,
        Integer seasonCount,
        Integer airedSeasonCount,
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
        List<String> genres,
        Boolean hasUnwatchedAiredEpisode,
        String mediaVariant,
        String parentTitle
) {
    public LibraryItemDetailResponse(
            String mediaType,
            long tmdbId,
            String title,
            Integer releaseYear,
            String releaseDate,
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
        this(
                mediaType,
                tmdbId,
                title,
                releaseYear,
                releaseDate,
                null,
                null,
                posterPath,
                backdropPath,
                rating10,
                status,
                favorite,
                score,
                startedAt,
                completedAt,
                lastInteractedAt,
                seasons,
                watchedEpisodeCount,
                rewatches,
                activeRewatch,
                genres,
                null,
                "main",
                null
        );
    }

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
