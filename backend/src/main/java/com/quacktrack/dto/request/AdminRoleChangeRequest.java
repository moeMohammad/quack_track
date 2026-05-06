package com.quacktrack.dto.request;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;

public record AdminRoleChangeRequest(
        @NotBlank String role,
        @Size(max = 1000) String reason
) {
}
