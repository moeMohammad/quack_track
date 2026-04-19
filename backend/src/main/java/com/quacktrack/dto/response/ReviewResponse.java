package com.quacktrack.dto.response;

public record ReviewResponse(
        long id,
        String username,
        String avatarUrl,
        int score10,
        String timeAgo,
        String body,
        int likes
) {
}
