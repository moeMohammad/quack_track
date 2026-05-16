package com.quacktrack.dto.response;

import java.time.OffsetDateTime;

public record AccountRestrictionResponse(
        int status,
        String error,
        String message,
        OffsetDateTime timestamp,
        String accountStatus,
        String reason,
        OffsetDateTime suspendedUntil,
        OffsetDateTime banDeleteAfter
) {
}
