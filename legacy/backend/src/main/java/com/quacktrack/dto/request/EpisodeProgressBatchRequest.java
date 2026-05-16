package com.quacktrack.dto.request;

import java.util.List;

public record EpisodeProgressBatchRequest(
        List<Change> changes
) {
    public EpisodeProgressBatchRequest {
        changes = changes == null ? List.of() : List.copyOf(changes);
    }

    public record Change(
            int episodeNumber,
            boolean watched
    ) {
    }
}
