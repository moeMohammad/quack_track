package com.quacktrack.dto.request;

import jakarta.validation.constraints.Size;

public record ModerationActionRequest(
        @Size(max = 1000) String reason,
        Boolean warnUser
) {
}
