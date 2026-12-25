package recommendations

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"quacktrack/backend/internal/timefmt"
	"quacktrack/backend/internal/ttlcache"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"uuid"
)

const (
	cacheTTL              = 12 * time.Hour
	incompleteCacheTTL    = 10 * time.Minute
	globalMeanCacheTTL    = 30 * time.Minute
	maxEventBatchSize     = 50
	browseCoalesceTimeout = 30 * time.Second
)

var negativeEventTypes = map[string]bool{
	"hide":           true,
	"not_interested": true,
}

var allowedEventTypes = map[string]bool{
	"impression":     true,
	"open":           true,
	"add_to_library": true,
	"favorite":       true,
	"hide":           true,
	"not_interested": true,
}

var allowedMediaTypes = map[string]bool{
	"movie": true,
	"tv":    true,
}

var allowedMediaVariants = map[string]bool{
	"main":     true,
	"specials": true,
}

var fallbackMediaTypes = []string{"movie", "tv"}

type Store interface {
	FindRecommendationRun(context.Context, string) (CachedRun, bool, error)
	FindAllRecommendationItems(context.Context, string) ([]RecommendationItem, []RecommendationItem, error)
	LoadRecentRecommendationEvents(context.Context, string, time.Time) ([]RecommendationEventSignal, error)
	LoadRecommendationTasteAndLibrary(context.Context, string) ([]TasteItem, []MediaKey, error)
	LoadRecommendationCatalogCandidates(context.Context, int) ([]CandidateItem, error)
	LoadRecommendationGenreCandidates(context.Context, []string, int) ([]CandidateItem, error)
	LoadRecommendationCollaborativeCandidates(context.Context, []MediaKey, map[string]bool, int) ([]CollaborativeCandidate, error)
	LoadRecommendationSocialCandidates(context.Context, string) ([]SocialCandidate, error)
	RecommendationGlobalAverageRating(context.Context) (float64, error)
	RecommendationTasteFingerprint(context.Context, string) (string, error)
	RecommendationFollowFingerprint(context.Context, string) (string, error)
	ReplaceRecommendationCache(context.Context, string, time.Time, time.Time, string, string, []CacheItem) error
	SaveRecommendationEventsBatch(context.Context, string, []RecommendationEvent) error
}

type CandidateProvider interface {
	Discover(context.Context, string, string) ([]CandidateItem, error)
	DiscoverPopular(context.Context, string) ([]CandidateItem, error)
}

type Service struct {
	store    Store
	provider CandidateProvider

	browseLoads *ttlcache.Cache[BrowseResponse]

	meanMu       sync.Mutex
	cachedMean   float64
	cachedMeanAt time.Time
}

func NewService(store Store, providers ...CandidateProvider) *Service {
	var provider CandidateProvider
	if len(providers) > 0 {
		provider = providers[0]
	}
	browseLoads := ttlcache.New[BrowseResponse](0)
	browseLoads.LoadTimeout = browseCoalesceTimeout
	return &Service{store: store, provider: provider, browseLoads: browseLoads}
}

func (s *Service) Browse(ctx context.Context, userID string) (BrowseResponse, error) {
	return s.browseLoads.GetOrLoad(ctx, userID, 0, func(ctx context.Context) (BrowseResponse, error) {
		return s.browseUncoalesced(ctx, userID)
	})
}

func (s *Service) browseUncoalesced(ctx context.Context, userID string) (BrowseResponse, error) {
	now := s.now()
	var (
		tasteFingerprint  string
		tasteErr          error
		followFingerprint string
		followErr         error
		events            []RecommendationEventSignal
		eventsErr         error
		run               CachedRun
		runOK             bool
		runErr            error
		wg                sync.WaitGroup
	)
	wg.Go(func() {
		tasteFingerprint, tasteErr = s.store.RecommendationTasteFingerprint(ctx, userID)
	})
	wg.Go(func() {
		followFingerprint, followErr = s.store.RecommendationFollowFingerprint(ctx, userID)
	})
	wg.Go(func() {
		events, eventsErr = s.store.LoadRecentRecommendationEvents(ctx, userID, now.AddDate(0, 0, -180))
	})
	wg.Go(func() {
		run, runOK, runErr = s.store.FindRecommendationRun(ctx, userID)
	})
	wg.Wait()

	if tasteErr != nil {
		return BrowseResponse{}, tasteErr
	}
	if followErr != nil {
		return BrowseResponse{}, followErr
	}
	if eventsErr != nil {
		return BrowseResponse{}, eventsErr
	}
	if runErr != nil {
		return BrowseResponse{}, runErr
	}
	rejected := rejectedKeysFromEvents(events)
	if runOK && isFresh(run, now, tasteFingerprint, followFingerprint) {
		personal, social, err := s.store.FindAllRecommendationItems(ctx, userID)
		if err != nil {
			return BrowseResponse{}, err
		}
		return BrowseResponse{
			GeneratedAt:            timefmt.RFC3339(run.GeneratedAt),
			RecommendedForYou:      filterRejectedItems(personal, rejected),
			PeopleYouFollowWatched: filterRejectedItems(social, rejected),
		}, nil
	}
	items, complete, err := s.generate(ctx, userID, events, rejected, now)
	if err != nil {
		return BrowseResponse{}, err
	}
	ttl := cacheTTL
	if !complete {
		ttl = incompleteCacheTTL
	}
	if err := s.store.ReplaceRecommendationCache(ctx, userID, now, now.Add(ttl), tasteFingerprint, followFingerprint, items); err != nil {
		return BrowseResponse{}, err
	}
	personal := []RecommendationItem{}
	social := []RecommendationItem{}
	for _, item := range items {
		switch item.Section {
		case "personal":
			personal = append(personal, item.Response)
		case "followed_watched":
			social = append(social, item.Response)
		}
	}
	return BrowseResponse{
		GeneratedAt:            timefmt.RFC3339(now),
		RecommendedForYou:      personal,
		PeopleYouFollowWatched: social,
	}, nil
}

func (s *Service) RecordEvent(ctx context.Context, userID string, request RecommendationEventRequest) error {
	return s.RecordEventsBatch(ctx, userID, []RecommendationEventRequest{request})
}

func (s *Service) RecordEventsBatch(ctx context.Context, userID string, requests []RecommendationEventRequest) error {
	if len(requests) == 0 {
		return nil
	}
	if len(requests) > maxEventBatchSize {
		return NewHTTPError(http.StatusBadRequest, "Too many recommendation events in a single batch")
	}
	events := make([]RecommendationEvent, 0, len(requests))
	seenImpressions := map[string]bool{}
	for _, req := range requests {
		event, err := normalizeEvent(req)
		if err != nil {
			return err
		}
		if event.EventType == "impression" && event.RequestID != nil && event.Rank != nil {
			key := *event.RequestID + ":" + event.MediaType + ":" + event.MediaVariant + ":" + strconv.FormatInt(event.TMDBID, 10) + ":" + strconv.Itoa(*event.Rank)
			if seenImpressions[key] {
				continue
			}
			seenImpressions[key] = true
		}
		events = append(events, event)
	}
	if len(events) == 0 {
		return nil
	}
	return s.store.SaveRecommendationEventsBatch(ctx, userID, events)
}

func rejectedKeysFromEvents(events []RecommendationEventSignal) map[string]bool {
	rejected := map[string]bool{}
	for _, event := range events {
		if negativeEventTypes[event.EventType] {
			rejected[mediaKey(event.MediaType, event.TMDBID)] = true
		}
	}
	return rejected
}

func (s *Service) globalAverageRating(ctx context.Context) (float64, error) {
	now := time.Now()
	s.meanMu.Lock()
	if !s.cachedMeanAt.IsZero() && now.Sub(s.cachedMeanAt) < globalMeanCacheTTL {
		mean := s.cachedMean
		s.meanMu.Unlock()
		return mean, nil
	}
	s.meanMu.Unlock()

	mean, err := s.store.RecommendationGlobalAverageRating(ctx)
	if err != nil {
		return 0, err
	}
	s.meanMu.Lock()
	s.cachedMean = mean
	s.cachedMeanAt = time.Now()
	s.meanMu.Unlock()
	return mean, nil
}

// generate reports complete as false when the catalog provider failed and the
// items come only from the sources that answered.
func (s *Service) generate(ctx context.Context, userID string, events []RecommendationEventSignal, rejected map[string]bool, now time.Time) (items []CacheItem, complete bool, err error) {
	tasteItems, libraryKeys, err := s.store.LoadRecommendationTasteAndLibrary(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	weights := buildGenreWeights(tasteItems)
	hasTaste := maxWeight(weights) > 0
	suppressedGenres := suppressedGenres(tasteItems)

	excluded := make(map[string]bool, len(libraryKeys)+len(rejected))
	likedKeys := make([]MediaKey, 0, len(libraryKeys))
	likedKeySet := make(map[string]bool, len(libraryKeys))
	for _, key := range libraryKeys {
		mk := mediaKey(key.MediaType, key.TMDBID)
		excluded[mk] = true
		if !likedKeySet[mk] {
			likedKeySet[mk] = true
			likedKeys = append(likedKeys, key)
		}
	}
	for key := range rejected {
		excluded[key] = true
	}
	impressionWindow := now.AddDate(0, 0, -impressionFatigueWindowDays)
	impressionCounts := map[string]int{}
	engagedKeys := map[string]bool{}
	for _, event := range events {
		key := mediaKey(event.MediaType, event.TMDBID)
		if event.EventType == "impression" && !event.CreatedAt.Before(impressionWindow) {
			impressionCounts[key]++
			continue
		}
		if isPositiveEventType(event.EventType) {
			engagedKeys[key] = true
			if !likedKeySet[key] {
				likedKeySet[key] = true
				likedKeys = append(likedKeys, MediaKey{MediaType: event.MediaType, TMDBID: event.TMDBID})
			}
		}
	}
	profile := tasteProfile{
		weights:          weights,
		suppressedGenres: suppressedGenres,
		negativeKeys:     excluded,
		maxWeight:        maxWeight(weights),
		impressionCounts: impressionCounts,
		engagedKeys:      engagedKeys,
	}

	var (
		candidates       []CandidateItem
		candErr          error
		globalMean       float64
		meanErr          error
		collaborative    []CollaborativeCandidate
		collabErr        error
		socialCandidates []SocialCandidate
		socialErr        error
		fetchWG          sync.WaitGroup
	)
	fetchWG.Go(func() {
		candidates, candErr = s.loadContentCandidates(ctx, weights)
	})
	fetchWG.Go(func() {
		globalMean, meanErr = s.globalAverageRating(ctx)
	})
	fetchWG.Go(func() {
		collaborative, collabErr = s.store.LoadRecommendationCollaborativeCandidates(ctx, likedKeys, excluded, 80)
	})
	fetchWG.Go(func() {
		socialCandidates, socialErr = s.store.LoadRecommendationSocialCandidates(ctx, userID)
	})
	fetchWG.Wait()

	if candErr != nil {
		return nil, false, candErr
	}
	if meanErr != nil {
		return nil, false, meanErr
	}
	if collabErr != nil {
		return nil, false, collabErr
	}
	if socialErr != nil {
		return nil, false, socialErr
	}

	personalPool := map[string]hybridCandidate{}
	for _, candidate := range candidates {
		reason := "Popular with QuackTrack viewers"
		reasonCode := "because_popular"
		if hasTaste {
			reason = "Because you like " + cmp.Or(strongestGenre(candidate.GenreNames, weights), "your taste")
			reasonCode = "because_genre"
		}
		putBestHybrid(personalPool, hybridCandidate{
			item:           candidate,
			sourceTypes:    map[string]bool{"content": true},
			freshnessScore: freshnessScore(candidate.ReleaseYear, now),
			reason:         reason,
			reasonCode:     reasonCode,
		}, profile)
	}
	for _, candidate := range collaborative {
		putBestHybrid(personalPool, hybridCandidate{
			item:               candidate.Item,
			sourceTypes:        map[string]bool{"collaborative": true},
			collaborativeScore: math.Max(candidate.SimilarityScore, coUserBoost(candidate.CoUserCount)),
			freshnessScore:     freshnessScore(candidate.Item.ReleaseYear, now),
			reason:             "Because similar viewers liked it",
			reasonCode:         "because_similar_users",
			sourceCount:        candidate.CoUserCount,
		}, profile)
	}
	complete = true
	if len(personalPool) < 18 && s.provider != nil {
		complete = s.addProviderFallbackCandidates(ctx, personalPool, profile)
	}
	personal := rankAndCacheHybrid("personal", personalPool, profile, globalMean)
	socialPool := map[string]hybridCandidate{}
	for _, candidate := range socialCandidates {
		rawSocialScore := socialScore(candidate, weights, now)
		putBestHybrid(socialPool, hybridCandidate{
			item:           candidate.Item,
			sourceTypes:    map[string]bool{"social": true},
			socialScore:    math.Min(1, rawSocialScore/600.0),
			freshnessScore: recencyScore(candidate.LastInteractedAt, now),
			reason:         socialReason(candidate),
			reasonCode:     "because_followed_users",
			sourceCount:    len(candidate.Sources),
		}, profile)
	}
	social := rankAndCacheHybrid("followed_watched", socialPool, profile, globalMean)
	items = make([]CacheItem, 0, len(personal)+len(social))
	items = append(items, personal...)
	items = append(items, social...)
	return items, complete, nil
}

const (
	contentGenreLimit          = 5
	contentCandidateFetchLimit = 320
)

// loadContentCandidates retrieves content-based candidates matched to the
// user's strongest genres, so retrieval is personalized instead of everyone
// scoring the same global most-voted list. Users without a taste profile
// keep the popularity-ranked catalog list.
func (s *Service) loadContentCandidates(ctx context.Context, weights map[string]float64) ([]CandidateItem, error) {
	genres := topGenres(weights, contentGenreLimit)
	if len(genres) == 0 {
		return s.store.LoadRecommendationCatalogCandidates(ctx, 80)
	}
	return s.store.LoadRecommendationGenreCandidates(ctx, genres, contentCandidateFetchLimit)
}

func (s *Service) now() time.Time {
	if provider, ok := s.store.(interface{ Now() time.Time }); ok {
		return provider.Now().UTC()
	}
	return time.Now().UTC()
}

func normalizeEvent(request RecommendationEventRequest) (RecommendationEvent, error) {
	eventType := strings.TrimSpace(request.EventType)
	if !allowedEventTypes[eventType] {
		return RecommendationEvent{}, NewHTTPError(http.StatusBadRequest, "Unsupported recommendation event type")
	}
	mediaType := strings.TrimSpace(request.MediaType)
	if !allowedMediaTypes[mediaType] {
		return RecommendationEvent{}, NewHTTPError(http.StatusBadRequest, "Unsupported media type")
	}
	mediaVariant := "main"
	if request.MediaVariant != nil && strings.TrimSpace(*request.MediaVariant) != "" {
		mediaVariant = strings.TrimSpace(*request.MediaVariant)
	}
	if !allowedMediaVariants[mediaVariant] {
		return RecommendationEvent{}, NewHTTPError(http.StatusBadRequest, "Unsupported media variant")
	}
	tmdbID := int64(0)
	if request.TMDBID != nil {
		tmdbID = *request.TMDBID
	}
	if tmdbID <= 0 {
		return RecommendationEvent{}, NewHTTPError(http.StatusBadRequest, "tmdbId must be positive")
	}
	if request.Rank != nil && *request.Rank <= 0 {
		return RecommendationEvent{}, NewHTTPError(http.StatusBadRequest, "rank must be positive")
	}
	// The request ID only deduplicates impressions, so a malformed one must not
	// lose the event.
	var requestID *string
	if request.RequestID != nil {
		if id, err := uuid.Parse(*request.RequestID); err == nil {
			requestID = new(id.String())
		}
	}
	metadata := request.Metadata
	if metadata == nil {
		metadata = map[string]any{}
	}
	return RecommendationEvent{
		EventType:    eventType,
		MediaType:    mediaType,
		MediaVariant: mediaVariant,
		TMDBID:       tmdbID,
		Section:      request.Section,
		Rank:         request.Rank,
		ReasonCode:   request.ReasonCode,
		RequestID:    requestID,
		Metadata:     metadata,
	}, nil
}

func buildGenreWeights(items []TasteItem) map[string]float64 {
	weights := map[string]float64{}
	for _, item := range items {
		signal := scoreSignal(item.Score) + statusSignal(item.Status)
		if item.Favorite {
			signal += 4.0
		}
		for _, genre := range item.Genres {
			genre = strings.TrimSpace(genre)
			if genre == "" {
				continue
			}
			weights[genre] += signal
		}
	}
	for genre, weight := range weights {
		if weight < 0 {
			weights[genre] = 0
		}
	}
	return weights
}

type tasteProfile struct {
	weights          map[string]float64
	suppressedGenres map[string]bool
	negativeKeys     map[string]bool
	maxWeight        float64
	impressionCounts map[string]int
	engagedKeys      map[string]bool
}

type hybridCandidate struct {
	item               CandidateItem
	sourceTypes        map[string]bool
	collaborativeScore float64
	socialScore        float64
	freshnessScore     float64
	explorationScore   float64
	exploration        bool
	reason             string
	reasonCode         string
	sourceCount        int
}

type rankedHybridCandidate struct {
	candidate hybridCandidate
	score     float64
}

func suppressedGenres(items []TasteItem) map[string]bool {
	suppressed := map[string]bool{}
	for _, item := range items {
		negative := item.Status == "dropped" || (item.Score != nil && *item.Score <= 4)
		if !negative {
			continue
		}
		for _, genre := range item.Genres {
			if strings.TrimSpace(genre) != "" {
				suppressed[genre] = true
			}
		}
	}
	return suppressed
}

func maxWeight(weights map[string]float64) float64 {
	maximum := 0.0
	for _, weight := range weights {
		if weight > maximum {
			maximum = weight
		}
	}
	return maximum
}

func isPositiveEventType(eventType string) bool {
	return eventType == "open" || eventType == "add_to_library" || eventType == "favorite"
}

// addProviderFallbackCandidates reports whether every provider request succeeded.
func (s *Service) addProviderFallbackCandidates(ctx context.Context, pool map[string]hybridCandidate, profile tasteProfile) bool {
	genres := topGenres(profile.weights, 3)
	if len(genres) == 0 {
		return s.addProviderPopularCandidates(ctx, pool, profile)
	}
	type task struct {
		genre     string
		mediaType string
	}
	tasks := make([]task, 0, len(genres)*len(fallbackMediaTypes))
	for _, genre := range genres {
		for _, mediaType := range fallbackMediaTypes {
			tasks = append(tasks, task{genre: genre, mediaType: mediaType})
		}
	}
	results := make([][]CandidateItem, len(tasks))
	errs := make([]error, len(tasks))
	var wg sync.WaitGroup
	for i, t := range tasks {
		wg.Go(func() {
			results[i], errs[i] = s.provider.Discover(ctx, t.mediaType, t.genre)
		})
	}
	wg.Wait()
	now := s.now()
	for i, t := range tasks {
		for _, candidate := range results[i] {
			exploration := len(pool)%6 == 0
			reasonGenre := cmp.Or(strongestGenre(candidate.GenreNames, profile.weights), t.genre)
			reasonCode := "because_quality_fallback"
			explorationScore := 0.0
			if exploration {
				reasonCode = "because_explore"
				explorationScore = 1.0
			}
			putBestHybrid(pool, hybridCandidate{
				item:             candidate,
				sourceTypes:      map[string]bool{"tmdb": true},
				freshnessScore:   freshnessScore(candidate.ReleaseYear, now),
				explorationScore: explorationScore,
				exploration:      exploration,
				reason:           "Because you like " + reasonGenre,
				reasonCode:       reasonCode,
			}, profile)
		}
	}
	return providerSucceeded(errs)
}

func (s *Service) addProviderPopularCandidates(ctx context.Context, pool map[string]hybridCandidate, profile tasteProfile) bool {
	results := make([][]CandidateItem, len(fallbackMediaTypes))
	errs := make([]error, len(fallbackMediaTypes))
	var wg sync.WaitGroup
	for i, mediaType := range fallbackMediaTypes {
		wg.Go(func() {
			results[i], errs[i] = s.provider.DiscoverPopular(ctx, mediaType)
		})
	}
	wg.Wait()
	now := s.now()
	for i := range fallbackMediaTypes {
		for _, candidate := range results[i] {
			putBestHybrid(pool, hybridCandidate{
				item:           candidate,
				sourceTypes:    map[string]bool{"tmdb": true},
				freshnessScore: freshnessScore(candidate.ReleaseYear, now),
				reason:         "Popular right now",
				reasonCode:     "because_popular",
			}, profile)
		}
	}
	return providerSucceeded(errs)
}

func providerSucceeded(errs []error) bool {
	err := errors.Join(errs...)
	if err != nil {
		slog.Warn("recommendations built without some catalog results", "error", err)
	}
	return err == nil
}

func topGenres(weights map[string]float64, limit int) []string {
	type weightedGenre struct {
		name   string
		weight float64
	}
	genres := make([]weightedGenre, 0, len(weights))
	for genre, weight := range weights {
		if weight > 0 {
			genres = append(genres, weightedGenre{name: genre, weight: weight})
		}
	}
	sort.SliceStable(genres, func(i, j int) bool {
		if genres[i].weight == genres[j].weight {
			return genres[i].name < genres[j].name
		}
		return genres[i].weight > genres[j].weight
	})
	if len(genres) > limit {
		genres = genres[:limit]
	}
	values := make([]string, 0, len(genres))
	for _, genre := range genres {
		values = append(values, genre.name)
	}
	return values
}

func putBestHybrid(pool map[string]hybridCandidate, candidate hybridCandidate, profile tasteProfile) {
	if isExcludedHybrid(candidate, profile) {
		return
	}
	key := mediaKey(candidate.item.MediaType, candidate.item.TMDBID)
	existing, ok := pool[key]
	if !ok {
		pool[key] = candidate
		return
	}
	pool[key] = mergeHybrid(existing, candidate)
}

func mergeHybrid(left hybridCandidate, right hybridCandidate) hybridCandidate {
	sourceTypes := maps.Clone(left.sourceTypes)
	maps.Copy(sourceTypes, right.sourceTypes)
	betterReason := left
	if right.collaborativeScore+right.socialScore > left.collaborativeScore+left.socialScore {
		betterReason = right
	}
	return hybridCandidate{
		item:               left.item,
		sourceTypes:        sourceTypes,
		collaborativeScore: math.Max(left.collaborativeScore, right.collaborativeScore),
		socialScore:        math.Max(left.socialScore, right.socialScore),
		freshnessScore:     math.Max(left.freshnessScore, right.freshnessScore),
		explorationScore:   math.Max(left.explorationScore, right.explorationScore),
		exploration:        left.exploration || right.exploration,
		reason:             betterReason.reason,
		reasonCode:         betterReason.reasonCode,
		sourceCount:        max(left.sourceCount, right.sourceCount),
	}
}

func rankAndCacheHybrid(section string, pool map[string]hybridCandidate, profile tasteProfile, globalMean float64) []CacheItem {
	ranked := make([]rankedHybridCandidate, 0, len(pool))
	for _, candidate := range pool {
		ranked = append(ranked, rankedHybridCandidate{candidate: candidate, score: hybridScore(candidate, profile, globalMean)})
	}
	reranked := diversityRerank(ranked, 10)
	items := make([]CacheItem, 0, len(reranked))
	for i, rankedCandidate := range reranked {
		items = append(items, hybridCacheItem(section, i+1, rankedCandidate.candidate, rankedCandidate.score))
	}
	return items
}

func hybridCacheItem(section string, rank int, candidate hybridCandidate, score float64) CacheItem {
	reasonCode := candidate.reasonCode
	item := RecommendationItem{
		ID:                int(candidate.item.TMDBID),
		MediaType:         candidate.item.MediaType,
		Title:             candidate.item.Title,
		ReleaseYear:       candidate.item.ReleaseYear,
		PosterPath:        candidate.item.PosterPath,
		BackdropPath:      candidate.item.BackdropPath,
		GenreNames:        nonNilStrings(candidate.item.GenreNames),
		Rating10:          candidate.item.Rating10,
		CommunityScore100: candidate.item.CommunityScore100,
		VoteCount:         candidate.item.VoteCount,
		Reason:            candidate.reason,
		ReasonCode:        &reasonCode,
	}
	return CacheItem{
		Section:     section,
		Rank:        rank,
		Response:    item,
		Score:       score,
		SourceCount: candidate.sourceCount,
		Metadata: map[string]any{
			"reasonCode":  reasonCode,
			"sourceTypes": slices.Sorted(maps.Keys(candidate.sourceTypes)),
			"exploration": candidate.exploration,
		},
	}
}

func hybridScore(candidate hybridCandidate, profile tasteProfile, globalMean float64) float64 {
	taste := tasteScore(candidate.item.GenreNames, profile)
	collaborative := clamp01(candidate.collaborativeScore)
	quality := qualityScore(candidate.item.Rating10, candidate.item.VoteCount, globalMean)
	social := clamp01(candidate.socialScore)
	freshness := clamp01(candidate.freshnessScore)
	exploration := clamp01(candidate.explorationScore)
	base := 100.0 * (0.38*taste + 0.27*collaborative + 0.17*quality + 0.10*social + 0.05*freshness + 0.03*exploration)
	return base - lowConfidencePenalty(candidate.item.VoteCount) - impressionFatiguePenalty(profile, mediaKey(candidate.item.MediaType, candidate.item.TMDBID))
}

const (
	impressionFatigueWindowDays    = 30
	impressionFatigueFreeCount     = 2
	impressionFatiguePerImpression = 1.5
	impressionFatigueMaxPenalty    = 6.0
)

// impressionFatiguePenalty demotes items the user has repeatedly seen in
// recommendations without ever opening, adding, or favoriting them.
func impressionFatiguePenalty(profile tasteProfile, key string) float64 {
	if profile.engagedKeys[key] {
		return 0
	}
	count := profile.impressionCounts[key]
	if count <= impressionFatigueFreeCount {
		return 0
	}
	return math.Min(impressionFatigueMaxPenalty, impressionFatiguePerImpression*float64(count-impressionFatigueFreeCount))
}

func isExcludedHybrid(candidate hybridCandidate, profile tasteProfile) bool {
	if profile.negativeKeys[mediaKey(candidate.item.MediaType, candidate.item.TMDBID)] {
		return true
	}
	if len(candidate.item.GenreNames) == 0 {
		return false
	}
	for _, genre := range candidate.item.GenreNames {
		if !profile.suppressedGenres[genre] {
			return false
		}
	}
	return true
}

func tasteScore(genres []string, profile tasteProfile) float64 {
	if len(genres) == 0 || profile.maxWeight <= 0 {
		return 0
	}
	return clamp01(genreAffinity(genres, profile.weights) / profile.maxWeight)
}

func qualityScore(rating10 *float64, voteCount *int, globalMean float64) float64 {
	if rating10 == nil || voteCount == nil || *voteCount <= 0 {
		return 0
	}
	votes := float64(*voteCount)
	const bayesianM = 250.0
	weighted := (votes/(votes+bayesianM))*(*rating10) + (bayesianM/(votes+bayesianM))*globalMean
	return clamp01(weighted / 10)
}

func lowConfidencePenalty(voteCount *int) float64 {
	if voteCount == nil || *voteCount <= 0 {
		return 7
	}
	if *voteCount < 25 {
		return 4
	}
	if *voteCount < 75 {
		return 2
	}
	return 0
}

func diversityRerank(candidates []rankedHybridCandidate, limit int) []rankedHybridCandidate {
	sorted := append([]rankedHybridCandidate{}, candidates...)
	// Candidates arrive from map iteration, so equal scores need an explicit
	// tie-break to keep selection deterministic across runs.
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].score != sorted[j].score {
			return sorted[i].score > sorted[j].score
		}
		left, right := sorted[i].candidate.item, sorted[j].candidate.item
		if left.MediaType != right.MediaType {
			return left.MediaType < right.MediaType
		}
		return left.TMDBID < right.TMDBID
	})
	mixedMediaTypes := hasMixedMediaTypes(sorted)
	selected := []rankedHybridCandidate{}
	selectedKeys := map[string]bool{}
	genreCounts := map[string]int{}
	mediaTypeCounts := map[string]int{}
	sourceCounts := map[string]int{}
	for _, candidate := range sorted {
		if len(selected) >= limit {
			break
		}
		if fitsDiversity(candidate, genreCounts, mediaTypeCounts, sourceCounts, mixedMediaTypes) {
			addDiversityCandidate(candidate, &selected, selectedKeys, genreCounts, mediaTypeCounts, sourceCounts)
		}
	}
	for _, candidate := range sorted {
		if len(selected) >= limit {
			break
		}
		key := mediaKey(candidate.candidate.item.MediaType, candidate.candidate.item.TMDBID)
		if !selectedKeys[key] && fitsPrimaryGenre(candidate, genreCounts) {
			addDiversityCandidate(candidate, &selected, selectedKeys, genreCounts, mediaTypeCounts, sourceCounts)
		}
	}
	for _, candidate := range sorted {
		if len(selected) >= limit {
			break
		}
		key := mediaKey(candidate.candidate.item.MediaType, candidate.candidate.item.TMDBID)
		if !selectedKeys[key] {
			addDiversityCandidate(candidate, &selected, selectedKeys, genreCounts, mediaTypeCounts, sourceCounts)
		}
	}
	return ensureExploreCandidate(sorted, selected, selectedKeys)
}

func fitsDiversity(candidate rankedHybridCandidate, genreCounts map[string]int, mediaTypeCounts map[string]int, sourceCounts map[string]int, mixedMediaTypes bool) bool {
	primary := primaryGenre(candidate)
	if primary != "" && genreCounts[primary] >= 3 {
		return false
	}
	mediaType := candidate.candidate.item.MediaType
	if mixedMediaTypes && mediaTypeCounts[mediaType] >= 7 {
		return false
	}
	for sourceType := range candidate.candidate.sourceTypes {
		if sourceCounts[sourceType] >= 6 {
			return false
		}
	}
	return true
}

func fitsPrimaryGenre(candidate rankedHybridCandidate, genreCounts map[string]int) bool {
	primary := primaryGenre(candidate)
	return primary == "" || genreCounts[primary] < 3
}

func addDiversityCandidate(candidate rankedHybridCandidate, selected *[]rankedHybridCandidate, selectedKeys map[string]bool, genreCounts map[string]int, mediaTypeCounts map[string]int, sourceCounts map[string]int) {
	*selected = append(*selected, candidate)
	selectedKeys[mediaKey(candidate.candidate.item.MediaType, candidate.candidate.item.TMDBID)] = true
	if primary := primaryGenre(candidate); primary != "" {
		genreCounts[primary]++
	}
	mediaTypeCounts[candidate.candidate.item.MediaType]++
	for sourceType := range candidate.candidate.sourceTypes {
		sourceCounts[sourceType]++
	}
}

func ensureExploreCandidate(sorted []rankedHybridCandidate, selected []rankedHybridCandidate, selectedKeys map[string]bool) []rankedHybridCandidate {
	if len(selected) == 0 {
		return selected
	}
	for _, candidate := range selected {
		if candidate.candidate.exploration {
			return selected
		}
	}
	last := len(selected) - 1
	threshold := selected[last]
	for _, candidate := range sorted {
		key := mediaKey(candidate.candidate.item.MediaType, candidate.candidate.item.TMDBID)
		if candidate.candidate.exploration && !selectedKeys[key] && candidate.score >= threshold.score*0.85 {
			selected[last] = candidate
			return selected
		}
	}
	return selected
}

func hasMixedMediaTypes(candidates []rankedHybridCandidate) bool {
	seen := map[string]bool{}
	for _, candidate := range candidates {
		seen[candidate.candidate.item.MediaType] = true
		if len(seen) > 1 {
			return true
		}
	}
	return false
}

func primaryGenre(candidate rankedHybridCandidate) string {
	if len(candidate.candidate.item.GenreNames) == 0 {
		return ""
	}
	return candidate.candidate.item.GenreNames[0]
}

func coUserBoost(count int) float64 {
	if count >= 10 {
		return 0.9
	}
	if count >= 5 {
		return 0.75
	}
	if count >= 3 {
		return 0.6
	}
	return 0
}

func freshnessScore(releaseYear *int, now time.Time) float64 {
	if releaseYear == nil {
		return 0
	}
	year := now.Year()
	if *releaseYear >= year {
		return 1
	}
	if *releaseYear >= year-2 {
		return 0.7
	}
	if *releaseYear >= year-5 {
		return 0.4
	}
	return 0
}

func recencyScore(lastInteractedAt *time.Time, now time.Time) float64 {
	if lastInteractedAt == nil || lastInteractedAt.After(now) {
		return 0
	}
	days := now.Sub(*lastInteractedAt).Hours() / 24
	if days <= 14 {
		return 1
	}
	if days <= 45 {
		return 0.7
	}
	if days <= 90 {
		return 0.4
	}
	return 0
}

func clamp01(value float64) float64 {
	return math.Max(0, math.Min(1, value))
}

func socialScore(candidate SocialCandidate, weights map[string]float64, now time.Time) float64 {
	followerSupport := math.Min(math.Max(float64(len(candidate.Sources)), 0), 3) * 10.0
	scoreBoost := 0.0
	if candidate.AverageScore != nil {
		scoreBoost = *candidate.AverageScore * 2.0
	}
	favoriteBoost := 0.0
	if candidate.AnyFavorite {
		favoriteBoost = 8.0
	}
	return genreAffinity(candidate.Item.GenreNames, weights)*90.0 + followerSupport + scoreBoost + favoriteBoost + recencyBoost(candidate.LastInteractedAt, now)
}

func genreAffinity(genres []string, weights map[string]float64) float64 {
	total := 0.0
	for _, genre := range genres {
		total += weights[genre]
	}
	return total
}

func strongestGenre(genres []string, weights map[string]float64) string {
	bestGenre := ""
	bestWeight := 0.0
	for _, genre := range genres {
		if weights[genre] > bestWeight {
			bestGenre = genre
			bestWeight = weights[genre]
		}
	}
	return bestGenre
}

func scoreSignal(score *float64) float64 {
	if score == nil {
		return 0
	}
	switch {
	case *score >= 9:
		return 4
	case *score >= 7:
		return 2.5
	case *score >= 6:
		return 1
	case *score <= 4:
		return -3
	case *score <= 5.5:
		return -1
	default:
		return 0
	}
}

func statusSignal(status string) float64 {
	switch status {
	case "completed":
		return 1.5
	case "watching":
		return 1
	case "planning":
		return 0.5
	case "dropped":
		return -2
	default:
		return 0
	}
}

func recencyBoost(lastInteractedAt *time.Time, now time.Time) float64 {
	if lastInteractedAt == nil || now.IsZero() || lastInteractedAt.After(now) {
		return 0
	}
	days := now.Sub(*lastInteractedAt).Hours() / 24
	switch {
	case days <= 14:
		return 8
	case days <= 45:
		return 4
	case days <= 90:
		return 2
	default:
		return 0
	}
}

func socialReason(candidate SocialCandidate) string {
	if len(candidate.Sources) == 1 {
		return "Watched by " + candidate.Sources[0].Username
	}
	return "Watched by " + strconv.Itoa(len(candidate.Sources)) + " people you follow"
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func isFresh(run CachedRun, now time.Time, tasteFingerprint string, followFingerprint string) bool {
	return !now.After(run.ExpiresAt) &&
		run.TasteFingerprint == tasteFingerprint &&
		run.FollowFingerprint == followFingerprint
}

func filterRejectedItems(items []RecommendationItem, rejected map[string]bool) []RecommendationItem {
	filtered := make([]RecommendationItem, 0, len(items))
	for _, item := range items {
		if rejected[mediaKey(item.MediaType, int64(item.ID))] {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func mediaKey(mediaType string, tmdbID int64) string {
	return mediaType + ":" + strconv.FormatInt(tmdbID, 10)
}
