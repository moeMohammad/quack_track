package com.quacktrack.dto.response;

import java.util.List;

public record EpisodeProgressBatchResponse(
        String mediaType,
        long tmdbId,
        int seasonNumber,
        List<EpisodeProgressEntry> accepted,
        List<Integer> rejectedEpisodeNumbers,
        boolean seasonCompleted,
        String activitySummary
) {
    public EpisodeProgressBatchResponse {
        accepted = accepted == null ? List.of() : List.copyOf(accepted);
        rejectedEpisodeNumbers = rejectedEpisodeNumbers == null ? List.of() : List.copyOf(rejectedEpisodeNumbers);
    }
}
