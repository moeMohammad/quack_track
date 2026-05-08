package com.quacktrack.dto.response;

import java.time.OffsetDateTime;
import java.util.UUID;
import com.fasterxml.jackson.annotation.JsonInclude;

@JsonInclude(JsonInclude.Include.NON_NULL)
public record ReviewResponse(
        UUID id,
        ActorSummaryResponse author,
        FeedMediaSummaryResponse media,
        String targetType,
        Integer seasonNumber,
        Integer episodeNumber,
        String sentiment,
        String body,
        OffsetDateTime createdAt,
        OffsetDateTime updatedAt,
        long upvoteCount,
        long downvoteCount,
        double rankingScore,
        String viewerVote,
        boolean ownedByViewer,
        String visibility
) {
    public ReviewResponse {
        visibility = visibility == null || visibility.isBlank() ? "public" : visibility;
    }
}
