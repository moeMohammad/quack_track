package com.quacktrack.dto.response;

import java.util.UUID;

public record UserProfileResponse(
        UUID id,
        String username,
        String bio,
        String avatarUrl,
        String bannerUrl,
        long followersCount,
        long followingCount,
        boolean isFollowing,
        boolean isSelf
) {
}
