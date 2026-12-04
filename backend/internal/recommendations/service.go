package recommendations

import (
	"context"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	cacheTTL              = 12 * time.Hour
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
	FindRecommendationItems(context.Context, string, string) ([]RecommendationItem, error)
	LoadRecentRecommendationEvents(context.Context, string, time.Time) ([]RecommendationEventSignal, error)
	LoadRecommendationTasteItems(context.Context, string) ([]TasteItem, error)
	LoadRecommendationViewerLibraryKeys(context.Context, string) ([]MediaKey, error)
	LoadRecommendationCatalogCandidates(context.Context, int) ([]CandidateItem, error)
	LoadRecommendationGenreCandidates(context.Context, []string, int) ([]CandidateItem, error)
	LoadRecommendationCollaborativeCandidates(context.Context, []MediaKey, map[string]bool, int) ([]CollaborativeCandidate, error)
	LoadRecommendationSocialCandidates(context.Context, string) ([]SocialCandidate, error)
	RecommendationGlobalAverageRating(context.Context) (float64, error)
	RecommendationTasteFingerprint(context.Context, string) (string, error)
	RecommendationFollowFingerprint(context.Context, string) (string, error)
	ReplaceRecommendationCache(context.Context, string, time.Time, time.Time, string, string, []CacheItem) error
	DuplicateRecommendationEventExists(context.Context, string, RecommendationEvent) (bool, error)
	SaveRecommendationEvent(context.Context, string, RecommendationEvent) error
}

type CandidateProvider interface {
	Discover(context.Context, string, string) ([]CandidateItem, error)
	DiscoverPopular(context.Context, string) ([]CandidateItem, error)
}

type fastRecommendationStore interface {
	FindAllRecommendationItems(context.Context, string) ([]RecommendationItem, []RecommendationItem, error)
	LoadRecommendationTasteAndLibrary(context.Context, string) ([]TasteItem, []MediaKey, error)
	SaveRecommendationEventsBatch(context.Context, string, []RecommendationEvent) error
}

type browseFlight struct {
	done chan struct{}
	resp BrowseResponse
	err  error
}

type Service struct {
	store    Store
	provider CandidateProvider

	browseMu      sync.Mutex
	browseFlights map[string]*browseFlight

	meanMu       sync.Mutex
	cachedMean   float64
	cachedMeanAt time.Time
}

func NewService(store Store, providers ...CandidateProvider) *Service {
	var provider CandidateProvider
	if len(providers) > 0 {
		provider = providers[0]
	}
	return &Service{
		store:         store,
		provider:      provider,
		browseFlights: map[string]*browseFlight{},
	}
}

func (s *Service) Browse(ctx context.Context, userID string) (BrowseResponse, error) {
	s.browseMu.Lock()
	if existing, ok := s.browseFlights[userID]; ok {
		s.browseMu.Unlock()
		select {
		case <-existing.done:
			return existing.resp, existing.err
		case <-ctx.Done():
			return BrowseResponse{}, ctx.Err()
		}
	}
	flight := &browseFlight{done: make(chan struct{})}
	s.browseFlights[userID] = flight
	s.browseMu.Unlock()

	leaderCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), browseCoalesceTimeout)
	go func() {
		defer cancel()
		flight.resp, flight.err = s.browseUncoalesced(leaderCtx, userID)
		s.browseMu.Lock()
		delete(s.browseFlights, userID)
		s.browseMu.Unlock()
		close(flight.done)
	}()

	select {
	case <-flight.done:
		return flight.resp, flight.err
	case <-ctx.Done():
		return BrowseResponse{}, ctx.Err()
	}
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
	wg.Add(4)
	go func() {
		defer wg.Done()
		tasteFingerprint, tasteErr = s.store.RecommendationTasteFingerprint(ctx, userID)
	}()
	go func() {
		defer wg.Done()
		followFingerprint, followErr = s.store.RecommendationFollowFingerprint(ctx, userID)
	}()
	go func() {
		defer wg.Done()
		events, eventsErr = s.store.LoadRecentRecommendationEvents(ctx, userID, now.AddDate(0, 0, -180))
	}()
	go func() {
		defer wg.Done()
		run, runOK, runErr = s.store.FindRecommendationRun(ctx, userID)
	}()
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
		var personal, social []RecommendationItem
		if fastStore, ok := s.store.(fastRecommendationStore); ok {
			var err error
			personal, social, err = fastStore.FindAllRecommendationItems(ctx, userID)
			if err != nil {
				return BrowseResponse{}, err
			}
		} else {
			var personalErr, socialErr error
			var itemsWG sync.WaitGroup
			itemsWG.Add(2)
			go func() {
				defer itemsWG.Done()
				personal, personalErr = s.store.FindRecommendationItems(ctx, userID, "personal")
			}()
			go func() {
				defer itemsWG.Done()
				social, socialErr = s.store.FindRecommendationItems(ctx, userID, "followed_watched")
			}()
			itemsWG.Wait()
			if personalErr != nil {
				return BrowseResponse{}, personalErr
			}
			if socialErr != nil {
				return BrowseResponse{}, socialErr
			}
		}
		return BrowseResponse{
			GeneratedAt:            formatTime(run.GeneratedAt),
			RecommendedForYou:      filterRejectedItems(personal, rejected),
			PeopleYouFollowWatched: filterRejectedItems(social, rejected),
		}, nil
	}
	items, err := s.generate(ctx, userID, events, rejected, now)
	if err != nil {
		return BrowseResponse{}, err
	}
	if err := s.store.ReplaceRecommendationCache(ctx, userID, now, now.Add(cacheTTL), tasteFingerprint, followFingerprint, items); err != nil {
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
		GeneratedAt:            formatTime(now),
		RecommendedForYou:      personal,
		PeopleYouFollowWatched: social,
	}, nil
}

func (s *Service) RecordEvent(ctx context.Context, userID string, request RecommendationEventRequest) error {
	event, err := normalizeEvent(request)
	if err != nil {
		return err
	}
	if event.EventType == "impression" && event.RequestID != nil && event.Rank != nil {
		exists, err := s.store.DuplicateRecommendationEventExists(ctx, userID, event)
		if err != nil {
			return err
		}
		if exists {
			return nil
		}
	}
	return s.store.SaveRecommendationEvent(ctx, userID, event)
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
	if fastStore, ok := s.store.(fastRecommendationStore); ok {
		return fastStore.SaveRecommendationEventsBatch(ctx, userID, events)
	}
	for _, event := range events {
		if event.EventType == "impression" && event.RequestID != nil && event.Rank != nil {
			exists, err := s.store.DuplicateRecommendationEventExists(ctx, userID, event)
			if err != nil {
				return err
			}
			if exists {
				continue
			}
		}
		if err := s.store.SaveRecommendationEvent(ctx, userID, event); err != nil {
			return err
		}
	}
	return nil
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

func (s *Service) generate(ctx context.Context, userID string, events []RecommendationEventSignal, rejected map[string]bool, now time.Time) ([]CacheItem, error) {
	var (
		tasteItems  []TasteItem
		libraryKeys []MediaKey
		err         error
	)
	if fastStore, ok := s.store.(fastRecommendationStore); ok {
		tasteItems, libraryKeys, err = fastStore.LoadRecommendationTasteAndLibrary(ctx, userID)
		if err != nil {
			return nil, err
		}
	} else {
		var tasteErr, keysErr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			tasteItems, tasteErr = s.store.LoadRecommendationTasteItems(ctx, userID)
		}()
		go func() {
			defer wg.Done()
			libraryKeys, keysErr = s.store.LoadRecommendationViewerLibraryKeys(ctx, userID)
		}()
		wg.Wait()
		if tasteErr != nil {
			return nil, tasteErr
		}
		if keysErr != nil {
			return nil, keysErr
		}
	}
	weights := buildGenreWeights(tasteItems)
	hasTaste := hasPositiveWeights(weights)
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
		if negativeEventTypes[event.EventType] {
			excluded[key] = true
			continue
		}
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
		likedKeys:        likedKeys,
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
	fetchWG.Add(4)
	go func() {
		defer fetchWG.Done()
		candidates, candErr = s.loadContentCandidates(ctx, weights)
	}()
	go func() {
		defer fetchWG.Done()
		globalMean, meanErr = s.globalAverageRating(ctx)
	}()
	go func() {
		defer fetchWG.Done()
		collaborative, collabErr = s.store.LoadRecommendationCollaborativeCandidates(ctx, likedKeys, excluded, 80)
	}()
	go func() {
		defer fetchWG.Done()
		socialCandidates, socialErr = s.store.LoadRecommendationSocialCandidates(ctx, userID)
	}()
	fetchWG.Wait()

	if candErr != nil {
		return nil, candErr
	}
	if meanErr != nil {
		return nil, meanErr
	}
	if collabErr != nil {
		return nil, collabErr
	}
	if socialErr != nil {
		return nil, socialErr
	}

	personalPool := map[string]hybridCandidate{}
	for _, candidate := range candidates {
		reason := "Popular with QuackTrack viewers"
		reasonCode := "because_popular"
		if hasTaste {
			reason = "Because you like " + defaultString(strongestGenre(candidate.GenreNames, weights), "your taste")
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
	if len(personalPool) < 18 && s.provider != nil {
		if err := s.addProviderFallbackCandidates(ctx, personalPool, profile); err != nil {
			return nil, err
		}
	}
	personal := rankAndCacheHybrid("personal", personalPool, profile, globalMean)
	socialPool := map[string]hybridCandidate{}
	for _, candidate := range socialCandidates {
		if excluded[mediaKey(candidate.Item.MediaType, candidate.Item.TMDBID)] {
			continue
		}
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
	items := make([]CacheItem, 0, len(personal)+len(social))
	items = append(items, personal...)
	items = append(items, social...)
	return items, nil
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
		RequestID:    request.RequestID,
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
	likedKeys        []MediaKey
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

func mediaKeyIn(keys []MediaKey, mediaType string, tmdbID int64) bool {
	for _, key := range keys {
		if key.MediaType == mediaType && key.TMDBID == tmdbID {
			return true
		}
	}
	return false
}

func (s *Service) addProviderFallbackCandidates(ctx context.Context, pool map[string]hybridCandidate, profile tasteProfile) error {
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
		wg.Add(1)
		go func(idx int, item task) {
			defer wg.Done()
			results[idx], errs[idx] = s.provider.Discover(ctx, item.mediaType, item.genre)
		}(i, t)
	}
	wg.Wait()
	now := s.now()
	for i, t := range tasks {
		if errs[i] != nil {
			return errs[i]
		}
		for _, candidate := range results[i] {
			exploration := len(pool)%6 == 0
			reasonGenre := defaultString(strongestGenre(candidate.GenreNames, profile.weights), t.genre)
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
	return nil
}

func (s *Service) addProviderPopularCandidates(ctx context.Context, pool map[string]hybridCandidate, profile tasteProfile) error {
	results := make([][]CandidateItem, len(fallbackMediaTypes))
	errs := make([]error, len(fallbackMediaTypes))
	var wg sync.WaitGroup
	for i, mediaType := range fallbackMediaTypes {
		wg.Add(1)
		go func(idx int, mt string) {
			defer wg.Done()
			results[idx], errs[idx] = s.provider.DiscoverPopular(ctx, mt)
		}(i, mediaType)
	}
	wg.Wait()
	now := s.now()
	for i := range fallbackMediaTypes {
		if errs[i] != nil {
			return errs[i]
		}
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
	return nil
}

func topGenres(weights map[string]float64, limit int) []string {
	if limit <= 0 {
		return []string{}
	}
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
	sourceTypes := map[string]bool{}
	for sourceType := range left.sourceTypes {
		sourceTypes[sourceType] = true
	}
	for sourceType := range right.sourceTypes {
		sourceTypes[sourceType] = true
	}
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
		sourceCount:        maxInt(left.sourceCount, right.sourceCount),
	}
}

func rankAndCacheHybrid(section string, pool map[string]hybridCandidate, profile tasteProfile, globalMean float64) []CacheItem {
	ranked := make([]rankedHybridCandidate, 0, len(pool))
	for _, candidate := range pool {
		if isExcludedHybrid(candidate, profile) {
			continue
		}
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
	sourceTypes := sortedSourceTypes(candidate.sourceTypes)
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
		SourceCount:       candidate.sourceCount,
		ReasonCode:        &reasonCode,
		SourceTypes:       sourceTypes,
		Exploration:       candidate.exploration,
	}
	return CacheItem{
		Section:  section,
		Rank:     rank,
		Response: item,
		Score:    score,
		Metadata: map[string]any{
			"reasonCode":  reasonCode,
			"sourceTypes": sourceTypes,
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
	if limit <= 0 || len(candidates) == 0 {
		return []rankedHybridCandidate{}
	}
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
		if fitsDiversity(candidate, len(selected), genreCounts, mediaTypeCounts, sourceCounts, mixedMediaTypes) {
			addDiversityCandidate(candidate, &selected, selectedKeys, genreCounts, mediaTypeCounts, sourceCounts)
		}
	}
	for _, candidate := range sorted {
		if len(selected) >= limit {
			break
		}
		key := mediaKey(candidate.candidate.item.MediaType, candidate.candidate.item.TMDBID)
		if !selectedKeys[key] && fitsPrimaryGenre(candidate, len(selected), genreCounts) {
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
	selected = ensureExploreCandidate(sorted, selected, selectedKeys, limit)
	if len(selected) > limit {
		return selected[:limit]
	}
	return selected
}

func fitsDiversity(candidate rankedHybridCandidate, selectedSize int, genreCounts map[string]int, mediaTypeCounts map[string]int, sourceCounts map[string]int, mixedMediaTypes bool) bool {
	if selectedSize >= 10 {
		return true
	}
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

func fitsPrimaryGenre(candidate rankedHybridCandidate, selectedSize int, genreCounts map[string]int) bool {
	if selectedSize >= 10 {
		return true
	}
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

func ensureExploreCandidate(sorted []rankedHybridCandidate, selected []rankedHybridCandidate, selectedKeys map[string]bool, limit int) []rankedHybridCandidate {
	if limit < 1 || len(selected) == 0 {
		return selected
	}
	for _, candidate := range selected {
		if candidate.candidate.exploration {
			return selected
		}
	}
	thresholdIndex := minInt(len(selected), minInt(10, limit)) - 1
	threshold := selected[thresholdIndex]
	for _, candidate := range sorted {
		key := mediaKey(candidate.candidate.item.MediaType, candidate.candidate.item.TMDBID)
		if candidate.candidate.exploration && !selectedKeys[key] && candidate.score >= threshold.score*0.85 {
			if len(selected) < limit {
				return append(selected, candidate)
			}
			selected[limit-1] = candidate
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

func sortedSourceTypes(sourceTypes map[string]bool) []string {
	values := make([]string, 0, len(sourceTypes))
	for sourceType := range sourceTypes {
		values = append(values, sourceType)
	}
	sort.Strings(values)
	return values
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

func buildPersonalRecommendations(candidates []CandidateItem, weights map[string]float64, excluded map[string]bool) []CacheItem {
	scored := []scoredCandidate{}
	for _, candidate := range candidates {
		if excluded[mediaKey(candidate.MediaType, candidate.TMDBID)] {
			continue
		}
		affinity := genreAffinity(candidate.GenreNames, weights)
		if affinity <= 0 {
			continue
		}
		reasonGenre := strongestGenre(candidate.GenreNames, weights)
		if reasonGenre == "" {
			reasonGenre = "your taste"
		}
		scored = append(scored, scoredCandidate{
			item:        candidate,
			score:       personalScore(candidate, weights),
			reason:      "Because you like " + reasonGenre,
			sourceCount: 0,
		})
	}
	sort.SliceStable(scored, func(i, j int) bool {
		return scored[i].score > scored[j].score
	})
	if len(scored) > 10 {
		scored = scored[:10]
	}
	return rankedCacheItems("personal", scored)
}

func buildSocialRecommendations(candidates []SocialCandidate, weights map[string]float64, excluded map[string]bool, now time.Time) []CacheItem {
	scored := []scoredCandidate{}
	for _, candidate := range candidates {
		if excluded[mediaKey(candidate.Item.MediaType, candidate.Item.TMDBID)] {
			continue
		}
		if genreAffinity(candidate.Item.GenreNames, weights) <= 0 {
			continue
		}
		scored = append(scored, scoredCandidate{
			item:        candidate.Item,
			score:       socialScore(candidate, weights, now),
			reason:      socialReason(candidate),
			sourceCount: len(candidate.Sources),
		})
	}
	sort.SliceStable(scored, func(i, j int) bool {
		return scored[i].score > scored[j].score
	})
	if len(scored) > 10 {
		scored = scored[:10]
	}
	return rankedCacheItems("followed_watched", scored)
}

func rankedCacheItems(section string, scored []scoredCandidate) []CacheItem {
	items := make([]CacheItem, 0, len(scored))
	for i, candidate := range scored {
		items = append(items, CacheItem{
			Section:  section,
			Rank:     i + 1,
			Response: candidate.toResponse(),
			Score:    candidate.score,
			Metadata: map[string]any{},
		})
	}
	return items
}

type scoredCandidate struct {
	item        CandidateItem
	score       float64
	reason      string
	sourceCount int
}

func (s scoredCandidate) toResponse() RecommendationItem {
	return RecommendationItem{
		ID:                int(s.item.TMDBID),
		MediaType:         s.item.MediaType,
		Title:             s.item.Title,
		ReleaseYear:       s.item.ReleaseYear,
		PosterPath:        s.item.PosterPath,
		BackdropPath:      s.item.BackdropPath,
		GenreNames:        nonNilStrings(s.item.GenreNames),
		Rating10:          s.item.Rating10,
		CommunityScore100: s.item.CommunityScore100,
		VoteCount:         s.item.VoteCount,
		Reason:            s.reason,
		SourceCount:       s.sourceCount,
		SourceTypes:       []string{},
	}
}

func personalScore(candidate CandidateItem, weights map[string]float64) float64 {
	ratingQuality := 0.0
	if candidate.Rating10 != nil {
		ratingQuality = *candidate.Rating10
	}
	voteConfidence := 0.0
	if candidate.VoteCount != nil && *candidate.VoteCount > 0 {
		voteConfidence = math.Log10(float64(*candidate.VoteCount) + 1.0)
	}
	return genreAffinity(candidate.GenreNames, weights)*100.0 + ratingQuality*12.0 + voteConfidence*6.0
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

func hasPositiveWeights(weights map[string]float64) bool {
	for _, weight := range weights {
		if weight > 0 {
			return true
		}
	}
	return false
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
		if item.GenreNames == nil {
			item.GenreNames = []string{}
		}
		if item.SourceTypes == nil {
			item.SourceTypes = []string{}
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func mediaKey(mediaType string, tmdbID int64) string {
	return mediaType + ":" + strconv.FormatInt(tmdbID, 10)
}

func defaultString(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func maxInt(left int, right int) int {
	if left > right {
		return left
	}
	return right
}

func minInt(left int, right int) int {
	if left < right {
		return left
	}
	return right
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}
