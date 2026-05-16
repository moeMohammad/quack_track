package com.quacktrack.dto.response;

public record MediaCastResponse(
        Integer id,
        String name,
        String character,
        String profilePath
) {
}
