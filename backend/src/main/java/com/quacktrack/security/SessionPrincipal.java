package com.quacktrack.security;

import java.util.UUID;

public record SessionPrincipal(
        UUID userId,
        String email,
        String username,
        String bio,
        String avatarUrl,
        String bannerUrl,
        String role,
        boolean emailVerified
) {
    public SessionPrincipal {
        role = role == null || role.isBlank() ? "user" : role;
    }

    public SessionPrincipal(UUID userId, String email, String username, String bio, String avatarUrl, String bannerUrl, String role) {
        this(userId, email, username, bio, avatarUrl, bannerUrl, role, false);
    }

    public SessionPrincipal(UUID userId, String email, String username, String bio, String avatarUrl, String bannerUrl) {
        this(userId, email, username, bio, avatarUrl, bannerUrl, "user", false);
    }
}
