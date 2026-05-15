package com.quacktrack.service;

import java.util.Map;
import java.util.UUID;

public record RecommendationFeedbackEvent(
        String eventType,
        String mediaType,
        String mediaVariant,
        long tmdbId,
        String section,
        Integer rank,
        String reasonCode,
        UUID requestId,
        Map<String, Object> metadata
) {
}
