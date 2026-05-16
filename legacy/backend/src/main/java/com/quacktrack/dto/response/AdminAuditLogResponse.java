package com.quacktrack.dto.response;

import java.time.OffsetDateTime;
import java.util.Map;
import java.util.UUID;

public record AdminAuditLogResponse(
        UUID id,
        UUID actorId,
        String actorUsername,
        String actorRole,
        String actionType,
        String targetType,
        UUID targetId,
        String reason,
        Map<String, Object> metadata,
        String ipAddress,
        String userAgent,
        OffsetDateTime createdAt
) {
}
