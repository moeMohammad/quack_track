package com.quacktrack.dto.response;

import java.time.OffsetDateTime;
import java.util.UUID;

public record PostCommentResponse(
        UUID id,
        ActorSummaryResponse author,
        ActorSummaryResponse replyToUser,
        UUID parentCommentId,
        String body,
        OffsetDateTime createdAt
) {
}
