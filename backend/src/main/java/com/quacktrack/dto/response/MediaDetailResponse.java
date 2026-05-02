package com.quacktrack.dto.response;

import java.util.List;

public record MediaDetailResponse(
        Integer id,
        String mediaType,
        String title,
        String originalTitle,
        String overview,
        String status,
        List<String> genres,
        Integer runtime,
        Integer seasonCount,
        Integer episodeCount,
        String networkOrStudio,
        String country,
        String certification,
        String posterPath,
        String backdropPath,
        Double rating10,
        Integer communityScore100,
        Integer voteCount,
        Double communityRating10,
        Long communityRatingCount,
        List<MediaCastResponse> cast,
        List<String> tags,
        List<MediaSeasonResponse> seasons
) {
}
