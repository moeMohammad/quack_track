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
