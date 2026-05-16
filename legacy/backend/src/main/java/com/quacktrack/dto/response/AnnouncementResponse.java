package com.quacktrack.dto.response;

import java.time.OffsetDateTime;
import java.util.List;
import java.util.UUID;

public record AnnouncementResponse(
        UUID id,
        String title,
        String body,
        List<String> placements,
        String status,
        OffsetDateTime startsAt,
        OffsetDateTime expiresAt,
        OffsetDateTime publishedAt,
        OffsetDateTime unpublishedAt,
        OffsetDateTime createdAt,
        OffsetDateTime updatedAt
) {
}
