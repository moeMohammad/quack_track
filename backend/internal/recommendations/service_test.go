package recommendations

import (
	"context"
	"errors"
	"net/http"
	"quacktrack/backend/internal/testutil"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestFreshCacheIsReturnedAndRejectedItemsAreFiltered(t *testing.T) {
	now := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SetNow(now)
	store.SetFingerprints("taste:1", "follow:1")
	store.SetRun(CachedRun{
		GeneratedAt:       now.Add(-time.Hour),
		ExpiresAt:         now.Add(time.Hour),
		TasteFingerprint:  "taste:1",
		FollowFingerprint: "follow:1",
	})
	store.SaveCachedItem("user-id", "personal", RecommendationItem{
		ID:         101,
		MediaType:  "movie",
		Title:      "Rejected Drama",
		GenreNames: []string{"Drama"},
		Reason:     "Still cached",
	})
	store.SaveCachedItem("user-id", "personal", RecommendationItem{
		ID:         102,
		MediaType:  "movie",
		Title:      "Visible Drama",
		GenreNames: []string{"Drama"},
		Reason:     "Still relevant",
	})
	store.SaveCachedItem("user-id", "followed_watched", RecommendationItem{
		ID:         202,
		MediaType:  "tv",
		Title:      "Friend Mystery",
		GenreNames: []string{"Mystery"},
		Reason:     "Watched by Goose Fan",
	})
	store.SaveRecentEvent(RecommendationEventSignal{
		EventType: "not_interested",
		MediaType: "movie",
		TMDBID:    101,
		CreatedAt: now.Add(-time.Minute),
	})
	service := NewService(store)

	response := browse(t, service, "user-id")

	if response.GeneratedAt != "2026-05-02T11:00:00Z" {
		t.Fatalf("generatedAt = %q, want cache timestamp", response.GeneratedAt)
	}
	if len(response.RecommendedForYou) != 1 || response.RecommendedForYou[0].Title != "Visible Drama" {
		t.Fatalf("personal = %#v, want rejected item filtered", response.RecommendedForYou)
	}
	if len(response.PeopleYouFollowWatched) != 1 || response.PeopleYouFollowWatched[0].Title != "Friend Mystery" {
		t.Fatalf("social = %#v, want cached social item", response.PeopleYouFollowWatched)
	}
	if store.replaced {
		t.Fatalf("fresh cache should not be replaced")
	}
}

func TestStaleCacheWithNoTasteAndNoCandidatesReturnsEmptySections(t *testing.T) {
	now := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SetNow(now)
	store.SetFingerprints("taste:new", "follow:new")
	store.SetRun(CachedRun{
		GeneratedAt:       now.Add(-time.Hour),
		ExpiresAt:         now.Add(time.Hour),
		TasteFingerprint:  "taste:old",
		FollowFingerprint: "follow:old",
	})
	service := NewService(store)

	response := browse(t, service, "user-id")

	if response.GeneratedAt != "2026-05-02T12:00:00Z" || len(response.RecommendedForYou) != 0 || len(response.PeopleYouFollowWatched) != 0 {
		t.Fatalf("response = %#v, want empty generated fallback for stale cache", response)
	}
	if !store.replaced {
		t.Fatalf("stale cache should be replaced with current empty cache")
	}
}

func TestColdStartGeneratesPopularRecommendations(t *testing.T) {
	now := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SetNow(now)
	rating := 8.4
	votes := 3000
	store.SaveCatalogCandidate(CandidateItem{MediaType: "movie", TMDBID: 501, Title: "Big Hit", GenreNames: []string{"Action"}, Rating10: &rating, VoteCount: &votes})
	store.SaveCatalogCandidate(CandidateItem{MediaType: "tv", TMDBID: 502, Title: "Big Show", GenreNames: []string{"Drama"}, Rating10: &rating, VoteCount: &votes})
	service := NewService(store)

	response := browse(t, service, "user-id")

	if len(response.RecommendedForYou) != 2 {
		t.Fatalf("personal = %#v, want popular fallback for cold-start user", response.RecommendedForYou)
	}
	first := response.RecommendedForYou[0]
	if first.Reason != "Popular with QuackTrack viewers" || first.ReasonCode == nil || *first.ReasonCode != "because_popular" {
		t.Fatalf("first = %#v, want popular reason", first)
	}
}

func TestColdStartUsesProviderPopularDiscoveryWhenLocalPoolIsSmall(t *testing.T) {
	now := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SetNow(now)
	rating := 7.9
	votes := 900
	provider := &fakeCandidateProvider{
		items: map[string][]CandidateItem{
			"movie:popular": {
				{MediaType: "movie", TMDBID: 601, Title: "Trending Movie", GenreNames: []string{"Action"}, Rating10: &rating, VoteCount: &votes},
			},
			"tv:popular": {
				{MediaType: "tv", TMDBID: 602, Title: "Trending Show", GenreNames: []string{"Drama"}, Rating10: &rating, VoteCount: &votes},
			},
		},
	}
	service := NewService(store, provider)

	response := browse(t, service, "user-id")

	titles := recommendationTitles(response.RecommendedForYou)
	if !slices.Contains(titles, "Trending Movie") || !slices.Contains(titles, "Trending Show") {
		t.Fatalf("personal = %#v, want provider popular items", titles)
	}
	first := response.RecommendedForYou[0]
	if first.Reason != "Popular right now" || first.ReasonCode == nil || *first.ReasonCode != "because_popular" || !slices.Contains(store.writtenItems[0].Metadata["sourceTypes"].([]string), "tmdb") {
		t.Fatalf("first = %#v, want tmdb popular metadata", first)
	}
	if !slices.Contains(provider.calls, "movie:popular") || !slices.Contains(provider.calls, "tv:popular") {
		t.Fatalf("provider calls = %#v, want popular discovery for both media types", provider.calls)
	}
}

func TestColdStartStillGeneratesFollowedWatchedRecommendations(t *testing.T) {
	now := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SetNow(now)
	rating := 8.4
	votes := 1200
	average := 8.0
	lastInteracted := now.AddDate(0, 0, -3)
	store.SaveSocialCandidate(SocialCandidate{
		Item:             CandidateItem{MediaType: "tv", TMDBID: 202, Title: "Friend Mystery", GenreNames: []string{"Mystery"}, Rating10: &rating, VoteCount: &votes},
		Sources:          []SocialSource{{Username: "Goose Fan"}},
		AverageScore:     &average,
		LastInteractedAt: &lastInteracted,
	})
	service := NewService(store)

	response := browse(t, service, "user-id")

	if len(response.PeopleYouFollowWatched) != 1 || response.PeopleYouFollowWatched[0].Title != "Friend Mystery" || response.PeopleYouFollowWatched[0].Reason != "Watched by Goose Fan" {
		t.Fatalf("social = %#v, want followed watched section despite empty library", response.PeopleYouFollowWatched)
	}
}

func TestStaleCacheGeneratesPersonalRecommendationsFromTaste(t *testing.T) {
	now := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SetNow(now)
	store.SetFingerprints("taste:new", "follow:new")
	store.SetRun(CachedRun{
		GeneratedAt:       now.Add(-14 * time.Hour),
		ExpiresAt:         now.Add(-time.Hour),
		TasteFingerprint:  "taste:new",
		FollowFingerprint: "follow:new",
	})
	score := 9.0
	rating := 8.2
	votes := 600
	store.SaveTasteItem(TasteItem{Genres: []string{"Drama"}, Status: "completed", Score: &score, Favorite: true})
	store.SaveViewerLibraryKey(MediaKey{MediaType: "movie", TMDBID: 101})
	store.SaveCatalogCandidate(CandidateItem{MediaType: "movie", TMDBID: 101, Title: "Already Watched", GenreNames: []string{"Drama"}, Rating10: &rating, VoteCount: &votes})
	store.SaveCatalogCandidate(CandidateItem{MediaType: "movie", TMDBID: 102, Title: "New Drama", GenreNames: []string{"Drama"}, Rating10: &rating, VoteCount: &votes})
	service := NewService(store)

	response := browse(t, service, "user-id")

	if len(response.RecommendedForYou) != 1 || response.RecommendedForYou[0].Title != "New Drama" || response.RecommendedForYou[0].Reason != "Because you like Drama" {
		t.Fatalf("personal = %#v, want New Drama because Drama", response.RecommendedForYou)
	}
	if len(store.writtenItems) != 1 || store.writtenItems[0].Section != "personal" || store.writtenItems[0].Rank != 1 {
		t.Fatalf("writtenItems = %#v, want ranked personal cache item", store.writtenItems)
	}
}

func TestStaleCacheGeneratesFollowedWatchedRecommendations(t *testing.T) {
	now := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SetNow(now)
	store.SetFingerprints("taste:new", "follow:new")
	score := 8.0
	rating := 8.4
	votes := 1200
	average := 8.0
	lastInteracted := now.AddDate(0, 0, -3)
	store.SaveTasteItem(TasteItem{Genres: []string{"Mystery"}, Status: "completed", Score: &score})
	store.SaveSocialCandidate(SocialCandidate{
		Item:             CandidateItem{MediaType: "tv", TMDBID: 202, Title: "Friend Mystery", ReleaseYear: new(2025), PosterPath: new("/m.jpg"), BackdropPath: new("/m-bg.jpg"), GenreNames: []string{"Mystery"}, Rating10: &rating, VoteCount: &votes},
		Sources:          []SocialSource{{Username: "Goose Fan"}},
		AverageScore:     &average,
		LastInteractedAt: &lastInteracted,
	})
	service := NewService(store)

	response := browse(t, service, "user-id")

	if len(response.PeopleYouFollowWatched) != 1 || response.PeopleYouFollowWatched[0].Title != "Friend Mystery" || response.PeopleYouFollowWatched[0].Reason != "Watched by Goose Fan" || store.writtenItems[0].SourceCount != 1 {
		t.Fatalf("social = %#v, want followed watched recommendation", response.PeopleYouFollowWatched)
	}
}

func TestHybridGenerationUsesCollaborativeCandidatesAndMetadata(t *testing.T) {
	now := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SetNow(now)
	store.SetFingerprints("taste:new", "follow:new")
	score := 9.0
	rating := 8.8
	votes := 1500
	store.SaveTasteItem(TasteItem{Genres: []string{"Drama"}, Status: "completed", Score: &score, Favorite: true})
	store.SaveViewerLibraryKey(MediaKey{MediaType: "movie", TMDBID: 100})
	store.SaveCollaborativeCandidate(CollaborativeCandidate{
		Item:            CandidateItem{MediaType: "movie", TMDBID: 201, Title: "Similar Drama", GenreNames: []string{"Drama"}, Rating10: &rating, VoteCount: &votes},
		SimilarityScore: 0.82,
		CoUserCount:     4,
	})
	service := NewService(store)

	response := browse(t, service, "user-id")

	if len(response.RecommendedForYou) == 0 || response.RecommendedForYou[0].Title != "Similar Drama" {
		t.Fatalf("personal = %#v, want collaborative candidate included", response.RecommendedForYou)
	}
	first := response.RecommendedForYou[0]
	if first.ReasonCode == nil || *first.ReasonCode != "because_similar_users" || !slices.Contains(store.writtenItems[0].Metadata["sourceTypes"].([]string), "collaborative") {
		t.Fatalf("first = %#v, want collaborative reason metadata", first)
	}
	if len(store.writtenItems) == 0 || store.writtenItems[0].Metadata["reasonCode"] != "because_similar_users" {
		t.Fatalf("writtenItems = %#v, want metadata cached", store.writtenItems)
	}
}

func TestHybridGenerationSuppressesNegativeGenresAndRecentRejectedItems(t *testing.T) {
	now := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SetNow(now)
	store.SetFingerprints("taste:new", "follow:new")
	lowScore := 3.0
	highScore := 9.0
	rating := 8.4
	votes := 1200
	store.SaveTasteItem(TasteItem{Genres: []string{"Horror"}, Status: "completed", Score: &lowScore})
	store.SaveTasteItem(TasteItem{Genres: []string{"Drama"}, Status: "completed", Score: &highScore})
	store.SaveCatalogCandidate(CandidateItem{MediaType: "movie", TMDBID: 301, Title: "Rejected Drama", GenreNames: []string{"Drama"}, Rating10: &rating, VoteCount: &votes})
	store.SaveCatalogCandidate(CandidateItem{MediaType: "movie", TMDBID: 302, Title: "Suppressed Horror", GenreNames: []string{"Horror"}, Rating10: &rating, VoteCount: &votes})
	store.SaveCatalogCandidate(CandidateItem{MediaType: "movie", TMDBID: 303, Title: "Visible Drama", GenreNames: []string{"Drama"}, Rating10: &rating, VoteCount: &votes})
	store.SaveRecentEvent(RecommendationEventSignal{EventType: "not_interested", MediaType: "movie", TMDBID: 301, CreatedAt: now.Add(-time.Hour)})
	service := NewService(store)

	response := browse(t, service, "user-id")

	titles := recommendationTitles(response.RecommendedForYou)
	if slices.Contains(titles, "Rejected Drama") || slices.Contains(titles, "Suppressed Horror") || !slices.Contains(titles, "Visible Drama") {
		t.Fatalf("titles = %#v, want rejected and suppressed titles removed", titles)
	}
}

func TestHybridDiversityKeepsTopTenFromSingleGenreDominating(t *testing.T) {
	now := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SetNow(now)
	score := 9.0
	votes := 2000
	store.SaveTasteItem(TasteItem{Genres: []string{"Drama"}, Status: "completed", Score: &score, Favorite: true})
	rating := 9.0
	for i := int64(1); i <= 8; i++ {
		store.SaveCatalogCandidate(CandidateItem{MediaType: "movie", TMDBID: 400 + i, Title: "Drama " + strconv.FormatInt(i, 10), GenreNames: []string{"Drama"}, Rating10: &rating, VoteCount: &votes})
	}
	altGenres := []string{"Mystery", "Comedy", "Action", "Fantasy"}
	for i, genre := range altGenres {
		store.SaveTasteItem(TasteItem{Genres: []string{genre}, Status: "completed", Score: &score})
		store.SaveCatalogCandidate(CandidateItem{MediaType: "tv", TMDBID: int64(501 + i*2), Title: genre + " 1", GenreNames: []string{genre}, Rating10: &rating, VoteCount: &votes})
		store.SaveCatalogCandidate(CandidateItem{MediaType: "tv", TMDBID: int64(502 + i*2), Title: genre + " 2", GenreNames: []string{genre}, Rating10: &rating, VoteCount: &votes})
	}
	service := NewService(store)

	response := browse(t, service, "user-id")

	dramaCount := 0
	for _, item := range response.RecommendedForYou {
		if len(item.GenreNames) > 0 && item.GenreNames[0] == "Drama" {
			dramaCount++
		}
	}
	if dramaCount > 3 {
		t.Fatalf("personal = %#v, want top-ten primary genre cap", response.RecommendedForYou)
	}
	if !slices.Contains(recommendationTitles(response.RecommendedForYou), "Mystery 1") {
		t.Fatalf("personal = %#v, want other genres admitted by diversity reranker", response.RecommendedForYou)
	}
}

func TestContentRetrievalOnlyConsidersTopGenreCandidates(t *testing.T) {
	now := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SetNow(now)
	score := 9.0
	rating := 8.5
	hugeVotes := 50000
	votes := 600
	store.SaveTasteItem(TasteItem{Genres: []string{"Drama"}, Status: "completed", Score: &score, Favorite: true})
	store.SaveCatalogCandidate(CandidateItem{MediaType: "movie", TMDBID: 901, Title: "Blockbuster Action", GenreNames: []string{"Action"}, Rating10: &rating, VoteCount: &hugeVotes})
	store.SaveCatalogCandidate(CandidateItem{MediaType: "movie", TMDBID: 902, Title: "Niche Drama", GenreNames: []string{"Drama"}, Rating10: &rating, VoteCount: &votes})
	service := NewService(store)

	response := browse(t, service, "user-id")

	titles := recommendationTitles(response.RecommendedForYou)
	if slices.Contains(titles, "Blockbuster Action") || !slices.Contains(titles, "Niche Drama") {
		t.Fatalf("personal = %#v, want only candidates matching the user's top genres", titles)
	}
}

func TestHybridGenerationUsesProviderFallbackWhenLocalPoolIsSmall(t *testing.T) {
	now := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SetNow(now)
	score := 9.0
	rating := 8.1
	votes := 500
	provider := &fakeCandidateProvider{
		items: map[string][]CandidateItem{
			"movie:Drama": {
				{MediaType: "movie", TMDBID: 701, Title: "External Drama", GenreNames: []string{"Drama"}, Rating10: &rating, VoteCount: &votes},
			},
		},
	}
	store.SaveTasteItem(TasteItem{Genres: []string{"Drama"}, Status: "completed", Score: &score, Favorite: true})
	service := NewService(store, provider)

	response := browse(t, service, "user-id")

	if len(response.RecommendedForYou) != 1 || response.RecommendedForYou[0].Title != "External Drama" {
		t.Fatalf("personal = %#v, want provider fallback item", response.RecommendedForYou)
	}
	first := response.RecommendedForYou[0]
	if !slices.Contains(store.writtenItems[0].Metadata["sourceTypes"].([]string), "tmdb") || first.ReasonCode == nil || *first.ReasonCode != "because_explore" || store.writtenItems[0].Metadata["exploration"] != true {
		t.Fatalf("first = %#v, want tmdb exploration fallback metadata", first)
	}
	if !slices.Contains(provider.calls, "movie:Drama") {
		t.Fatalf("provider calls = %#v, want movie:Drama called", provider.calls)
	}
}

func TestProviderFailureKeepsOtherRecommendationsAndCachesBriefly(t *testing.T) {
	now := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SetNow(now)
	score := 9.0
	store.SaveTasteItem(TasteItem{Genres: []string{"Drama"}, Status: "completed", Score: &score})
	store.SaveCatalogCandidate(CandidateItem{MediaType: "movie", TMDBID: 1, Title: "Local Drama", GenreNames: []string{"Drama"}})
	store.SaveSocialCandidate(SocialCandidate{Item: CandidateItem{MediaType: "movie", TMDBID: 2, Title: "Friend Pick"}, Sources: []SocialSource{{Username: "goose"}}})
	provider := &fakeCandidateProvider{
		items: map[string][]CandidateItem{"tv:Drama": {{MediaType: "tv", TMDBID: 3, Title: "Provider Drama", GenreNames: []string{"Drama"}}}},
		errs:  map[string]error{"movie:Drama": errors.New("tmdb unavailable")},
	}

	response := browse(t, NewService(store, provider), "user-id")

	titles := recommendationTitles(response.RecommendedForYou)
	if len(titles) != 2 || !slices.Contains(titles, "Local Drama") || !slices.Contains(titles, "Provider Drama") {
		t.Fatalf("personal = %v, want the local and the remaining provider items", titles)
	}
	if len(response.PeopleYouFollowWatched) != 1 {
		t.Fatalf("social = %#v, want the followed item", response.PeopleYouFollowWatched)
	}
	if want := now.Add(incompleteCacheTTL); !store.run.ExpiresAt.Equal(want) {
		t.Fatalf("cache expires at %v, want %v", store.run.ExpiresAt, want)
	}
}

func setupImpressionFatigueStore(t *testing.T, impressionAge time.Duration) *MemoryStore {
	t.Helper()
	now := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SetNow(now)
	score := 9.0
	strongRating := 8.2
	weakerRating := 7.2
	votes := 600
	store.SaveTasteItem(TasteItem{Genres: []string{"Drama"}, Status: "completed", Score: &score, Favorite: true})
	store.SaveCatalogCandidate(CandidateItem{MediaType: "movie", TMDBID: 301, Title: "Fatigued Drama", GenreNames: []string{"Drama"}, Rating10: &strongRating, VoteCount: &votes})
	store.SaveCatalogCandidate(CandidateItem{MediaType: "movie", TMDBID: 302, Title: "Fresh Drama", GenreNames: []string{"Drama"}, Rating10: &weakerRating, VoteCount: &votes})
	for i := 0; i < 5; i++ {
		store.SaveRecentEvent(RecommendationEventSignal{
			EventType: "impression",
			MediaType: "movie",
			TMDBID:    301,
			CreatedAt: now.Add(-impressionAge - time.Duration(i)*time.Hour),
		})
	}
	return store
}

func TestRepeatedUnengagedImpressionsDemoteAnItem(t *testing.T) {
	store := setupImpressionFatigueStore(t, 24*time.Hour)
	service := NewService(store)

	response := browse(t, service, "user-id")

	titles := recommendationTitles(response.RecommendedForYou)
	if len(titles) != 2 || titles[0] != "Fresh Drama" || titles[1] != "Fatigued Drama" {
		t.Fatalf("personal = %#v, want higher-rated Fatigued Drama demoted below Fresh Drama", titles)
	}
}

func TestEngagedItemIsNotPenalizedForImpressions(t *testing.T) {
	store := setupImpressionFatigueStore(t, 24*time.Hour)
	store.SaveRecentEvent(RecommendationEventSignal{
		EventType: "open",
		MediaType: "movie",
		TMDBID:    301,
		CreatedAt: store.Now().Add(-time.Hour),
	})
	service := NewService(store)

	response := browse(t, service, "user-id")

	titles := recommendationTitles(response.RecommendedForYou)
	if len(titles) == 0 || titles[0] != "Fatigued Drama" {
		t.Fatalf("personal = %#v, want opened item to keep its higher rank", titles)
	}
}

func TestOldImpressionsDoNotCauseFatiguePenalty(t *testing.T) {
	store := setupImpressionFatigueStore(t, 40*24*time.Hour)
	service := NewService(store)

	response := browse(t, service, "user-id")

	titles := recommendationTitles(response.RecommendedForYou)
	if len(titles) != 2 || titles[0] != "Fatigued Drama" {
		t.Fatalf("personal = %#v, want no penalty for impressions outside the window", titles)
	}
}

func TestRecordEventValidatesNormalizesAndIgnoresDuplicateImpressions(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store)
	requestID := "11111111-1111-1111-1111-111111111111"
	store.duplicateImpressions[duplicateKey("user-id", "movie", "main", 101, 1, requestID)] = true

	err := service.RecordEvent(context.Background(), "user-id", RecommendationEventRequest{
		EventType: "impression",
		MediaType: "movie",
		TMDBID:    new(int64(101)),
		Rank:      new(1),
		RequestID: &requestID,
	})
	if err != nil {
		t.Fatalf("RecordEvent returned error: %v", err)
	}
	if len(store.savedEvents) != 0 {
		t.Fatalf("duplicate impression saved events = %#v, want none", store.savedEvents)
	}

	err = service.RecordEvent(context.Background(), "user-id", RecommendationEventRequest{
		EventType: "open",
		MediaType: "tv",
		TMDBID:    new(int64(202)),
		Section:   new("personal"),
		Rank:      new(2),
	})
	if err != nil {
		t.Fatalf("RecordEvent returned error: %v", err)
	}
	if len(store.savedEvents) != 1 || store.savedEvents[0].MediaVariant != "main" || store.savedEvents[0].TMDBID != 202 {
		t.Fatalf("saved events = %#v, want normalized main variant", store.savedEvents)
	}
}

func TestRecordEventKeepsEventsWithMalformedRequestID(t *testing.T) {
	store := NewMemoryStore()
	requestID := "recommendation-1766000000000-ab12"
	err := NewService(store).RecordEvent(context.Background(), "user-id", RecommendationEventRequest{
		EventType: "not_interested",
		MediaType: "movie",
		TMDBID:    new(int64(101)),
		RequestID: &requestID,
	})
	if err != nil {
		t.Fatalf("RecordEvent returned error: %v", err)
	}
	if len(store.savedEvents) != 1 || store.savedEvents[0].RequestID != nil {
		t.Fatalf("saved events = %#v, want the event without its request ID", store.savedEvents)
	}
}

func TestRecordEventRejectsInvalidInput(t *testing.T) {
	service := NewService(NewMemoryStore())

	err := service.RecordEvent(context.Background(), "user-id", RecommendationEventRequest{EventType: "watched", MediaType: "movie", TMDBID: new(int64(101))})
	testutil.AssertHTTPError(t, err, http.StatusBadRequest, "Unsupported recommendation event type")

	err = service.RecordEvent(context.Background(), "user-id", RecommendationEventRequest{EventType: "open", MediaType: "person", TMDBID: new(int64(101))})
	testutil.AssertHTTPError(t, err, http.StatusBadRequest, "Unsupported media type")

	err = service.RecordEvent(context.Background(), "user-id", RecommendationEventRequest{EventType: "open", MediaType: "movie", TMDBID: new(int64(0))})
	testutil.AssertHTTPError(t, err, http.StatusBadRequest, "tmdbId must be positive")
}

func browse(t *testing.T, service *Service, userID string) BrowseResponse {
	t.Helper()
	response, err := service.Browse(context.Background(), userID)
	if err != nil {
		t.Fatalf("Browse returned error: %v", err)
	}
	return response
}

func recommendationTitles(items []RecommendationItem) []string {
	titles := make([]string, 0, len(items))
	for _, item := range items {
		titles = append(titles, item.Title)
	}
	return titles
}

type fakeCandidateProvider struct {
	mu    sync.Mutex
	items map[string][]CandidateItem
	errs  map[string]error
	calls []string
}

func (f *fakeCandidateProvider) Discover(_ context.Context, mediaType string, genreName string) ([]CandidateItem, error) {
	key := mediaType + ":" + genreName
	f.mu.Lock()
	f.calls = append(f.calls, key)
	items, err := f.items[key], f.errs[key]
	f.mu.Unlock()
	return items, err
}

func (f *fakeCandidateProvider) DiscoverPopular(_ context.Context, mediaType string) ([]CandidateItem, error) {
	key := mediaType + ":popular"
	f.mu.Lock()
	f.calls = append(f.calls, key)
	items, err := f.items[key], f.errs[key]
	f.mu.Unlock()
	return items, err
}
