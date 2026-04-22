package com.quacktrack.dto.request;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Positive;

public record CreateProfileMediaUploadRequest(
        @NotBlank(message = "Profile media slot is required")
        String slot,
        @NotBlank(message = "Content type is required")
        String contentType,
        @Positive(message = "File size must be positive")
        long fileSize
) {
}
