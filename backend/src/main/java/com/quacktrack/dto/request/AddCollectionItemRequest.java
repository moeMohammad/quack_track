package com.quacktrack.dto.request;

public record AddCollectionItemRequest(
        String mediaType,
        long tmdbId,
        String mediaVariant
) {
    public AddCollectionItemRequest(String mediaType, long tmdbId) {
        this(mediaType, tmdbId, "main");
    }
}
