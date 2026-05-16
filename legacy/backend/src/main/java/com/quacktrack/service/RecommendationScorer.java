package com.quacktrack.service;

import java.time.Duration;
import java.time.OffsetDateTime;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import org.springframework.stereotype.Component;

@Component
public class RecommendationScorer {

    public Map<String, Double> buildGenreWeights(List<TasteItem> items) {
        Map<String, Double> weights = new LinkedHashMap<>();
        for (TasteItem item : items) {
            double signal = scoreSignal(item.score()) + statusSignal(item.status()) + (item.favorite() ? 4.0 : 0.0);
            for (String genre : item.genres()) {
                if (genre == null || genre.isBlank()) {
                    continue;
                }
                weights.merge(genre, signal, Double::sum);
            }
        }
        weights.replaceAll((genre, value) -> Math.max(0.0, value));
        return weights;
    }

    public double affinity(List<String> genreNames, Map<String, Double> weights) {
        return genreNames.stream()
                .mapToDouble(genre -> weights.getOrDefault(genre, 0.0))
                .sum();
    }

    public Optional<String> strongestGenre(List<String> genreNames, Map<String, Double> weights) {
        return genreNames.stream()
                .filter(genre -> weights.getOrDefault(genre, 0.0) > 0.0)
                .max(Comparator.comparingDouble(genre -> weights.getOrDefault(genre, 0.0)));
    }

    public double personalScore(List<String> genreNames, Double rating10, Integer voteCount, Map<String, Double> weights) {
        double genreAffinity = affinity(genreNames, weights);
        double ratingQuality = rating10 == null ? 0.0 : rating10;
        double voteConfidence = voteCount == null || voteCount <= 0 ? 0.0 : Math.log10(voteCount + 1.0);
        return genreAffinity * 100.0 + ratingQuality * 12.0 + voteConfidence * 6.0;
    }

    public double socialScore(
            List<String> genreNames,
            Map<String, Double> weights,
            int sourceCount,
            Double averageScore,
            boolean favorite,
            OffsetDateTime lastInteractedAt,
            OffsetDateTime now
    ) {
        double genreAffinity = affinity(genreNames, weights);
        double followerSupport = Math.min(Math.max(sourceCount, 0), 3) * 10.0;
        double scoreBoost = averageScore == null ? 0.0 : averageScore * 2.0;
        double favoriteBoost = favorite ? 8.0 : 0.0;
        double recencyBoost = recencyBoost(lastInteractedAt, now);
        return genreAffinity * 90.0 + followerSupport + scoreBoost + favoriteBoost + recencyBoost;
    }

    private double scoreSignal(Double score) {
        if (score == null) {
            return 0.0;
        }
        if (score >= 9.0) {
            return 4.0;
        }
        if (score >= 7.0) {
            return 2.5;
        }
        if (score >= 6.0) {
            return 1.0;
        }
        if (score <= 4.0) {
            return -3.0;
        }
        if (score <= 5.5) {
            return -1.0;
        }
        return 0.0;
    }

    private double statusSignal(String status) {
        if ("completed".equals(status)) {
            return 1.5;
        }
        if ("watching".equals(status)) {
            return 1.0;
        }
        if ("planning".equals(status)) {
            return 0.5;
        }
        if ("dropped".equals(status)) {
            return -2.0;
        }
        return 0.0;
    }

    private double recencyBoost(OffsetDateTime lastInteractedAt, OffsetDateTime now) {
        if (lastInteractedAt == null || now == null || lastInteractedAt.isAfter(now)) {
            return 0.0;
        }
        long days = Duration.between(lastInteractedAt, now).toDays();
        if (days <= 14) {
            return 8.0;
        }
        if (days <= 45) {
            return 4.0;
        }
        if (days <= 90) {
            return 2.0;
        }
        return 0.0;
    }
}
