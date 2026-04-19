package com.quacktrack.dto.request;

public record SeasonEntryRequest(
        String status,
        Double score,
        Integer rewatches
) {
}
