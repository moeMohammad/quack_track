package com.quacktrack.dto.response;

public record SeasonEpisodeResponse(
        Integer id,
        Integer episodeNumber,
        String title,
        String airDate,
        Integer runtime,
        Double rating10,
        String stillPath
) {
}
