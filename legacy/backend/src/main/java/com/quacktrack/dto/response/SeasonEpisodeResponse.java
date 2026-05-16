package com.quacktrack.dto.response;

public record SeasonEpisodeResponse(
        Integer id,
        Integer episodeNumber,
        String title,
        String airDate,
        Integer runtime,
        Double rating10,
        String stillPath,
        String episodeType
) {
    public SeasonEpisodeResponse(
            Integer id,
            Integer episodeNumber,
            String title,
            String airDate,
            Integer runtime,
            Double rating10,
            String stillPath
    ) {
        this(id, episodeNumber, title, airDate, runtime, rating10, stillPath, null);
    }
}
