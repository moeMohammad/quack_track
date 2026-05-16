package com.quacktrack.dto.response;

public record EpisodeProgressEntry(
        String mediaType,
        long tmdbId,
        int seasonNumber,
        int episodeNumber,
        boolean watched
) {
}
