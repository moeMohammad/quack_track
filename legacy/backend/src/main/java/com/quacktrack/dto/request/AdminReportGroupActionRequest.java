package com.quacktrack.dto.request;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Size;
import java.time.OffsetDateTime;
import java.util.UUID;

public record AdminReportGroupActionRequest(
        @NotBlank String targetType,
        @NotNull UUID targetId,
        @NotBlank String action,
        @Size(max = 1000) String reason,
        OffsetDateTime suspendedUntil
) {
}
