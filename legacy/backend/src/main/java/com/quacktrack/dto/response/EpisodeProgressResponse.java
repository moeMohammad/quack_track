package com.quacktrack.dto.response;

import java.util.List;

public record EpisodeProgressResponse(
        String mediaType,
        long tmdbId,
        int seasonNumber,
        List<EpisodeProgressItem> episodes
) {
}
