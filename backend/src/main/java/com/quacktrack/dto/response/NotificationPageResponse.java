package com.quacktrack.dto.response;

import java.util.List;

public record NotificationPageResponse(
        List<NotificationResponse> content,
        int page,
        int size,
        long totalElements,
        int totalPages,
        boolean last,
        long unreadCount
) {
}
