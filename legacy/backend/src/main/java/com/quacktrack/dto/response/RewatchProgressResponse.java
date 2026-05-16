package com.quacktrack.dto.response;

import java.util.List;

public record RewatchProgressResponse(
        String mediaType,
        long tmdbId,
        int seasonNumber,
        String status,
        String startedAt,
        String completedAt,
        int seasonRewatches,
        int showRewatches,
        List<EpisodeProgressItem> episodes
) {
}
