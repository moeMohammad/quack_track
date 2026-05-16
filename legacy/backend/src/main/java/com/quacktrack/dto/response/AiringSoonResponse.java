package com.quacktrack.dto.response;

public record AiringSoonResponse(
        String mediaType,
        long tmdbId,
        String title,
        String posterPath,
        int seasonNumber,
        int episodeNumber,
        String airDate
) {
}
