package com.quacktrack.dto.response;

public record LibraryItemResponse(
        String mediaType,
        long tmdbId,
        String status,
        boolean favorite,
        Double score,
        String startedAt,
        String completedAt,
        int rewatches,
        String mediaVariant
) {
    public LibraryItemResponse(
            String mediaType,
            long tmdbId,
            String status,
            boolean favorite,
            Double score,
            String startedAt,
            String completedAt,
            int rewatches
    ) {
        this(mediaType, tmdbId, status, favorite, score, startedAt, completedAt, rewatches, "main");
    }
}
