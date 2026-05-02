package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.time.OffsetDateTime;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;

class RecommendationScorerTest {

    private final RecommendationScorer scorer = new RecommendationScorer();

    @Test
    void buildsGenreWeightsFromPositiveAndNegativeLibrarySignals() {
        Map<String, Double> weights = scorer.buildGenreWeights(List.of(
                new TasteItem(List.of("Drama", "Mystery"), "completed", 9.0, true),
                new TasteItem(List.of("Horror"), "dropped", 4.0, false),
                new TasteItem(List.of("Comedy"), "planning", null, false)
        ));

        assertEquals(9.5, weights.get("Drama"));
        assertEquals(9.5, weights.get("Mystery"));
        assertEquals(0.5, weights.get("Comedy"));
        assertEquals(0.0, weights.get("Horror"));
    }

    @Test
    void ranksPersonalCandidatesByTasteMatchBeforePopularityNoise() {
        Map<String, Double> weights = Map.of("Drama", 8.0, "Action", 1.0);

        double dramaScore = scorer.personalScore(List.of("Drama"), 7.0, 100, weights);
        double actionScore = scorer.personalScore(List.of("Action"), 9.5, 10_000, weights);

        assertTrue(dramaScore > actionScore);
    }

    @Test
    void socialScoreUsesAffinityAndFollowedUserSupport() {
        Map<String, Double> weights = Map.of("Mystery", 5.0);
        OffsetDateTime now = OffsetDateTime.parse("2026-05-02T12:00:00Z");

        double oneFollower = scorer.socialScore(
                List.of("Mystery"),
                weights,
                1,
                8.0,
                false,
                now.minusDays(60),
                now
        );
        double threeFollowers = scorer.socialScore(
                List.of("Mystery"),
                weights,
                3,
                8.0,
                false,
                now.minusDays(60),
                now
        );

        assertTrue(threeFollowers > oneFollower);
    }
}
