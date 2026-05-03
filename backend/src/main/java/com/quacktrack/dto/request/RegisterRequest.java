package com.quacktrack.dto.request;

import jakarta.validation.constraints.Email;
import jakarta.validation.constraints.AssertTrue;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;

public record RegisterRequest(
        @NotBlank @Email String email,
        @NotBlank
        @Size(min = 3, max = 30)
        @Pattern(regexp = "^[A-Za-z0-9_. ]+$", message = "Username can only contain letters, digits, underscores, dots, and spaces")
        String username,
        @NotBlank @Size(min = 8, max = 120) String password,
        @NotNull @AssertTrue(message = "You must confirm you are at least 16 years old")
        Boolean ageConfirmed,
        @NotNull @AssertTrue(message = "You must accept the Terms of Service")
        Boolean acceptedTerms
) {
}
