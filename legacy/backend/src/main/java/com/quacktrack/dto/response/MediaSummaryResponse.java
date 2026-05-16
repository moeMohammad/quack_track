package com.quacktrack.dto.response;

import java.util.List;

public record MediaSummaryResponse(
        Integer id,
        String mediaType,
        String title,
        Integer releaseYear,
        String posterPath,
        String backdropPath,
        List<String> genreNames,
        Double rating10,
        Integer communityScore100,
        Integer voteCount,
        String mediaVariant,
        String parentTitle
) {
    public MediaSummaryResponse(
            Integer id,
            String mediaType,
            String title,
            Integer releaseYear,
            String posterPath,
            String backdropPath,
            List<String> genreNames,
            Double rating10,
            Integer communityScore100,
            Integer voteCount
    ) {
        this(id, mediaType, title, releaseYear, posterPath, backdropPath, genreNames, rating10, communityScore100, voteCount, "main", null);
    }
}
