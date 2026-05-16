package com.quacktrack.dto.response;

import java.util.UUID;

public record AdminTopUserResponse(
        UUID id,
        String username,
        String role,
        String avatarUrl,
        long count
) {
}
