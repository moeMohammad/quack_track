package com.quacktrack.security;

import java.util.UUID;

public record SessionPrincipal(
        UUID userId,
        String email,
        String username,
        String bio,
        String avatarUrl,
        String bannerUrl
) {
}
