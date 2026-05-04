package com.quacktrack.security;

import java.util.UUID;

public record SessionPrincipal(
        UUID userId,
        String email,
        String username,
        String bio,
        String avatarUrl,
        String bannerUrl,
        String role
) {
    public SessionPrincipal {
        role = role == null || role.isBlank() ? "user" : role;
    }

    public SessionPrincipal(UUID userId, String email, String username, String bio, String avatarUrl, String bannerUrl) {
        this(userId, email, username, bio, avatarUrl, bannerUrl, "user");
    }
}
