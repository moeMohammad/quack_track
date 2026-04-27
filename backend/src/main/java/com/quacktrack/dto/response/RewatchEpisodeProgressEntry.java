package com.quacktrack.dto.response;

public record RewatchEpisodeProgressEntry(
        String mediaType,
        long tmdbId,
        int seasonNumber,
        int episodeNumber,
        boolean watched,
        boolean passCompleted,
        int seasonRewatches,
        int showRewatches
) {
}
