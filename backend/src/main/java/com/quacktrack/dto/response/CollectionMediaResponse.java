package com.quacktrack.dto.response;

public record CollectionMediaResponse(
        String mediaType,
        long tmdbId,
        String title,
        Integer releaseYear,
        String posterPath,
        String backdropPath,
        String mediaVariant,
        String parentTitle
) {
    public CollectionMediaResponse(
            String mediaType,
            long tmdbId,
            String title,
            Integer releaseYear,
            String posterPath,
            String backdropPath
    ) {
        this(mediaType, tmdbId, title, releaseYear, posterPath, backdropPath, "main", null);
    }
}
