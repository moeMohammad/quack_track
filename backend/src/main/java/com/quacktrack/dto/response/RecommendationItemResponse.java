package com.quacktrack.dto.response;

import java.util.List;

public record RecommendationItemResponse(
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
        String reason,
        int sourceCount,
        String reasonCode,
        List<String> sourceTypes,
        boolean exploration
) {
    public RecommendationItemResponse {
        genreNames = genreNames == null ? List.of() : List.copyOf(genreNames);
        sourceTypes = sourceTypes == null ? List.of() : List.copyOf(sourceTypes);
    }

    public RecommendationItemResponse(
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
            String reason,
            int sourceCount
    ) {
        this(
                id,
                mediaType,
                title,
                releaseYear,
                posterPath,
                backdropPath,
                genreNames,
                rating10,
                communityScore100,
                voteCount,
                reason,
                sourceCount,
                null,
                List.of(),
                false
        );
    }
}
