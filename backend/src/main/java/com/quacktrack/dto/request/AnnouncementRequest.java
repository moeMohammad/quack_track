package com.quacktrack.dto.request;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;
import java.time.OffsetDateTime;
import java.util.List;

public record AnnouncementRequest(
        @NotBlank @Size(max = 120) String title,
        @NotBlank @Size(max = 3000) String body,
        List<String> placements,
        String status,
        OffsetDateTime startsAt,
        OffsetDateTime expiresAt
) {
}
