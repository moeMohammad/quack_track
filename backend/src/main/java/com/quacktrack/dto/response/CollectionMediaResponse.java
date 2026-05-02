package com.quacktrack.dto.response;

public record CollectionMediaResponse(
        String mediaType,
        long tmdbId,
        String title,
        Integer releaseYear,
        String posterPath,
        String backdropPath
) {
}
