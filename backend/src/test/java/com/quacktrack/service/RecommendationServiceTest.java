package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

import com.quacktrack.dto.response.RecommendationItemResponse;
import java.time.Clock;
import java.time.Instant;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.util.ArrayList;
import java.util.List;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.Test;

class RecommendationServiceTest {

    private static final Clock FIXED_CLOCK = Clock.fixed(Instant.parse("2026-05-02T12:00:00Z"), ZoneOffset.UTC);

    @Test
    void freshCacheIsReturnedWithoutDiscoveringCandidates() {
        UUID userId = UUID.randomUUID();
        FakeStore store = new FakeStore();
        OffsetDateTime now = OffsetDateTime.now(FIXED_CLOCK);
        store.tasteFingerprint = "taste:1";
        store.followFingerprint = "follow:1";
        store.run = Optional.of(new CachedRecommendationRun(now.minusHours(1), now.plusHours(1), "taste:1", "follow:1"));
        store.cachedItems = List.of(item("personal", "movie", 101, "Cached Drama", "Still relevant"));
        ThrowingCandidateProvider candidates = new ThrowingCandidateProvider();

        RecommendationService service = new RecommendationService(store, candidates, new RecommendationScorer(), FIXED_CLOCK);

        var response = service.browseRecommendations(userId);

        assertEquals("Cached Drama", response.recommendedForYou().getFirst().title());
        assertFalse(candidates.called);
        assertFalse(store.replaced);
    }

    @Test
    void freshCacheSuppressesRecentlyRejectedRecommendations() {
        UUID userId = UUID.randomUUID();
        FakeStore store = new FakeStore();
        OffsetDateTime now = OffsetDateTime.now(FIXED_CLOCK);
        store.tasteFingerprint = "taste:1";
        store.followFingerprint = "follow:1";
        store.run = Optional.of(new CachedRecommendationRun(now.minusHours(1), now.plusHours(1), "taste:1", "follow:1"));
        store.cachedItems = List.of(
                item("personal", "movie", 101, "Rejected Drama", "Still cached"),
                item("personal", "movie", 102, "Visible Drama", "Still relevant")
        );
        store.recommendationEvents = List.of(new RecommendationEventSignal(
                "not_interested",
                new MediaKey("movie", 101L),
                "personal",
                1,
                "because_genre",
                now.minusMinutes(5)
        ));
        ThrowingCandidateProvider candidates = new ThrowingCandidateProvider();

        RecommendationService service = new RecommendationService(store, candidates, new RecommendationScorer(), FIXED_CLOCK);

        var response = service.browseRecommendations(userId);

        assertEquals(List.of("Visible Drama"), response.recommendedForYou().stream().map(RecommendationItemResponse::title).toList());
        assertFalse(candidates.called);
        assertFalse(store.replaced);
    }

    @Test
    void expiredCacheRefreshesAndExcludesViewerLibraryTitles() {
        UUID userId = UUID.randomUUID();
        FakeStore store = new FakeStore();
        OffsetDateTime now = OffsetDateTime.now(FIXED_CLOCK);
        store.tasteFingerprint = "taste:2";
        store.followFingerprint = "follow:2";
        store.run = Optional.of(new CachedRecommendationRun(now.minusHours(14), now.minusHours(1), "taste:2", "follow:2"));
        store.tasteItems = List.of(new TasteItem(List.of("Drama"), "completed", 9.0, true));
        store.viewerLibrary = Set.of(new MediaKey("movie", 101L));
        FakeCandidateProvider candidates = new FakeCandidateProvider(List.of(
                candidate("movie", 101, "Already Watched", List.of("Drama"), 9.0, 900),
                candidate("movie", 102, "New Drama", List.of("Drama"), 8.2, 600)
        ));

        RecommendationService service = new RecommendationService(store, candidates, new RecommendationScorer(), FIXED_CLOCK);

        var response = service.browseRecommendations(userId);

        assertEquals(List.of("New Drama"), response.recommendedForYou().stream().map(RecommendationItemResponse::title).toList());
        assertTrue(candidates.called);
        assertTrue(store.replaced);
        assertEquals("Because you like Drama", store.writtenItems.getFirst().response().reason());
    }

    @Test
    void refreshedBaselineCacheSuppressesRecentlyRejectedRecommendations() {
        UUID userId = UUID.randomUUID();
        FakeStore store = new FakeStore();
        OffsetDateTime now = OffsetDateTime.now(FIXED_CLOCK);
        store.tasteFingerprint = "taste:2";
        store.followFingerprint = "follow:2";
        store.run = Optional.of(new CachedRecommendationRun(now.minusHours(14), now.minusHours(1), "taste:2", "follow:2"));
        store.tasteItems = List.of(new TasteItem(List.of("Drama"), "completed", 9.0, true));
        store.recommendationEvents = List.of(new RecommendationEventSignal(
                "not_interested",
                new MediaKey("movie", 101L),
                "personal",
                1,
                "because_genre",
                now.minusMinutes(5)
        ));
        FakeCandidateProvider candidates = new FakeCandidateProvider(List.of(
                candidate("movie", 101, "Rejected Drama", List.of("Drama"), 8.9, 900),
                candidate("movie", 102, "Visible Drama", List.of("Drama"), 8.2, 600)
        ));

        RecommendationService service = new RecommendationService(store, candidates, new RecommendationScorer(), FIXED_CLOCK);

        var response = service.browseRecommendations(userId);

        assertEquals(List.of("Visible Drama"), response.recommendedForYou().stream().map(RecommendationItemResponse::title).toList());
        assertEquals(List.of("Visible Drama"), store.writtenItems.stream().map(item -> item.response().title()).toList());
    }

    @Test
    void fingerprintChangeRefreshesAndBuildsFollowedWatchedRecommendations() {
        UUID userId = UUID.randomUUID();
        UUID friendId = UUID.randomUUID();
        FakeStore store = new FakeStore();
        OffsetDateTime now = OffsetDateTime.now(FIXED_CLOCK);
        store.tasteFingerprint = "taste:new";
        store.followFingerprint = "follow:new";
        store.run = Optional.of(new CachedRecommendationRun(now.minusHours(1), now.plusHours(1), "taste:old", "follow:old"));
        store.tasteItems = List.of(new TasteItem(List.of("Mystery"), "completed", 8.0, false));
        store.socialCandidates = List.of(new SocialCandidate(
                new CandidateItem("tv", 202L, "Friend Mystery", 2025, "/m.jpg", "/m-bg.jpg", List.of("Mystery"), 8.4, 84, 1200),
                List.of(new SocialSource(friendId, "Goose Fan")),
                8.0,
                false,
                now.minusDays(3)
        ));

        RecommendationService service = new RecommendationService(
                store,
                new FakeCandidateProvider(List.of()),
                new RecommendationScorer(),
                FIXED_CLOCK
        );

        var response = service.browseRecommendations(userId);

        assertEquals("Friend Mystery", response.peopleYouFollowWatched().getFirst().title());
        assertEquals("Watched by Goose Fan", response.peopleYouFollowWatched().getFirst().reason());
        assertEquals(1, response.peopleYouFollowWatched().getFirst().sourceCount());
        assertTrue(store.replaced);
    }

    @Test
    void v2FeatureFlagUsesWarmLocalAndCollaborativePoolsWithoutTmdbFallback() {
        UUID userId = UUID.randomUUID();
        FakeStore store = new FakeStore();
        store.tasteItems = List.of(new TasteItem(List.of("Drama"), "completed", 9.0, true));
        store.viewerLibrary = Set.of(new MediaKey("movie", 10L));
        List<CandidateItem> local = new ArrayList<>();
        for (int i = 0; i < 19; i++) {
            local.add(candidate("movie", 400 + i, "Local Drama " + i, List.of("Drama"), 7.8, 300));
        }
        store.localCandidates = local;
        store.collaborativeCandidates = List.of(new CollaborativeCandidate(
                candidate("movie", 901, "Similar Viewers Pick", List.of("Drama"), 7.4, 260),
                0.95,
                8
        ));
        ThrowingCandidateProvider tmdbFallback = new ThrowingCandidateProvider();
        RecommendationScorer scorer = new RecommendationScorer();
        HybridRecommendationEngine hybridEngine = new HybridRecommendationEngine(
                store,
                tmdbFallback,
                scorer,
                new RecommendationSignalBuilder(store, scorer),
                new RecommendationRanker(),
                new RecommendationDiversityReranker()
        );
        RecommendationService service = new RecommendationService(
                store,
                tmdbFallback,
                scorer,
                new BaselineRecommendationEngine(store, tmdbFallback, scorer),
                hybridEngine,
                true,
                false,
                FIXED_CLOCK
        );

        var response = service.browseRecommendations(userId);

        RecommendationItemResponse first = response.recommendedForYou().getFirst();
        assertEquals("Similar Viewers Pick", first.title());
        assertEquals("because_similar_users", first.reasonCode());
        assertTrue(first.sourceTypes().contains("collaborative"));
        assertFalse(tmdbFallback.called);
    }

    private static RecommendationItemResponse item(String section, String mediaType, long tmdbId, String title, String reason) {
        return new RecommendationItemResponse(
                (int) tmdbId,
                mediaType,
                title,
                2024,
                "/poster.jpg",
                "/backdrop.jpg",
                List.of("Drama"),
                8.0,
                80,
                500,
                reason,
                1
        );
    }

    private static CandidateItem candidate(
            String mediaType,
            long tmdbId,
            String title,
            List<String> genres,
            Double rating10,
            Integer voteCount
    ) {
        return new CandidateItem(mediaType, tmdbId, title, 2024, "/poster.jpg", "/backdrop.jpg", genres, rating10, null, voteCount);
    }

    private static final class FakeStore implements RecommendationStore {
        Optional<CachedRecommendationRun> run = Optional.empty();
        List<RecommendationItemResponse> cachedItems = List.of();
        List<TasteItem> tasteItems = List.of();
        Set<MediaKey> viewerLibrary = Set.of();
        List<SocialCandidate> socialCandidates = List.of();
        List<CandidateItem> localCandidates = List.of();
        List<CollaborativeCandidate> collaborativeCandidates = List.of();
        List<RecommendationEventSignal> recommendationEvents = List.of();
        double globalAverageRating = 7.0;
        String tasteFingerprint = "taste";
        String followFingerprint = "follow";
        boolean replaced;
        List<CacheRecommendationItem> writtenItems = new ArrayList<>();

        @Override
        public Optional<CachedRecommendationRun> findRun(UUID userId) {
            return run;
        }

        @Override
        public List<RecommendationItemResponse> findItems(UUID userId, String section) {
            return cachedItems.stream().filter(item -> section.equals(itemSection(item))).toList();
        }

        @Override
        public List<TasteItem> loadTasteItems(UUID userId) {
            return tasteItems;
        }

        @Override
        public Set<MediaKey> loadViewerLibraryKeys(UUID userId) {
            return viewerLibrary;
        }

        @Override
        public List<SocialCandidate> loadSocialCandidates(UUID userId) {
            return socialCandidates;
        }

        @Override
        public List<CandidateItem> loadLocalCatalogCandidates(Set<MediaKey> excluded, int limit) {
            return localCandidates.stream()
                    .filter(candidate -> !excluded.contains(candidate.key()))
                    .limit(limit)
                    .toList();
        }

        @Override
        public List<CollaborativeCandidate> loadCollaborativeCandidates(
                List<MediaKey> seedKeys,
                Set<MediaKey> excluded,
                int limit
        ) {
            return collaborativeCandidates.stream()
                    .filter(candidate -> !excluded.contains(candidate.item().key()))
                    .limit(limit)
                    .toList();
        }

        @Override
        public List<RecommendationEventSignal> loadRecentRecommendationEvents(UUID userId, OffsetDateTime since) {
            return recommendationEvents;
        }

        @Override
        public double globalAverageRating() {
            return globalAverageRating;
        }

        @Override
        public boolean duplicateRecommendationEventExists(UUID userId, RecommendationFeedbackEvent event) {
            return false;
        }

        @Override
        public void saveRecommendationEvent(UUID userId, RecommendationFeedbackEvent event) {
        }

        @Override
        public String tasteFingerprint(UUID userId) {
            return tasteFingerprint;
        }

        @Override
        public String followFingerprint(UUID userId) {
            return followFingerprint;
        }

        @Override
        public void replaceCache(
                UUID userId,
                OffsetDateTime generatedAt,
                OffsetDateTime expiresAt,
                String tasteFingerprint,
                String followFingerprint,
                List<CacheRecommendationItem> items
        ) {
            replaced = true;
            writtenItems = List.copyOf(items);
            cachedItems = items.stream().map(CacheRecommendationItem::response).toList();
        }

        private String itemSection(RecommendationItemResponse item) {
            return item.reason().startsWith("Watched by") ? "followed_watched" : "personal";
        }
    }

    private static class FakeCandidateProvider implements RecommendationCandidateProvider {
        private final List<CandidateItem> candidates;
        boolean called;

        FakeCandidateProvider(List<CandidateItem> candidates) {
            this.candidates = candidates;
        }

        @Override
        public List<CandidateItem> discover(String mediaType, String genreName) {
            called = true;
            return candidates.stream()
                    .filter(candidate -> candidate.mediaType().equals(mediaType))
                    .filter(candidate -> candidate.genreNames().contains(genreName))
                    .toList();
        }
    }

    private static final class ThrowingCandidateProvider extends FakeCandidateProvider {
        ThrowingCandidateProvider() {
            super(List.of());
        }

        @Override
        public List<CandidateItem> discover(String mediaType, String genreName) {
            called = true;
            throw new AssertionError("Fresh cache should not discover candidates");
        }
    }
}
