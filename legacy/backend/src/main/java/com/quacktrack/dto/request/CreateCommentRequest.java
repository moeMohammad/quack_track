package com.quacktrack.dto.request;

import java.util.UUID;

public record CreateCommentRequest(
        String body,
        UUID parentCommentId
) {
}
