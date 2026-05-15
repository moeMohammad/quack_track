package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpStatus;
import org.springframework.web.server.ResponseStatusException;

class RecommendationFeedbackServiceTest {

    @Test
    void rejectsUnsupportedEventTypes() {
        FakeStore store = new FakeStore();
        RecommendationFeedbackService service = new RecommendationFeedbackService(store);

        ResponseStatusException exception = assertThrows(ResponseStatusException.class, () -> service.recordEvent(
                UUID.randomUUID(),
                new RecommendationFeedbackEvent("watched", "movie", "main", 101L, "personal", 1, "because_genre", UUID.randomUUID(), Map.of())
        ));

        assertEquals(HttpStatus.BAD_REQUEST, exception.getStatusCode());
    }

    @Test
    void ignoresDuplicateImpressionsForSameRequestMediaAndRank() {
        UUID userId = UUID.randomUUID();
        UUID requestId = UUID.randomUUID();
        FakeStore store = new FakeStore();
        store.duplicate = true;
        RecommendationFeedbackService service = new RecommendationFeedbackService(store);

        service.recordEvent(userId, new RecommendationFeedbackEvent(
                "impression",
                "movie",
                "main",
                101L,
                "personal",
                1,
                "because_genre",
                requestId,
                Map.of()
        ));

        assertEquals(0, store.savedCount);
    }

    private static final class FakeStore implements RecommendationStore {
        boolean duplicate;
        int savedCount;

        @Override
        public Optional<CachedRecommendationRun> findRun(UUID userId) {
            return Optional.empty();
        }

        @Override
        public java.util.List<com.quacktrack.dto.response.RecommendationItemResponse> findItems(UUID userId, String section) {
            return java.util.List.of();
        }

        @Override
        public java.util.List<TasteItem> loadTasteItems(UUID userId) {
            return java.util.List.of();
        }

        @Override
        public java.util.Set<MediaKey> loadViewerLibraryKeys(UUID userId) {
            return java.util.Set.of();
        }

        @Override
        public java.util.List<SocialCandidate> loadSocialCandidates(UUID userId) {
            return java.util.List.of();
        }

        @Override
        public java.util.List<CandidateItem> loadLocalCatalogCandidates(java.util.Set<MediaKey> excluded, int limit) {
            return java.util.List.of();
        }

        @Override
        public java.util.List<CollaborativeCandidate> loadCollaborativeCandidates(
                java.util.List<MediaKey> seedKeys,
                java.util.Set<MediaKey> excluded,
                int limit
        ) {
            return java.util.List.of();
        }

        @Override
        public java.util.List<RecommendationEventSignal> loadRecentRecommendationEvents(UUID userId, java.time.OffsetDateTime since) {
            return java.util.List.of();
        }

        @Override
        public double globalAverageRating() {
            return 7.0;
        }

        @Override
        public boolean duplicateRecommendationEventExists(UUID userId, RecommendationFeedbackEvent event) {
            return duplicate;
        }

        @Override
        public void saveRecommendationEvent(UUID userId, RecommendationFeedbackEvent event) {
            savedCount++;
        }

        @Override
        public String tasteFingerprint(UUID userId) {
            return "taste";
        }

        @Override
        public String followFingerprint(UUID userId) {
            return "follow";
        }

        @Override
        public void replaceCache(
                UUID userId,
                java.time.OffsetDateTime generatedAt,
                java.time.OffsetDateTime expiresAt,
                String tasteFingerprint,
                String followFingerprint,
                java.util.List<CacheRecommendationItem> items
        ) {
        }
    }
}
