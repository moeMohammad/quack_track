package recommendations

import (
	"context"
	"strconv"
	"sync"
	"time"
)

type MemoryStore struct {
	mu sync.Mutex

	now                  time.Time
	tasteFingerprint     string
	followFingerprint    string
	run                  *CachedRun
	items                map[string][]RecommendationItem
	events               []RecommendationEventSignal
	tasteItems           []TasteItem
	viewerLibrary        []MediaKey
	catalogCandidates    []CandidateItem
	collaborative        []CollaborativeCandidate
	socialCandidates     []SocialCandidate
	duplicateImpressions map[string]bool
	savedEvents          []RecommendationEvent
	writtenItems         []CacheItem
	replaced             bool
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		now:                  time.Now().UTC(),
		tasteFingerprint:     "taste",
		followFingerprint:    "follow",
		items:                map[string][]RecommendationItem{},
		duplicateImpressions: map[string]bool{},
	}
}

func (s *MemoryStore) SetNow(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = now
}

func (s *MemoryStore) Now() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now
}

func (s *MemoryStore) SetFingerprints(taste string, follow string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tasteFingerprint = taste
	s.followFingerprint = follow
}

func (s *MemoryStore) SetRun(run CachedRun) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.run = &run
}

func (s *MemoryStore) SaveCachedItem(userID string, section string, item RecommendationItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[itemKey(userID, section)] = append(s.items[itemKey(userID, section)], item)
}

func (s *MemoryStore) SaveRecentEvent(event RecommendationEventSignal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event)
}

func (s *MemoryStore) SaveTasteItem(item TasteItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tasteItems = append(s.tasteItems, item)
}

func (s *MemoryStore) SaveViewerLibraryKey(key MediaKey) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.viewerLibrary = append(s.viewerLibrary, key)
}

func (s *MemoryStore) SaveCatalogCandidate(candidate CandidateItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.catalogCandidates = append(s.catalogCandidates, candidate)
}

func (s *MemoryStore) SaveCollaborativeCandidate(candidate CollaborativeCandidate) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.collaborative = append(s.collaborative, candidate)
}

func (s *MemoryStore) SaveSocialCandidate(candidate SocialCandidate) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.socialCandidates = append(s.socialCandidates, candidate)
}

func (s *MemoryStore) FindRecommendationRun(_ context.Context, _ string) (CachedRun, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run == nil {
		return CachedRun{}, false, nil
	}
	return *s.run, true, nil
}

func (s *MemoryStore) FindRecommendationItems(_ context.Context, userID string, section string) ([]RecommendationItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]RecommendationItem{}, s.items[itemKey(userID, section)]...), nil
}

func (s *MemoryStore) LoadRecentRecommendationEvents(_ context.Context, _ string, since time.Time) ([]RecommendationEventSignal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	events := []RecommendationEventSignal{}
	for _, event := range s.events {
		if event.CreatedAt.IsZero() || !event.CreatedAt.Before(since) {
			events = append(events, event)
		}
	}
	return events, nil
}

func (s *MemoryStore) LoadRecommendationTasteItems(_ context.Context, _ string) ([]TasteItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]TasteItem{}, s.tasteItems...), nil
}

func (s *MemoryStore) LoadRecommendationViewerLibraryKeys(_ context.Context, _ string) ([]MediaKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]MediaKey{}, s.viewerLibrary...), nil
}

func (s *MemoryStore) LoadRecommendationCatalogCandidates(_ context.Context, limit int) ([]CandidateItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	candidates := append([]CandidateItem{}, s.catalogCandidates...)
	if limit > 0 && len(candidates) > limit {
		candidates = candidates[:limit]
	}
	return candidates, nil
}

func (s *MemoryStore) LoadRecommendationGenreCandidates(_ context.Context, genres []string, limit int) ([]CandidateItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	candidates := []CandidateItem{}
	for _, candidate := range s.catalogCandidates {
		if !genresOverlap(candidate.GenreNames, genres) {
			continue
		}
		candidates = append(candidates, candidate)
		if limit > 0 && len(candidates) >= limit {
			break
		}
	}
	return candidates, nil
}

func genresOverlap(left []string, right []string) bool {
	for _, a := range left {
		for _, b := range right {
			if a == b {
				return true
			}
		}
	}
	return false
}

func (s *MemoryStore) LoadRecommendationCollaborativeCandidates(_ context.Context, _ []MediaKey, excluded map[string]bool, limit int) ([]CollaborativeCandidate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	candidates := []CollaborativeCandidate{}
	for _, candidate := range s.collaborative {
		if excluded[mediaKey(candidate.Item.MediaType, candidate.Item.TMDBID)] {
			continue
		}
		candidates = append(candidates, candidate)
		if limit > 0 && len(candidates) >= limit {
			break
		}
	}
	return candidates, nil
}

func (s *MemoryStore) LoadRecommendationSocialCandidates(_ context.Context, _ string) ([]SocialCandidate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]SocialCandidate{}, s.socialCandidates...), nil
}

func (s *MemoryStore) RecommendationGlobalAverageRating(context.Context) (float64, error) {
	return 7.0, nil
}

func (s *MemoryStore) RecommendationTasteFingerprint(_ context.Context, _ string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tasteFingerprint, nil
}

func (s *MemoryStore) RecommendationFollowFingerprint(_ context.Context, _ string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.followFingerprint, nil
}

func (s *MemoryStore) ReplaceRecommendationCache(_ context.Context, userID string, generatedAt time.Time, expiresAt time.Time, taste string, follow string, items []CacheItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.replaced = true
	s.run = &CachedRun{GeneratedAt: generatedAt, ExpiresAt: expiresAt, TasteFingerprint: taste, FollowFingerprint: follow}
	for _, section := range []string{"personal", "followed_watched"} {
		delete(s.items, itemKey(userID, section))
	}
	for _, item := range items {
		s.items[itemKey(userID, item.Section)] = append(s.items[itemKey(userID, item.Section)], item.Response)
	}
	s.writtenItems = append([]CacheItem{}, items...)
	return nil
}

func (s *MemoryStore) DuplicateRecommendationEventExists(_ context.Context, userID string, event RecommendationEvent) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.duplicateImpressions[duplicateKey(userID, event.MediaType, event.MediaVariant, event.TMDBID, intPointerValue(event.Rank), event.RequestID)], nil
}

func (s *MemoryStore) SaveRecommendationEvent(_ context.Context, _ string, event RecommendationEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.savedEvents = append(s.savedEvents, event)
	return nil
}

func itemKey(userID string, section string) string {
	return userID + ":" + section
}

func duplicateKey(userID string, mediaType string, mediaVariant string, tmdbID int64, rank int, requestID *string) string {
	value := userID + ":" + mediaType + ":" + mediaVariant + ":" + strconv.FormatInt(tmdbID, 10) + ":" + strconv.Itoa(rank)
	if requestID != nil {
		value += ":" + *requestID
	}
	return value
}

func intPointerValue(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}
