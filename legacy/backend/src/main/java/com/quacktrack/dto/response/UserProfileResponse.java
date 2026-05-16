package com.quacktrack.dto.response;

import java.time.OffsetDateTime;
import java.util.UUID;

public record UserProfileResponse(
        UUID id,
        String username,
        String role,
        String bio,
        String avatarUrl,
        String bannerUrl,
        boolean emailVerified,
        OffsetDateTime createdAt,
        long followersCount,
        long followingCount,
        boolean isFollowing,
        boolean isSelf,
        ProfileStatsResponse stats,
        String visibility
) {
    public UserProfileResponse {
        role = role == null || role.isBlank() ? "user" : role;
        visibility = visibility == null || visibility.isBlank() ? "public" : visibility;
    }
}
