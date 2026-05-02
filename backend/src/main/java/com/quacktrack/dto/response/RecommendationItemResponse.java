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
        int sourceCount
) {
}
