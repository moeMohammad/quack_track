package com.quacktrack.service;

import com.quacktrack.dto.response.RecommendationItemResponse;
import java.time.OffsetDateTime;
import java.time.temporal.ChronoUnit;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import org.springframework.stereotype.Component;

@Component
class HybridRecommendationEngine {

    private static final int MAX_SECTION_ITEMS = 10;
    private static final int LOCAL_LIMIT = 80;
    private static final int COLLABORATIVE_LIMIT = 80;
    private static final int TMDB_FALLBACK_MIN_POOL = 18;
    private static final List<String> MEDIA_TYPES = List.of("movie", "tv");

    private final RecommendationStore store;
    private final RecommendationCandidateProvider candidateProvider;
    private final RecommendationScorer scorer;
    private final RecommendationSignalBuilder signalBuilder;
    private final RecommendationRanker ranker;
    private final RecommendationDiversityReranker reranker;

    HybridRecommendationEngine(
            RecommendationStore store,
            RecommendationCandidateProvider candidateProvider,
            RecommendationScorer scorer,
            RecommendationSignalBuilder signalBuilder,
            RecommendationRanker ranker,
            RecommendationDiversityReranker reranker
    ) {
        this.store = store;
        this.candidateProvider = candidateProvider;
        this.scorer = scorer;
        this.signalBuilder = signalBuilder;
        this.ranker = ranker;
        this.reranker = reranker;
    }

    GeneratedRecommendationSections generate(UUID userId, OffsetDateTime now) {
        Set<MediaKey> viewerLibrary = store.loadViewerLibraryKeys(userId);
        UserTasteProfile profile = signalBuilder.build(userId, viewerLibrary, now);
        if (profile.genreWeights().values().stream().noneMatch(value -> value > 0.0)) {
            return new GeneratedRecommendationSections(List.of(), List.of());
        }

        Set<MediaKey> excluded = new LinkedHashSet<>(viewerLibrary);
        excluded.addAll(profile.negativeMediaKeys());
        Map<MediaKey, HybridRecommendationCandidate> personalPool = new LinkedHashMap<>();
        addLocalCandidates(personalPool, store.loadLocalCatalogCandidates(excluded, LOCAL_LIMIT), profile);
        addCollaborativeCandidates(personalPool, store.loadCollaborativeCandidates(profile.likedMediaKeys(), excluded, COLLABORATIVE_LIMIT), profile);
        if (personalPool.size() < TMDB_FALLBACK_MIN_POOL) {
            addTmdbFallbackCandidates(personalPool, profile, excluded);
        }
        List<CacheRecommendationItem> personal = rankAndCache("personal", personalPool.values(), profile);
        List<CacheRecommendationItem> social = buildSocialRecommendations(userId, profile, viewerLibrary, now);
        return new GeneratedRecommendationSections(personal, social);
    }

    private void addLocalCandidates(
            Map<MediaKey, HybridRecommendationCandidate> pool,
            List<CandidateItem> candidates,
            UserTasteProfile profile
    ) {
        for (CandidateItem item : candidates) {
            String strongestGenre = scorer.strongestGenre(item.genreNames(), profile.genreWeights()).orElse("your taste");
            putBest(pool, new HybridRecommendationCandidate(
                    item,
                    Set.of("content"),
                    0.0,
                    0.0,
                    freshnessScore(item.releaseYear()),
                    0.0,
                    false,
                    "Because you like " + strongestGenre,
                    "because_genre",
                    0
            ), profile);
        }
    }

    private void addCollaborativeCandidates(
            Map<MediaKey, HybridRecommendationCandidate> pool,
            List<CollaborativeCandidate> candidates,
            UserTasteProfile profile
    ) {
        for (CollaborativeCandidate candidate : candidates) {
            putBest(pool, new HybridRecommendationCandidate(
                    candidate.item(),
                    Set.of("collaborative"),
                    Math.max(candidate.similarityScore(), coUserBoost(candidate.coUserCount())),
                    0.0,
                    freshnessScore(candidate.item().releaseYear()),
                    0.0,
                    false,
                    "Because similar viewers liked it",
                    "because_similar_users",
                    candidate.coUserCount()
            ), profile);
        }
    }

    private void addTmdbFallbackCandidates(
            Map<MediaKey, HybridRecommendationCandidate> pool,
            UserTasteProfile profile,
            Set<MediaKey> excluded
    ) {
        List<String> topGenres = profile.genreWeights().entrySet().stream()
                .filter(entry -> entry.getValue() > 0.0)
                .sorted(Map.Entry.<String, Double>comparingByValue().reversed())
                .limit(3)
                .map(Map.Entry::getKey)
                .toList();
        for (String genre : topGenres) {
            for (String mediaType : MEDIA_TYPES) {
                for (CandidateItem candidate : candidateProvider.discover(mediaType, genre)) {
                    if (excluded.contains(candidate.key())) {
                        continue;
                    }
                    putBest(pool, new HybridRecommendationCandidate(
                            candidate,
                            Set.of("tmdb"),
                            0.0,
                            0.0,
                            freshnessScore(candidate.releaseYear()),
                            pool.size() % 6 == 0 ? 1.0 : 0.0,
                            pool.size() % 6 == 0,
                            "Because you like " + scorer.strongestGenre(candidate.genreNames(), profile.genreWeights()).orElse(genre),
                            pool.size() % 6 == 0 ? "because_explore" : "because_quality_fallback",
                            0
                    ), profile);
                }
            }
        }
    }

    private List<CacheRecommendationItem> buildSocialRecommendations(
            UUID userId,
            UserTasteProfile profile,
            Set<MediaKey> viewerLibrary,
            OffsetDateTime now
    ) {
        Map<MediaKey, HybridRecommendationCandidate> socialPool = new LinkedHashMap<>();
        for (SocialCandidate candidate : store.loadSocialCandidates(userId)) {
            if (viewerLibrary.contains(candidate.item().key())) {
                continue;
            }
            double rawSocialScore = scorer.socialScore(
                    candidate.item().genreNames(),
                    profile.genreWeights(),
                    candidate.sourceCount(),
                    candidate.averageScore(),
                    candidate.anyFavorite(),
                    candidate.lastInteractedAt(),
                    now
            );
            putBest(socialPool, new HybridRecommendationCandidate(
                    candidate.item(),
                    Set.of("social"),
                    0.0,
                    Math.min(1.0, rawSocialScore / 600.0),
                    recencyScore(candidate.lastInteractedAt(), now),
                    0.0,
                    false,
                    socialReason(candidate),
                    "because_followed_users",
                    candidate.sourceCount()
            ), profile);
        }
        return rankAndCache("followed_watched", socialPool.values(), profile);
    }

    private List<CacheRecommendationItem> rankAndCache(
            String section,
            Iterable<HybridRecommendationCandidate> candidates,
            UserTasteProfile profile
    ) {
        double globalMean = store.globalAverageRating();
        List<RankedRecommendationCandidate> ranked = new ArrayList<>();
        for (HybridRecommendationCandidate candidate : candidates) {
            if (!ranker.isExcluded(candidate, profile)) {
                ranked.add(new RankedRecommendationCandidate(candidate, ranker.score(candidate, profile, globalMean)));
            }
        }
        List<RankedRecommendationCandidate> reranked = reranker.rerank(ranked, MAX_SECTION_ITEMS);
        List<CacheRecommendationItem> items = new ArrayList<>();
        for (int i = 0; i < reranked.size(); i++) {
            RankedRecommendationCandidate rankedCandidate = reranked.get(i);
            items.add(toCacheItem(section, i + 1, rankedCandidate.candidate(), rankedCandidate.score()));
        }
        return items;
    }

    private void putBest(
            Map<MediaKey, HybridRecommendationCandidate> pool,
            HybridRecommendationCandidate candidate,
            UserTasteProfile profile
    ) {
        if (ranker.isExcluded(candidate, profile)) {
            return;
        }
        pool.merge(candidate.item().key(), candidate, this::merge);
    }

    private HybridRecommendationCandidate merge(HybridRecommendationCandidate left, HybridRecommendationCandidate right) {
        Set<String> sourceTypes = new LinkedHashSet<>(left.sourceTypes());
        sourceTypes.addAll(right.sourceTypes());
        HybridRecommendationCandidate betterReason = left.collaborativeScore() + left.socialScore() >= right.collaborativeScore() + right.socialScore()
                ? left
                : right;
        return new HybridRecommendationCandidate(
                left.item(),
                Set.copyOf(sourceTypes),
                Math.max(left.collaborativeScore(), right.collaborativeScore()),
                Math.max(left.socialScore(), right.socialScore()),
                Math.max(left.freshnessScore(), right.freshnessScore()),
                Math.max(left.explorationScore(), right.explorationScore()),
                left.exploration() || right.exploration(),
                betterReason.reason(),
                betterReason.reasonCode(),
                Math.max(left.sourceCount(), right.sourceCount())
        );
    }

    private CacheRecommendationItem toCacheItem(String section, int rank, HybridRecommendationCandidate candidate, double score) {
        RecommendationItemResponse response = new RecommendationItemResponse(
                Math.toIntExact(candidate.item().tmdbId()),
                candidate.item().mediaType(),
                candidate.item().title(),
                candidate.item().releaseYear(),
                candidate.item().posterPath(),
                candidate.item().backdropPath(),
                candidate.item().genreNames(),
                candidate.item().rating10(),
                candidate.item().communityScore100(),
                candidate.item().voteCount(),
                candidate.reason(),
                candidate.sourceCount(),
                candidate.reasonCode(),
                candidate.sourceTypes().stream().sorted(Comparator.naturalOrder()).toList(),
                candidate.exploration()
        );
        return new CacheRecommendationItem(section, rank, response, score, Map.of(
                "reasonCode", candidate.reasonCode(),
                "sourceTypes", response.sourceTypes(),
                "exploration", candidate.exploration()
        ));
    }

    private double coUserBoost(int coUserCount) {
        if (coUserCount >= 10) {
            return 0.9;
        }
        if (coUserCount >= 5) {
            return 0.75;
        }
        if (coUserCount >= 3) {
            return 0.6;
        }
        return 0.0;
    }

    private double freshnessScore(Integer releaseYear) {
        if (releaseYear == null) {
            return 0.0;
        }
        int currentYear = OffsetDateTime.now().getYear();
        if (releaseYear >= currentYear) {
            return 1.0;
        }
        if (releaseYear >= currentYear - 2) {
            return 0.7;
        }
        if (releaseYear >= currentYear - 5) {
            return 0.4;
        }
        return 0.0;
    }

    private double recencyScore(OffsetDateTime lastInteractedAt, OffsetDateTime now) {
        if (lastInteractedAt == null || lastInteractedAt.isAfter(now)) {
            return 0.0;
        }
        long days = ChronoUnit.DAYS.between(lastInteractedAt, now);
        if (days <= 14) {
            return 1.0;
        }
        if (days <= 45) {
            return 0.7;
        }
        if (days <= 90) {
            return 0.4;
        }
        return 0.0;
    }

    private String socialReason(SocialCandidate candidate) {
        if (candidate.sourceCount() == 1 && !candidate.sources().isEmpty()) {
            return "Watched by " + candidate.sources().getFirst().username();
        }
        return "Watched by " + candidate.sourceCount() + " people you follow";
    }
}
