package com.quacktrack.dto.response;

import java.time.OffsetDateTime;
import java.util.UUID;

public record AdminReportEntryResponse(
        UUID id,
        ActorSummaryResponse reporter,
        String reason,
        String status,
        OffsetDateTime createdAt
) {
}
