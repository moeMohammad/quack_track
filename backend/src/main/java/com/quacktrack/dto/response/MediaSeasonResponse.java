package com.quacktrack.dto.response;

public record MediaSeasonResponse(
        Integer seasonNumber,
        String name,
        Integer episodeCount,
        String posterPath
) {
}
