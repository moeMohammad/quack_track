package com.quacktrack.dto.request;

public record LibraryItemRequest(
        String status,
        Double score,
        String startedAt,
        String completedAt,
        Integer rewatches
) {
    public LibraryItemRequest(String status, Double score, String startedAt, Integer rewatches) {
        this(status, score, startedAt, null, rewatches);
    }
}
