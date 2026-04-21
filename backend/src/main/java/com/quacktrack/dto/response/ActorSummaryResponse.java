package com.quacktrack.dto.response;

import java.util.UUID;

public record ActorSummaryResponse(
        UUID id,
        String username,
        String avatarUrl
) {
}
