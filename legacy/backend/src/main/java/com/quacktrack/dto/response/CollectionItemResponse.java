package com.quacktrack.dto.response;

import java.util.UUID;

public record CollectionItemResponse(
        UUID id,
        String mediaType,
        long tmdbId,
        String title,
        Integer releaseYear,
        String posterPath,
        String backdropPath,
        int position,
        String addedAt,
        String mediaVariant,
        String parentTitle
) {
    public CollectionItemResponse(
            UUID id,
            String mediaType,
            long tmdbId,
            String title,
            Integer releaseYear,
            String posterPath,
            String backdropPath,
            int position,
            String addedAt
    ) {
        this(id, mediaType, tmdbId, title, releaseYear, posterPath, backdropPath, position, addedAt, "main", null);
    }
}
