package com.quacktrack.service;

import java.util.List;
import org.springframework.stereotype.Component;

@Component
class RecommendationRanker {

    private static final double BAYESIAN_M = 250.0;

    double score(HybridRecommendationCandidate candidate, UserTasteProfile profile, double globalMeanRating) {
        double taste = tasteScore(candidate.item().genreNames(), profile);
        double collaborative = clamp01(candidate.collaborativeScore());
        double quality = qualityScore(candidate.item().rating10(), candidate.item().voteCount(), globalMeanRating);
        double social = clamp01(candidate.socialScore());
        double freshness = clamp01(candidate.freshnessScore());
        double exploration = clamp01(candidate.explorationScore());
        double base = 100.0 * (
                0.38 * taste
                        + 0.27 * collaborative
                        + 0.17 * quality
                        + 0.10 * social
                        + 0.05 * freshness
                        + 0.03 * exploration
        );
        return base - lowConfidencePenalty(candidate.item().voteCount());
    }

    boolean isExcluded(HybridRecommendationCandidate candidate, UserTasteProfile profile) {
        if (profile.negativeMediaKeys().contains(candidate.item().key())) {
            return true;
        }
        List<String> genres = candidate.item().genreNames();
        return !genres.isEmpty() && genres.stream().allMatch(profile.suppressedGenres()::contains);
    }

    private double tasteScore(List<String> genres, UserTasteProfile profile) {
        if (genres == null || genres.isEmpty() || profile.maxGenreWeight() <= 0.0) {
            return 0.0;
        }
        double affinity = genres.stream()
                .mapToDouble(genre -> profile.genreWeights().getOrDefault(genre, 0.0))
                .sum();
        return clamp01(affinity / profile.maxGenreWeight());
    }

    private double qualityScore(Double rating10, Integer voteCount, double globalMeanRating) {
        if (rating10 == null || voteCount == null || voteCount <= 0) {
            return 0.0;
        }
        double weighted = ((voteCount / (voteCount + BAYESIAN_M)) * rating10)
                + ((BAYESIAN_M / (voteCount + BAYESIAN_M)) * globalMeanRating);
        return clamp01(weighted / 10.0);
    }

    private double lowConfidencePenalty(Integer voteCount) {
        if (voteCount == null || voteCount <= 0) {
            return 7.0;
        }
        if (voteCount < 25) {
            return 4.0;
        }
        if (voteCount < 75) {
            return 2.0;
        }
        return 0.0;
    }

    private double clamp01(double value) {
        return Math.max(0.0, Math.min(1.0, value));
    }
}
