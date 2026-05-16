package com.quacktrack.dto.request;

public record SeasonEntryRequest(
        String status,
        Double score,
        Integer rewatches,
        String startedAt,
        String completedAt
) {
    public SeasonEntryRequest(String status, Double score, Integer rewatches) {
        this(status, score, rewatches, null, null);
    }
}
