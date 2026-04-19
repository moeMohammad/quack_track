package com.quacktrack.dto.request;

public record LibraryItemRequest(
        String status,
        Double score,
        String startedAt,
        Integer rewatches
) {
}
