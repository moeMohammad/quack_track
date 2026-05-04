package com.quacktrack.dto.response;

import java.util.UUID;

public record UserSummaryResponse(
        UUID id,
        String username,
        String avatarUrl,
        String role
) {
    public UserSummaryResponse {
        role = role == null || role.isBlank() ? "user" : role;
    }

    public UserSummaryResponse(UUID id, String username, String avatarUrl) {
        this(id, username, avatarUrl, "user");
    }
}
