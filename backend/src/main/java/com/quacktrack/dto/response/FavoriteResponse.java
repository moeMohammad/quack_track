package com.quacktrack.dto.response;

public record FavoriteResponse(
        String mediaType,
        long tmdbId,
        boolean favorite
) {
}
