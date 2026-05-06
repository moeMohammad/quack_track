package com.quacktrack.dto.request;

import jakarta.validation.constraints.Size;
import java.time.OffsetDateTime;

public record AdminUserActionRequest(
        @Size(max = 1000) String reason,
        OffsetDateTime suspendedUntil
) {
}
