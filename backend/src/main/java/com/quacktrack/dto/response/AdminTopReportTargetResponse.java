package com.quacktrack.dto.response;

import java.util.UUID;

public record AdminTopReportTargetResponse(
        String targetType,
        UUID targetId,
        long reportCount,
        String preview
) {
}
