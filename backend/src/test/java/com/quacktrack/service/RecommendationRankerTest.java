package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertTrue;

import java.util.List;
import java.util.Map;
import java.util.Set;
import org.junit.jupiter.api.Test;

class RecommendationRankerTest {

    private final RecommendationRanker ranker = new RecommendationRanker();

    @Test
    void collaborativeCandidatesOutrankGenericPopularTitlesWhenSimilarityIsStrong() {
        UserTasteProfile profile = new UserTasteProfile(
                Map.of("Drama", 10.0),
                Set.of(),
                Set.of(),
                List.of(new MediaKey("movie", 10L)),
                10.0
        );
        HybridRecommendationCandidate similarUsers = candidate(
                "movie",
                201L,
                "Similar Users Pick",
                List.of("Drama"),
                7.4,
                260,
                Set.of("collaborative"),
                0.95,
                0.0,
                false
        );
        HybridRecommendationCandidate popularFallback = candidate(
                "movie",
                202L,
                "Generic Popular Pick",
                List.of("Drama"),
                9.2,
                20_000,
                Set.of("tmdb"),
                0.0,
                0.0,
                false
        );

        double collaborativeScore = ranker.score(similarUsers, profile, 7.0);
        double fallbackScore = ranker.score(popularFallback, profile, 7.0);

        assertTrue(collaborativeScore > fallbackScore);
    }

    @Test
    void negativeMediaSignalsSuppressCandidates() {
        UserTasteProfile profile = new UserTasteProfile(
                Map.of("Horror", 8.0),
                Set.of(new MediaKey("movie", 301L)),
                Set.of("Horror"),
                List.of(),
                8.0
        );

        assertTrue(ranker.isExcluded(candidate(
                "movie",
                301L,
                "Hidden Title",
                List.of("Horror"),
                8.0,
                500,
                Set.of("content"),
                0.0,
                0.0,
                false
        ), profile));
    }

    private static HybridRecommendationCandidate candidate(
            String mediaType,
            long tmdbId,
            String title,
            List<String> genres,
            Double rating10,
            Integer voteCount,
            Set<String> sourceTypes,
            double collaborativeScore,
            double socialScore,
            boolean exploration
    ) {
        return new HybridRecommendationCandidate(
                new CandidateItem(mediaType, tmdbId, title, 2026, "/poster.jpg", "/backdrop.jpg", genres, rating10, null, voteCount),
                sourceTypes,
                collaborativeScore,
                socialScore,
                0.0,
                exploration ? 1.0 : 0.0,
                exploration,
                exploration ? "Explore pick" : "Because it matches your taste",
                exploration ? "because_explore" : "because_similar_users",
                0
        );
    }
}
