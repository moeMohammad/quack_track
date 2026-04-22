package com.quacktrack.dto.request;

import jakarta.validation.constraints.NotBlank;

public record CompleteProfileMediaUploadRequest(
        @NotBlank(message = "Profile media slot is required")
        String slot,
        @NotBlank(message = "Object key is required")
        String objectKey
) {
}
