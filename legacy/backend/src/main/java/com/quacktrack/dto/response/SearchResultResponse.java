package com.quacktrack.dto.response;

public record SearchResultResponse(
        String resultType,
        Integer id,
        String mediaType,
        String title,
        Integer releaseYear,
        String posterPath,
        String profilePath,
        Double rating10,
        Integer communityScore100,
        Integer voteCount,
        String knownForDepartment
) {
}
