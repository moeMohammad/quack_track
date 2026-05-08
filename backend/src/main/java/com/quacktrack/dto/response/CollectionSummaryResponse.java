package com.quacktrack.dto.response;

import java.util.List;
import java.util.UUID;

public record CollectionSummaryResponse(
        UUID id,
        String name,
        String slug,
        String description,
        int itemCount,
        List<CollectionMediaResponse> previewItems,
        String createdAt,
        String updatedAt,
        boolean ownedByViewer,
        boolean containsRequestedMedia,
        String visibility
) {
    public CollectionSummaryResponse {
        visibility = visibility == null || visibility.isBlank() ? "public" : visibility;
    }
}
