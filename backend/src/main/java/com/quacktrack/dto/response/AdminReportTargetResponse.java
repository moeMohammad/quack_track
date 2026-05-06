package com.quacktrack.dto.response;

import java.time.OffsetDateTime;
import java.util.UUID;

public record AdminReportTargetResponse(
        String targetType,
        UUID targetId,
        String title,
        String body,
        String status,
        String url,
        ActorSummaryResponse author,
        FeedMediaSummaryResponse media,
        String reviewTargetType,
        Integer seasonNumber,
        Integer episodeNumber,
        OffsetDateTime createdAt,
        OffsetDateTime deletedAt
) {
}
