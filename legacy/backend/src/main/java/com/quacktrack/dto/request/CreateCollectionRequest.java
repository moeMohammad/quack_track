package com.quacktrack.dto.request;

public record CreateCollectionRequest(
        String name,
        String description
) {
}
