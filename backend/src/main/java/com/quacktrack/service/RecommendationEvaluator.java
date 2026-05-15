package com.quacktrack.service;

import java.util.HashSet;
import java.util.List;
import java.util.Set;
import org.springframework.stereotype.Component;

@Component
class RecommendationEvaluator {

    RecommendationEvaluationResult evaluateAtTen(
            List<MediaKey> rankedRecommendations,
            Set<MediaKey> hiddenPositiveKeys,
            List<String> rankedPrimaryGenres
    ) {
        List<MediaKey> topTen = rankedRecommendations.stream().limit(10).toList();
        if (hiddenPositiveKeys.isEmpty()) {
            return new RecommendationEvaluationResult(0.0, 0.0, 0.0, new HashSet<>(topTen).size(), uniqueGenreCount(rankedPrimaryGenres));
        }
        int hits = 0;
        double dcg = 0.0;
        for (int i = 0; i < topTen.size(); i++) {
            if (hiddenPositiveKeys.contains(topTen.get(i))) {
                hits++;
                dcg += 1.0 / log2(i + 2.0);
            }
        }
        int idealHits = Math.min(hiddenPositiveKeys.size(), 10);
        double idcg = 0.0;
        for (int i = 0; i < idealHits; i++) {
            idcg += 1.0 / log2(i + 2.0);
        }
        return new RecommendationEvaluationResult(
                hits / (double) hiddenPositiveKeys.size(),
                hits > 0 ? 1.0 : 0.0,
                idcg == 0.0 ? 0.0 : dcg / idcg,
                new HashSet<>(topTen).size(),
                uniqueGenreCount(rankedPrimaryGenres)
        );
    }

    private int uniqueGenreCount(List<String> rankedPrimaryGenres) {
        return new HashSet<>(rankedPrimaryGenres.stream().limit(10).toList()).size();
    }

    private double log2(double value) {
        return Math.log(value) / Math.log(2.0);
    }
}

record RecommendationEvaluationResult(
        double recallAt10,
        double hitRateAt10,
        double ndcgAt10,
        int coverage,
        int genreDiversity
) {
}
