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
        String addedAt
) {
}
