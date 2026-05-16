package com.quacktrack.dto.response;

import java.util.UUID;

public record ActorSummaryResponse(
        UUID id,
        String username,
        String avatarUrl,
        String role
) {
    public ActorSummaryResponse {
        role = role == null || role.isBlank() ? "user" : role;
    }

    public ActorSummaryResponse(UUID id, String username, String avatarUrl) {
        this(id, username, avatarUrl, "user");
    }
}
