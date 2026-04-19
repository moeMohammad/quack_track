package com.quacktrack.dto.response;

import java.util.UUID;

public record AuthUserResponse(
        UUID id,
        String email,
        String handle,
        String displayName,
        String bio,
        String avatarUrl,
        String bannerUrl
) {
}
