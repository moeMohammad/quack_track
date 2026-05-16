package com.quacktrack.dto.response;

import java.time.OffsetDateTime;
import java.util.UUID;

public record NotificationResponse(
        UUID id,
        String notificationType,
        ActorSummaryResponse actor,
        UUID postId,
        UUID reviewId,
        UUID commentId,
        String preview,
        OffsetDateTime readAt,
        OffsetDateTime createdAt
) {
    public NotificationResponse(
            UUID id,
            String notificationType,
            ActorSummaryResponse actor,
            UUID postId,
            UUID commentId,
            String preview,
            OffsetDateTime readAt,
            OffsetDateTime createdAt
    ) {
        this(id, notificationType, actor, postId, null, commentId, preview, readAt, createdAt);
    }
}
