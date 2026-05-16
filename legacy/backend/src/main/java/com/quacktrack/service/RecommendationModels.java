package com.quacktrack.service;

import com.quacktrack.dto.response.RecommendationItemResponse;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;

record TasteItem(List<String> genres, String status, Double score, boolean favorite) {
}

record MediaKey(String mediaType, long tmdbId) {
}

record CandidateItem(
        String mediaType,
        long tmdbId,
        String title,
        Integer releaseYear,
        String posterPath,
        String backdropPath,
        List<String> genreNames,
        Double rating10,
        Integer communityScore100,
        Integer voteCount
) {
    MediaKey key() {
        return new MediaKey(mediaType, tmdbId);
    }
}

record SocialSource(UUID userId, String username) {
}

record SocialCandidate(
        CandidateItem item,
        List<SocialSource> sources,
        Double averageScore,
        boolean anyFavorite,
        OffsetDateTime lastInteractedAt
) {
    int sourceCount() {
        return sources.size();
    }
}

record CachedRecommendationRun(
        OffsetDateTime generatedAt,
        OffsetDateTime expiresAt,
        String tasteFingerprint,
        String followFingerprint
) {
}

record CacheRecommendationItem(
        String section,
        int rank,
        RecommendationItemResponse response,
        double score,
        Map<String, Object> metadata
) {
}

record UserTasteProfile(
        Map<String, Double> genreWeights,
        Set<MediaKey> negativeMediaKeys,
        Set<String> suppressedGenres,
        List<MediaKey> likedMediaKeys,
        double maxGenreWeight
) {
}

record CollaborativeCandidate(
        CandidateItem item,
        double similarityScore,
        int coUserCount
) {
}

record RecommendationEventSignal(
        String eventType,
        MediaKey key,
        String section,
        Integer rank,
        String reasonCode,
        OffsetDateTime createdAt
) {
}

record HybridRecommendationCandidate(
        CandidateItem item,
        Set<String> sourceTypes,
        double collaborativeScore,
        double socialScore,
        double freshnessScore,
        double explorationScore,
        boolean exploration,
        String reason,
        String reasonCode,
        int sourceCount
) {
}

record RankedRecommendationCandidate(
        HybridRecommendationCandidate candidate,
        double score
) {
}
