package com.quacktrack.dto.response;

public record FavoriteResponse(
        String mediaType,
        long tmdbId,
        boolean favorite,
        String mediaVariant
) {
    public FavoriteResponse(String mediaType, long tmdbId, boolean favorite) {
        this(mediaType, tmdbId, favorite, "main");
    }
}
