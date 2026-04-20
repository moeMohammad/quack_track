package com.quacktrack.dto.request;

import jakarta.validation.constraints.Size;

public record UpdateProfileRequest(
        @Size(max = 280, message = "Bio must be 280 characters or fewer")
        String bio
) {
}
