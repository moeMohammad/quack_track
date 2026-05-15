package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;

import java.util.List;
import java.util.Set;
import org.junit.jupiter.api.Test;

class RecommendationEvaluatorTest {

    private final RecommendationEvaluator evaluator = new RecommendationEvaluator();

    @Test
    void computesRankingAndCoverageMetricsAtTen() {
        RecommendationEvaluationResult result = evaluator.evaluateAtTen(
                List.of(
                        key("movie", 1),
                        key("movie", 2),
                        key("tv", 3),
                        key("movie", 4)
                ),
                Set.of(key("movie", 2), key("movie", 4), key("tv", 9)),
                List.of("Drama", "Drama", "Mystery", "Comedy")
        );

        assertEquals(2.0 / 3.0, result.recallAt10(), 0.0001);
        assertEquals(1.0, result.hitRateAt10(), 0.0001);
        assertEquals(4, result.coverage());
        assertEquals(3, result.genreDiversity());
    }

    private static MediaKey key(String mediaType, long tmdbId) {
        return new MediaKey(mediaType, tmdbId);
    }
}
