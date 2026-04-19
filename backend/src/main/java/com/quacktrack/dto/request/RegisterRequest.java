package com.quacktrack.dto.request;

import jakarta.validation.constraints.Email;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;

public record RegisterRequest(
        @NotBlank @Email String email,
        @NotBlank @Size(min = 3, max = 24) String handle,
        @NotBlank @Size(min = 1, max = 80) String displayName,
        @NotBlank @Size(min = 8, max = 120) String password
) {
}
