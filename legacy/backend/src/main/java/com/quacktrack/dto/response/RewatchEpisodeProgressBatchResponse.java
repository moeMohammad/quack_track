package com.quacktrack.dto.response;

import java.util.List;

public record RewatchEpisodeProgressBatchResponse(
        String mediaType,
        long tmdbId,
        int seasonNumber,
        List<RewatchEpisodeProgressEntry> accepted,
        List<Integer> rejectedEpisodeNumbers,
        boolean passCompleted,
        int seasonRewatches,
        int showRewatches,
        String activitySummary
) {
    public RewatchEpisodeProgressBatchResponse {
        accepted = accepted == null ? List.of() : List.copyOf(accepted);
        rejectedEpisodeNumbers = rejectedEpisodeNumbers == null ? List.of() : List.copyOf(rejectedEpisodeNumbers);
    }
}
