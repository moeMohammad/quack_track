package com.quacktrack.dto.request;

public record AddCollectionItemRequest(
        String mediaType,
        long tmdbId
) {
}
