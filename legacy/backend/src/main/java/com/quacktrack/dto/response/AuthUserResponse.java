package com.quacktrack.dto.response;

import java.util.UUID;

public record AuthUserResponse(
        UUID id,
        String email,
        String username,
        String role,
        String bio,
        String avatarUrl,
        String bannerUrl,
        boolean emailVerified
) {
    public AuthUserResponse {
        role = role == null || role.isBlank() ? "user" : role;
    }

    public AuthUserResponse(UUID id, String email, String username, String bio, String avatarUrl, String bannerUrl) {
        this(id, email, username, "user", bio, avatarUrl, bannerUrl, false);
    }
}
