package com.quacktrack.dto.request;

import java.util.Map;
import java.util.UUID;

public record RecommendationEventRequest(
        String eventType,
        String mediaType,
        String mediaVariant,
        Long tmdbId,
        String section,
        Integer rank,
        String reasonCode,
        UUID requestId,
        Map<String, Object> metadata
) {
}
