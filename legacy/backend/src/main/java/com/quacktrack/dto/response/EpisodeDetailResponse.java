package com.quacktrack.dto.response;

public record EpisodeDetailResponse(
        Integer id,
        Integer seasonNumber,
        Integer episodeNumber,
        String title,
        String overview,
        String airDate,
        Integer runtime,
        Double rating10,
        String stillPath,
        String episodeType
) {
}
