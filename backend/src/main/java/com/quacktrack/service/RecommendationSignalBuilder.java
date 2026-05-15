package com.quacktrack.service;

import java.time.OffsetDateTime;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import org.springframework.stereotype.Component;

@Component
class RecommendationSignalBuilder {

    private static final Set<String> NEGATIVE_EVENT_TYPES = Set.of("hide", "not_interested");
    private static final Set<String> POSITIVE_EVENT_TYPES = Set.of("open", "add_to_library", "favorite");

    private final RecommendationStore store;
    private final RecommendationScorer scorer;

    RecommendationSignalBuilder(RecommendationStore store, RecommendationScorer scorer) {
        this.store = store;
        this.scorer = scorer;
    }

    UserTasteProfile build(UUID userId, Set<MediaKey> viewerLibrary, OffsetDateTime now) {
        List<TasteItem> tasteItems = store.loadTasteItems(userId);
        Map<String, Double> weights = new LinkedHashMap<>(scorer.buildGenreWeights(tasteItems));
        Set<String> suppressedGenres = suppressedGenres(tasteItems);
        Set<MediaKey> negativeKeys = new LinkedHashSet<>();
        List<MediaKey> likedKeys = new ArrayList<>(viewerLibrary);

        OffsetDateTime since = now.minusDays(180);
        for (RecommendationEventSignal event : store.loadRecentRecommendationEvents(userId, since)) {
            if (NEGATIVE_EVENT_TYPES.contains(event.eventType())) {
                negativeKeys.add(event.key());
            } else if (POSITIVE_EVENT_TYPES.contains(event.eventType()) && !likedKeys.contains(event.key())) {
                likedKeys.add(event.key());
            }
        }

        double maxWeight = weights.values().stream()
                .mapToDouble(Double::doubleValue)
                .max()
                .orElse(0.0);
        return new UserTasteProfile(Map.copyOf(weights), Set.copyOf(negativeKeys), Set.copyOf(suppressedGenres), List.copyOf(likedKeys), maxWeight);
    }

    private Set<String> suppressedGenres(List<TasteItem> tasteItems) {
        Set<String> suppressed = new LinkedHashSet<>();
        for (TasteItem item : tasteItems) {
            boolean negative = "dropped".equals(item.status()) || (item.score() != null && item.score() <= 4.0);
            if (negative) {
                suppressed.addAll(item.genres());
            }
        }
        return suppressed;
    }
}
