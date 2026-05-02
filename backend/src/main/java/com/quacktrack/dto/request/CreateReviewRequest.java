package com.quacktrack.dto.request;

public record CreateReviewRequest(
        String body,
        String sentiment
) {
}
