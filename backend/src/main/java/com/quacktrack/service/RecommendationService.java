package com.quacktrack.service;

import com.quacktrack.dto.response.BrowseRecommendationsResponse;
import com.quacktrack.dto.response.RecommendationItemResponse;
import java.time.Clock;
import java.time.Duration;
import java.time.OffsetDateTime;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.stereotype.Service;

@Service
public class RecommendationService {

    private static final Duration CACHE_TTL = Duration.ofHours(12);
    private static final int MAX_GENRES = 4;
    private static final int MAX_SECTION_ITEMS = 10;
    private static final List<String> MEDIA_TYPES = List.of("movie", "tv");

    private final RecommendationStore store;
    private final RecommendationCandidateProvider candidateProvider;
    private final RecommendationScorer scorer;
    private final Clock clock;

    @Autowired
    public RecommendationService(
            RecommendationStore store,
            RecommendationCandidateProvider candidateProvider,
            RecommendationScorer scorer
    ) {
        this(store, candidateProvider, scorer, Clock.systemUTC());
    }

    RecommendationService(
            RecommendationStore store,
            RecommendationCandidateProvider candidateProvider,
            RecommendationScorer scorer,
            Clock clock
    ) {
        this.store = store;
        this.candidateProvider = candidateProvider;
        this.scorer = scorer;
        this.clock = clock;
    }

    public BrowseRecommendationsResponse browseRecommendations(UUID userId) {
        OffsetDateTime now = OffsetDateTime.now(clock);
        String tasteFingerprint = store.tasteFingerprint(userId);
        String followFingerprint = store.followFingerprint(userId);
        Optional<CachedRecommendationRun> run = store.findRun(userId);
        if (run.filter(existing -> isFresh(existing, now, tasteFingerprint, followFingerprint)).isPresent()) {
            CachedRecommendationRun existing = run.get();
            return new BrowseRecommendationsResponse(
                    existing.generatedAt(),
                    store.findItems(userId, "personal"),
                    store.findItems(userId, "followed_watched")
            );
        }

        List<TasteItem> tasteItems = store.loadTasteItems(userId);
        Map<String, Double> weights = scorer.buildGenreWeights(tasteItems);
        if (weights.values().stream().noneMatch(value -> value > 0.0)) {
            store.replaceCache(userId, now, now.plus(CACHE_TTL), tasteFingerprint, followFingerprint, List.of());
            return new BrowseRecommendationsResponse(now, List.of(), List.of());
        }

        Set<MediaKey> viewerLibrary = store.loadViewerLibraryKeys(userId);
        List<CacheRecommendationItem> personal = buildPersonalRecommendations(weights, viewerLibrary);
        List<CacheRecommendationItem> social = buildSocialRecommendations(userId, weights, viewerLibrary);
        List<CacheRecommendationItem> allItems = new ArrayList<>(personal.size() + social.size());
        allItems.addAll(personal);
        allItems.addAll(social);

        store.replaceCache(userId, now, now.plus(CACHE_TTL), tasteFingerprint, followFingerprint, allItems);
        return new BrowseRecommendationsResponse(
                now,
                personal.stream().map(CacheRecommendationItem::response).toList(),
                social.stream().map(CacheRecommendationItem::response).toList()
        );
    }

    private boolean isFresh(
            CachedRecommendationRun run,
            OffsetDateTime now,
            String tasteFingerprint,
            String followFingerprint
    ) {
        return !now.isAfter(run.expiresAt())
                && tasteFingerprint.equals(run.tasteFingerprint())
                && followFingerprint.equals(run.followFingerprint());
    }

    private List<CacheRecommendationItem> buildPersonalRecommendations(Map<String, Double> weights, Set<MediaKey> viewerLibrary) {
        List<String> topGenres = weights.entrySet().stream()
                .filter(entry -> entry.getValue() > 0.0)
                .sorted(Map.Entry.<String, Double>comparingByValue().reversed())
                .limit(MAX_GENRES)
                .map(Map.Entry::getKey)
                .toList();
        Map<MediaKey, ScoredCandidate> bestByMedia = new LinkedHashMap<>();

        for (String genre : topGenres) {
            for (String mediaType : MEDIA_TYPES) {
                for (CandidateItem candidate : candidateProvider.discover(mediaType, genre)) {
                    if (viewerLibrary.contains(candidate.key())) {
                        continue;
                    }
                    double affinity = scorer.affinity(candidate.genreNames(), weights);
                    if (affinity <= 0.0) {
                        continue;
                    }
                    String reasonGenre = scorer.strongestGenre(candidate.genreNames(), weights).orElse(genre);
                    double score = scorer.personalScore(candidate.genreNames(), candidate.rating10(), candidate.voteCount(), weights);
                    ScoredCandidate scored = new ScoredCandidate(candidate, score, "Because you like " + reasonGenre, 0);
                    bestByMedia.merge(candidate.key(), scored, (left, right) -> left.score() >= right.score() ? left : right);
                }
            }
        }

        return bestByMedia.values().stream()
                .sorted(Comparator.comparingDouble(ScoredCandidate::score).reversed())
                .limit(MAX_SECTION_ITEMS)
                .collect(java.util.stream.Collectors.collectingAndThen(
                        java.util.stream.Collectors.toList(),
                        scored -> ranked("personal", scored)
                ));
    }

    private List<CacheRecommendationItem> buildSocialRecommendations(
            UUID userId,
            Map<String, Double> weights,
            Set<MediaKey> viewerLibrary
    ) {
        return store.loadSocialCandidates(userId).stream()
                .filter(candidate -> !viewerLibrary.contains(candidate.item().key()))
                .filter(candidate -> scorer.affinity(candidate.item().genreNames(), weights) > 0.0)
                .map(candidate -> new ScoredCandidate(
                        candidate.item(),
                        scorer.socialScore(
                                candidate.item().genreNames(),
                                weights,
                                candidate.sourceCount(),
                                candidate.averageScore(),
                                candidate.anyFavorite(),
                                candidate.lastInteractedAt(),
                                OffsetDateTime.now(clock)
                        ),
                        socialReason(candidate),
                        candidate.sourceCount()
                ))
                .sorted(Comparator.comparingDouble(ScoredCandidate::score).reversed())
                .limit(MAX_SECTION_ITEMS)
                .collect(java.util.stream.Collectors.collectingAndThen(
                        java.util.stream.Collectors.toList(),
                        scored -> ranked("followed_watched", scored)
                ));
    }

    private List<CacheRecommendationItem> ranked(String section, List<ScoredCandidate> scored) {
        List<CacheRecommendationItem> items = new ArrayList<>();
        for (int i = 0; i < scored.size(); i++) {
            items.add(toCacheItem(section, i + 1, scored.get(i)));
        }
        return items;
    }

    private CacheRecommendationItem toCacheItem(String section, int rank, ScoredCandidate scored) {
        RecommendationItemResponse response = new RecommendationItemResponse(
                Math.toIntExact(scored.item().tmdbId()),
                scored.item().mediaType(),
                scored.item().title(),
                scored.item().releaseYear(),
                scored.item().posterPath(),
                scored.item().backdropPath(),
                scored.item().genreNames(),
                scored.item().rating10(),
                scored.item().communityScore100(),
                scored.item().voteCount(),
                scored.reason(),
                scored.sourceCount()
        );
        return new CacheRecommendationItem(section, rank, response, scored.score(), Map.of());
    }

    private String socialReason(SocialCandidate candidate) {
        if (candidate.sourceCount() == 1 && !candidate.sources().isEmpty()) {
            return "Watched by " + candidate.sources().getFirst().username();
        }
        return "Watched by " + candidate.sourceCount() + " people you follow";
    }

    private record ScoredCandidate(CandidateItem item, double score, String reason, int sourceCount) {
    }
}
