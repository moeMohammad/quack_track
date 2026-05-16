package com.quacktrack.dto.response;

public record PersonCreditResponse(
        Integer id,
        String mediaType,
        String title,
        Integer releaseYear,
        String posterPath,
        Double rating10,
        Integer communityScore100
) {
}
