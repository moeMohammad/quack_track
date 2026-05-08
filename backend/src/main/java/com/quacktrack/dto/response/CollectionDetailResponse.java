package com.quacktrack.dto.response;

import java.util.List;
import java.util.UUID;

public record CollectionDetailResponse(
        UUID id,
        UserSummaryResponse owner,
        String name,
        String slug,
        String description,
        int itemCount,
        List<CollectionItemResponse> items,
        String createdAt,
        String updatedAt,
        boolean ownedByViewer,
        String visibility
) {
    public CollectionDetailResponse {
        visibility = visibility == null || visibility.isBlank() ? "public" : visibility;
    }
}
