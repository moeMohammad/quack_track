package com.quacktrack.dto.response;

public record MediaSeasonResponse(
        Integer seasonNumber,
        String name,
        Integer episodeCount,
        String posterPath,
        Double rating10,
        Double communityRating10,
        Long communityRatingCount
) {
}
