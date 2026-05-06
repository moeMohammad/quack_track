package com.quacktrack.dto.response;

import java.time.OffsetDateTime;
import java.util.UUID;

public record AdminUserDetailResponse(
        UUID id,
        String username,
        String email,
        String role,
        String accountStatus,
        boolean emailVerified,
        OffsetDateTime createdAt,
        OffsetDateTime suspendedUntil,
        OffsetDateTime banDeleteAfter,
        String moderationReason,
        long warningCount,
        long activeSessionCount
) {
}
