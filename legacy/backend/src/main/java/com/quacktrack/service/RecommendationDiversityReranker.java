package com.quacktrack.service;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.springframework.stereotype.Component;

@Component
class RecommendationDiversityReranker {

    private static final int TOP_TEN_PRIMARY_GENRE_LIMIT = 3;
    private static final int TOP_TEN_MEDIA_TYPE_LIMIT = 7;
    private static final int TOP_TEN_SOURCE_TYPE_LIMIT = 6;
    private static final double EXPLORE_WITHIN_RATIO = 0.85;

    List<RankedRecommendationCandidate> rerank(List<RankedRecommendationCandidate> candidates, int limit) {
        if (limit <= 0 || candidates.isEmpty()) {
            return List.of();
        }
        List<RankedRecommendationCandidate> sorted = candidates.stream()
                .sorted(Comparator.comparingDouble(RankedRecommendationCandidate::score).reversed())
                .toList();
        boolean mixedMediaTypes = sorted.stream()
                .map(candidate -> candidate.candidate().item().mediaType())
                .distinct()
                .count() > 1;
        List<RankedRecommendationCandidate> selected = new ArrayList<>();
        Map<String, Integer> genreCounts = new HashMap<>();
        Map<String, Integer> mediaTypeCounts = new HashMap<>();
        Map<String, Integer> sourceCounts = new HashMap<>();
        Set<MediaKey> selectedKeys = new LinkedHashSet<>();

        for (RankedRecommendationCandidate candidate : sorted) {
            if (selected.size() >= limit) {
                break;
            }
            if (!fits(candidate, selected.size(), genreCounts, mediaTypeCounts, sourceCounts, mixedMediaTypes)) {
                continue;
            }
            add(candidate, selected, selectedKeys, genreCounts, mediaTypeCounts, sourceCounts);
        }

        for (RankedRecommendationCandidate candidate : sorted) {
            if (selected.size() >= limit) {
                break;
            }
            if (!selectedKeys.contains(candidate.candidate().item().key()) && fitsPrimaryGenre(candidate, selected.size(), genreCounts)) {
                add(candidate, selected, selectedKeys, genreCounts, mediaTypeCounts, sourceCounts);
            }
        }

        for (RankedRecommendationCandidate candidate : sorted) {
            if (selected.size() >= limit) {
                break;
            }
            if (!selectedKeys.contains(candidate.candidate().item().key())) {
                add(candidate, selected, selectedKeys, genreCounts, mediaTypeCounts, sourceCounts);
            }
        }

        ensureExploreCandidate(sorted, selected, selectedKeys, limit);
        return selected.size() > limit ? selected.subList(0, limit) : List.copyOf(selected);
    }

    private boolean fits(
            RankedRecommendationCandidate candidate,
            int selectedSize,
            Map<String, Integer> genreCounts,
            Map<String, Integer> mediaTypeCounts,
            Map<String, Integer> sourceCounts,
            boolean mixedMediaTypes
    ) {
        boolean topTen = selectedSize < 10;
        if (!topTen) {
            return true;
        }
        String primaryGenre = primaryGenre(candidate);
        if (primaryGenre != null && genreCounts.getOrDefault(primaryGenre, 0) >= TOP_TEN_PRIMARY_GENRE_LIMIT) {
            return false;
        }
        String mediaType = candidate.candidate().item().mediaType();
        if (mixedMediaTypes && mediaTypeCounts.getOrDefault(mediaType, 0) >= TOP_TEN_MEDIA_TYPE_LIMIT) {
            return false;
        }
        for (String sourceType : candidate.candidate().sourceTypes()) {
            if (sourceCounts.getOrDefault(sourceType, 0) >= TOP_TEN_SOURCE_TYPE_LIMIT) {
                return false;
            }
        }
        return true;
    }

    private boolean fitsPrimaryGenre(
            RankedRecommendationCandidate candidate,
            int selectedSize,
            Map<String, Integer> genreCounts
    ) {
        if (selectedSize >= 10) {
            return true;
        }
        String primaryGenre = primaryGenre(candidate);
        return primaryGenre == null || genreCounts.getOrDefault(primaryGenre, 0) < TOP_TEN_PRIMARY_GENRE_LIMIT;
    }

    private void ensureExploreCandidate(
            List<RankedRecommendationCandidate> sorted,
            List<RankedRecommendationCandidate> selected,
            Set<MediaKey> selectedKeys,
            int limit
    ) {
        if (limit < 1 || selected.stream().anyMatch(candidate -> candidate.candidate().exploration())) {
            return;
        }
        RankedRecommendationCandidate threshold = selected.size() >= Math.min(10, limit)
                ? selected.get(Math.min(10, limit) - 1)
                : selected.getLast();
        sorted.stream()
                .filter(candidate -> candidate.candidate().exploration())
                .filter(candidate -> candidate.score() >= threshold.score() * EXPLORE_WITHIN_RATIO)
                .filter(candidate -> !selectedKeys.contains(candidate.candidate().item().key()))
                .findFirst()
                .ifPresent(explore -> {
                    if (selected.size() < limit) {
                        selected.add(explore);
                    } else {
                        selected.set(limit - 1, explore);
                    }
                });
    }

    private void add(
            RankedRecommendationCandidate candidate,
            List<RankedRecommendationCandidate> selected,
            Set<MediaKey> selectedKeys,
            Map<String, Integer> genreCounts,
            Map<String, Integer> mediaTypeCounts,
            Map<String, Integer> sourceCounts
    ) {
        selected.add(candidate);
        selectedKeys.add(candidate.candidate().item().key());
        String primaryGenre = primaryGenre(candidate);
        if (primaryGenre != null) {
            genreCounts.merge(primaryGenre, 1, Integer::sum);
        }
        mediaTypeCounts.merge(candidate.candidate().item().mediaType(), 1, Integer::sum);
        candidate.candidate().sourceTypes().forEach(sourceType -> sourceCounts.merge(sourceType, 1, Integer::sum));
    }

    private String primaryGenre(RankedRecommendationCandidate candidate) {
        List<String> genres = candidate.candidate().item().genreNames();
        return genres.isEmpty() ? null : genres.getFirst();
    }
}
