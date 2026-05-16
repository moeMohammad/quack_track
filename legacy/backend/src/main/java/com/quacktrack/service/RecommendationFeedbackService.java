package com.quacktrack.service;

import java.util.Map;
import java.util.Set;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.web.server.ResponseStatusException;

@Service
public class RecommendationFeedbackService {

    private static final Set<String> EVENT_TYPES = Set.of(
            "impression",
            "open",
            "add_to_library",
            "favorite",
            "hide",
            "not_interested"
    );
    private static final Set<String> MEDIA_TYPES = Set.of("movie", "tv");
    private static final Set<String> MEDIA_VARIANTS = Set.of("main", "specials");

    private final RecommendationStore store;

    RecommendationFeedbackService(RecommendationStore store) {
        this.store = store;
    }

    public void recordEvent(UUID userId, RecommendationFeedbackEvent event) {
        validate(event);
        RecommendationFeedbackEvent normalized = normalize(event);
        if ("impression".equals(normalized.eventType())
                && normalized.requestId() != null
                && normalized.rank() != null
                && store.duplicateRecommendationEventExists(userId, normalized)) {
            return;
        }
        store.saveRecommendationEvent(userId, normalized);
    }

    private void validate(RecommendationFeedbackEvent event) {
        if (event == null) {
            throw badRequest("Recommendation event is required");
        }
        if (!EVENT_TYPES.contains(event.eventType())) {
            throw badRequest("Unsupported recommendation event type");
        }
        if (!MEDIA_TYPES.contains(event.mediaType())) {
            throw badRequest("Unsupported media type");
        }
        String variant = event.mediaVariant() == null ? "main" : event.mediaVariant();
        if (!MEDIA_VARIANTS.contains(variant)) {
            throw badRequest("Unsupported media variant");
        }
        if (event.tmdbId() <= 0) {
            throw badRequest("tmdbId must be positive");
        }
        if (event.rank() != null && event.rank() <= 0) {
            throw badRequest("rank must be positive");
        }
    }

    private ResponseStatusException badRequest(String message) {
        return new ResponseStatusException(HttpStatus.BAD_REQUEST, message);
    }

    static RecommendationFeedbackEvent normalize(RecommendationFeedbackEvent event) {
        return new RecommendationFeedbackEvent(
                event.eventType(),
                event.mediaType(),
                event.mediaVariant() == null ? "main" : event.mediaVariant(),
                event.tmdbId(),
                event.section(),
                event.rank(),
                event.reasonCode(),
                event.requestId(),
                event.metadata() == null ? Map.of() : Map.copyOf(event.metadata())
        );
    }
}
