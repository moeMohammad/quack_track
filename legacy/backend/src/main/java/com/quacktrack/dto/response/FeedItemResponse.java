package com.quacktrack.dto.response;

import java.time.OffsetDateTime;
import java.util.UUID;

public record FeedItemResponse(
        UUID id,
        String feedItemType,
        ActorSummaryResponse actor,
        FeedMediaSummaryResponse media,
        String body,
        String activityType,
        UUID reviewId,
        Integer seasonNumber,
        Integer episodeNumber,
        OffsetDateTime createdAt,
        long likeCount,
        long commentCount,
        boolean likedByViewer
) {
}
