package com.quacktrack.dto.response;

public record MediaSeasonResponse(
        Integer seasonNumber,
        String name,
        Integer episodeCount,
        String posterPath,
        Double rating10,
        Double communityRating10,
        Long communityRatingCount,
        String airDate
) {
    public MediaSeasonResponse(
            Integer seasonNumber,
            String name,
            Integer episodeCount,
            String posterPath,
            Double rating10,
            Double communityRating10,
            Long communityRatingCount
    ) {
        this(
                seasonNumber,
                name,
                episodeCount,
                posterPath,
                rating10,
                communityRating10,
                communityRatingCount,
                null
        );
    }
}
