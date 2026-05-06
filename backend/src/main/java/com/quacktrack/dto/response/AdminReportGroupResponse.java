package com.quacktrack.dto.response;

import java.time.OffsetDateTime;
import java.util.List;
import java.util.UUID;

public record AdminReportGroupResponse(
        String targetType,
        UUID targetId,
        String status,
        long reportCount,
        OffsetDateTime firstReportedAt,
        OffsetDateTime latestReportedAt,
        String targetPreview,
        AdminReportTargetResponse target,
        ActorSummaryResponse targetOwner,
        List<AdminReportEntryResponse> reports
) {
}
