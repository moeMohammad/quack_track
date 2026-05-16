package com.quacktrack.service;

import com.quacktrack.dto.response.RecommendationItemResponse;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;

interface RecommendationStore {

    Optional<CachedRecommendationRun> findRun(UUID userId);

    List<RecommendationItemResponse> findItems(UUID userId, String section);

    List<TasteItem> loadTasteItems(UUID userId);

    Set<MediaKey> loadViewerLibraryKeys(UUID userId);

    List<SocialCandidate> loadSocialCandidates(UUID userId);

    List<CandidateItem> loadLocalCatalogCandidates(Set<MediaKey> excluded, int limit);

    List<CollaborativeCandidate> loadCollaborativeCandidates(
            List<MediaKey> seedKeys,
            Set<MediaKey> excluded,
            int limit
    );

    List<RecommendationEventSignal> loadRecentRecommendationEvents(UUID userId, OffsetDateTime since);

    double globalAverageRating();

    boolean duplicateRecommendationEventExists(UUID userId, RecommendationFeedbackEvent event);

    void saveRecommendationEvent(UUID userId, RecommendationFeedbackEvent event);

    String tasteFingerprint(UUID userId);

    String followFingerprint(UUID userId);

    void replaceCache(
            UUID userId,
            OffsetDateTime generatedAt,
            OffsetDateTime expiresAt,
            String tasteFingerprint,
            String followFingerprint,
            List<CacheRecommendationItem> items
    );
}
