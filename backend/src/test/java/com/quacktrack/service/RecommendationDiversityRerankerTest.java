package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import org.junit.jupiter.api.Test;

class RecommendationDiversityRerankerTest {

    private final RecommendationDiversityReranker reranker = new RecommendationDiversityReranker();

    @Test
    void limitsRepeatedPrimaryGenreInTheTopTen() {
        List<RankedRecommendationCandidate> candidates = new ArrayList<>();
        for (int i = 0; i < 8; i++) {
            candidates.add(ranked("movie", 100 + i, "Drama " + i, List.of("Drama"), Set.of("content"), 100 - i, false));
        }
        for (int i = 0; i < 8; i++) {
            candidates.add(ranked("tv", 200 + i, "Mystery " + i, List.of("Mystery"), Set.of("collaborative"), 80 - i, false));
        }
        for (int i = 0; i < 8; i++) {
            candidates.add(ranked("movie", 300 + i, "Comedy " + i, List.of("Comedy"), Set.of("content"), 70 - i, false));
        }
        for (int i = 0; i < 8; i++) {
            candidates.add(ranked("tv", 400 + i, "Action " + i, List.of("Action"), Set.of("content"), 60 - i, false));
        }

        List<RankedRecommendationCandidate> result = reranker.rerank(candidates, 10);

        long dramaCount = result.stream()
                .filter(candidate -> candidate.candidate().item().genreNames().contains("Drama"))
                .count();
        assertTrue(dramaCount <= 3, result.stream().map(candidate -> candidate.candidate().item().title()).toList().toString());
        assertEquals(10, result.size());
    }

    @Test
    void includesExploreCandidateWhenItIsCloseToTheTopTenScore() {
        List<RankedRecommendationCandidate> candidates = new ArrayList<>();
        for (int i = 0; i < 10; i++) {
            candidates.add(ranked("movie", 300 + i, "Safe " + i, List.of("Drama"), Set.of("content"), 100 - i, false));
        }
        candidates.add(ranked("tv", 500, "Explore", List.of("Comedy"), Set.of("content"), 86, true));

        List<RankedRecommendationCandidate> result = reranker.rerank(candidates, 10);

        assertTrue(result.stream().anyMatch(candidate -> candidate.candidate().exploration()));
    }

    private static RankedRecommendationCandidate ranked(
            String mediaType,
            long tmdbId,
            String title,
            List<String> genres,
            Set<String> sourceTypes,
            double score,
            boolean exploration
    ) {
        return new RankedRecommendationCandidate(new HybridRecommendationCandidate(
                new CandidateItem(mediaType, tmdbId, title, 2026, "/poster.jpg", "/backdrop.jpg", genres, 8.0, 80, 500),
                sourceTypes,
                0.0,
                0.0,
                0.0,
                exploration ? 1.0 : 0.0,
                exploration,
                exploration ? "Explore pick" : "Because it matches your taste",
                exploration ? "because_explore" : "because_genre",
                0
        ), score);
    }
}
