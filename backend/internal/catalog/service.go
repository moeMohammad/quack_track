package catalog

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"quacktrack/backend/internal/ttlcache"
)

const (
	genreCacheTTL         = 24 * time.Hour
	watchProviderCacheTTL = 6 * time.Hour
	detailCacheTTL        = 15 * time.Minute
	collectionCacheTTL    = 30 * time.Minute
	personCacheTTL        = 30 * time.Minute
	listPageCacheTTL      = 5 * time.Minute
	searchPageCacheTTL    = 2 * time.Minute
)

type basicMediaDetailGateway interface {
	BasicMediaDetail(context.Context, string, int) (json.RawMessage, error)
}

type Gateway interface {
	SearchMulti(context.Context, string, int) (json.RawMessage, error)
	Trending(context.Context, string, string, int) (json.RawMessage, error)
	Discover(context.Context, string, string, *int, *int, int) (json.RawMessage, error)
	Genres(context.Context, string) (json.RawMessage, error)
	MediaDetail(context.Context, string, int) (json.RawMessage, error)
	CollectionDetail(context.Context, int) (json.RawMessage, error)
	SeasonDetail(context.Context, int, int) (json.RawMessage, error)
	PersonDetail(context.Context, int) (json.RawMessage, error)
	WatchProviders(context.Context, string, int, string) (json.RawMessage, error)
	FindByIMDbID(context.Context, string) (json.RawMessage, error)
	SearchTitle(context.Context, string, string, *int) (json.RawMessage, error)
}

type Service struct {
	gateway        Gateway
	communityStats CommunityStatsProvider
	mediaCache     MediaCacheRefresher

	genreCache       *ttlcache.Cache[map[int]string]
	watchCache       *ttlcache.Cache[json.RawMessage]
	detailCache      *ttlcache.Cache[json.RawMessage]
	basicDetailCache *ttlcache.Cache[json.RawMessage]
	seasonCache      *ttlcache.Cache[json.RawMessage]
	collectionCache  *ttlcache.Cache[json.RawMessage]
	personCache      *ttlcache.Cache[json.RawMessage]
	pageCache        *ttlcache.Cache[json.RawMessage]
	mediaSyncCache   *ttlcache.Cache[string]
	artworkSyncCache *ttlcache.Cache[artworkSyncEntry]
}

type Option func(*Service)

type CommunityStatsProvider interface {
	MediaCommunityStats(ctx context.Context, mediaType string, tmdbID int64, variant string) (CommunityStats, error)
	SeasonCommunityStats(ctx context.Context, mediaType string, tmdbID int64, variant string) (map[int]CommunityStats, error)
}

type CommunityStats struct {
	Rating10    *float64
	RatingCount int64
}

func WithCommunityStats(provider CommunityStatsProvider) Option {
	return func(service *Service) {
		service.communityStats = provider
	}
}

// MediaCacheRefresher keeps locally cached media rows in sync with what TMDB
// currently reports, so posters, titles, release dates, and metadata stay fresh.
type MediaCacheRefresher interface {
	SyncMedia(ctx context.Context, mediaType string, tmdbID int64, variant string, detail MediaDetail) error
	SyncMediaArtworkBatch(ctx context.Context, items []MediaArtworkSync) error
}

func WithMediaCacheRefresher(refresher MediaCacheRefresher) Option {
	return func(service *Service) {
		service.mediaCache = refresher
	}
}

func NewService(gateway Gateway, options ...Option) *Service {
	service := &Service{
		gateway:          gateway,
		genreCache:       ttlcache.New[map[int]string](8),
		watchCache:       ttlcache.New[json.RawMessage](256),
		detailCache:      ttlcache.New[json.RawMessage](384),
		basicDetailCache: ttlcache.New[json.RawMessage](384),
		seasonCache:      ttlcache.New[json.RawMessage](384),
		collectionCache:  ttlcache.New[json.RawMessage](128),
		personCache:      ttlcache.New[json.RawMessage](128),
		pageCache:        ttlcache.New[json.RawMessage](256),
		mediaSyncCache:   ttlcache.New[string](1024),
		artworkSyncCache: ttlcache.New[artworkSyncEntry](2048),
	}
	for _, option := range options {
		option(service)
	}
	return service
}

// SearchMulti searches TMDB with the literal query plus rule-based variants
// (abbreviation expansion, space collapsing) and re-ranks the merged first
// page by title similarity so near-miss queries still surface the right
// result. Later pages pass through the literal query untouched.
func (s *Service) SearchMulti(ctx context.Context, query string, page int) (PagedResponse[SearchResult], error) {
	variants := searchQueryVariants(query)
	primary, extra, err := s.fetchSearchPages(ctx, variants, page)
	if err != nil {
		return PagedResponse[SearchResult]{}, err
	}
	if page > 1 {
		response := pageOf(primary.Page, primary.TotalResults, primary.TotalPages, mapSearchItems(primary.Results))
		s.refreshCachedArtworkFromSearch(ctx, response.Content)
		return response, nil
	}

	queryForms := searchQueryForms(variants)
	ranked := rankSearchItems(mergeSearchItems(primary.Results, extra, queryForms), queryForms)
	ranked = limitVariantItems(ranked, primary.Results)

	pageNumber := primary.Page
	if pageNumber == 0 {
		pageNumber = 1
	}
	totalElements := primary.TotalResults
	if int64(len(ranked)) > totalElements {
		totalElements = int64(len(ranked))
	}
	totalPages := primary.TotalPages
	if totalPages < 1 && len(ranked) > 0 {
		totalPages = 1
	}
	response := pageOf(pageNumber, totalElements, totalPages, mapSearchItems(ranked))
	s.refreshCachedArtworkFromSearch(ctx, response.Content)
	return response, nil
}

func (s *Service) Trending(ctx context.Context, mediaType string, window string, page int) (PagedResponse[MediaSummary], error) {
	if err := validateMediaType(mediaType); err != nil {
		return PagedResponse[MediaSummary]{}, err
	}
	if window != "day" && window != "week" {
		return PagedResponse[MediaSummary]{}, InvalidRequestError{Message: "window must be day or week"}
	}
	cacheKey := "trending:" + mediaType + ":" + window + ":" + strconv.Itoa(page)
	payload, err := s.pageCache.GetOrLoad(ctx, cacheKey, listPageCacheTTL, func(loadCtx context.Context) (json.RawMessage, error) {
		return s.gateway.Trending(loadCtx, mediaType, window, page)
	})
	if err != nil {
		return PagedResponse[MediaSummary]{}, err
	}
	response, err := s.mapMediaPage(ctx, payload, mediaType)
	if err != nil {
		return PagedResponse[MediaSummary]{}, err
	}
	s.refreshCachedArtworkFromSummaries(ctx, response.Content)
	return response, nil
}

func (s *Service) Discover(ctx context.Context, mediaType string, sort string, genre *int, year *int, page int) (PagedResponse[MediaSummary], error) {
	if err := validateMediaType(mediaType); err != nil {
		return PagedResponse[MediaSummary]{}, err
	}
	genreKey := ""
	if genre != nil {
		genreKey = strconv.Itoa(*genre)
	}
	yearKey := ""
	if year != nil {
		yearKey = strconv.Itoa(*year)
	}
	cacheKey := "discover:" + mediaType + ":" + sort + ":" + genreKey + ":" + yearKey + ":" + strconv.Itoa(page)
	payload, err := s.pageCache.GetOrLoad(ctx, cacheKey, listPageCacheTTL, func(loadCtx context.Context) (json.RawMessage, error) {
		return s.gateway.Discover(loadCtx, mediaType, sort, genre, year, page)
	})
	if err != nil {
		return PagedResponse[MediaSummary]{}, err
	}
	response, err := s.mapMediaPage(ctx, payload, mediaType)
	if err != nil {
		return PagedResponse[MediaSummary]{}, err
	}
	s.refreshCachedArtworkFromSummaries(ctx, response.Content)
	return response, nil
}

func (s *Service) GenreID(ctx context.Context, mediaType string, genreName string) (int, bool, error) {
	if err := validateMediaType(mediaType); err != nil {
		return 0, false, err
	}
	genres, err := s.genreMap(ctx, mediaType)
	if err != nil {
		return 0, false, err
	}
	for id, name := range genres {
		if name == genreName {
			return id, true, nil
		}
	}
	return 0, false, nil
}

func (s *Service) MediaDetail(ctx context.Context, mediaType string, tmdbID int) (MediaDetail, error) {
	return s.mediaDetail(ctx, mediaType, tmdbID, true)
}

// MediaDetailWithoutCollection returns the full detail (including community
// stats, cast, overview, and seasons) without fetching franchise collection
// details for NextMovie. Used by crawler SEO renders that don't render NextMovie.
func (s *Service) MediaDetailWithoutCollection(ctx context.Context, mediaType string, tmdbID int) (MediaDetail, error) {
	return s.mediaDetail(ctx, mediaType, tmdbID, false)
}

// MediaMetadata returns lightweight TMDB metadata (title, status, release date,
// seasons, next_episode_to_air) without triggering community-stats DB queries,
// release-date DB writes, or franchise collection lookups. Reuses any already
// cached full detail before falling back to a minimal TMDB request.
func (s *Service) MediaMetadata(ctx context.Context, mediaType string, tmdbID int) (MediaDetail, error) {
	if err := validateMediaType(mediaType); err != nil {
		return MediaDetail{}, err
	}
	root, err := decodeJSON[tmdbMediaDetail](s.rawBasicMediaDetail(ctx, mediaType, tmdbID))
	if err != nil {
		return MediaDetail{}, err
	}
	return mapMediaDetail(root, mediaType), nil
}

func (s *Service) rawBasicMediaDetail(ctx context.Context, mediaType string, tmdbID int) (json.RawMessage, error) {
	cacheKey := mediaType + ":" + strconv.Itoa(tmdbID)
	if payload, ok := s.detailCache.Get(cacheKey); ok {
		return payload, nil
	}
	return s.basicDetailCache.GetOrLoad(ctx, cacheKey, detailCacheTTL, func(loadCtx context.Context) (json.RawMessage, error) {
		if basic, supportsBasic := s.gateway.(basicMediaDetailGateway); supportsBasic {
			return basic.BasicMediaDetail(loadCtx, mediaType, tmdbID)
		}
		return s.gateway.MediaDetail(loadCtx, mediaType, tmdbID)
	})
}

func (s *Service) mediaDetail(ctx context.Context, mediaType string, tmdbID int, includeNextMovie bool) (MediaDetail, error) {
	if err := validateMediaType(mediaType); err != nil {
		return MediaDetail{}, err
	}
	root, err := decodeJSON[tmdbMediaDetail](s.rawMediaDetail(ctx, mediaType, tmdbID))
	if err != nil {
		return MediaDetail{}, err
	}
	detail := mapMediaDetail(root, mediaType)

	var (
		statsErr  error
		nextMovie *MediaSummary
		wg        sync.WaitGroup
	)
	detailSnapshot := detail
	wg.Go(func() {
		s.refreshCachedMedia(ctx, mediaType, int64(tmdbID), "main", detailSnapshot)
		if mediaType == "tv" {
			if specialsDetail, ok := mapSpecialsDetail(root); ok {
				s.refreshCachedMedia(ctx, "tv", int64(tmdbID), "specials", specialsDetail)
			}
		}
	})
	wg.Go(func() {
		statsErr = s.applyCommunityStats(ctx, &detail, int64(tmdbID), "main")
	})
	if includeNextMovie && mediaType == "movie" && root.BelongsToCollection.ID != 0 {
		wg.Go(func() {
			nextMovie = s.nextLaterMovie(ctx, root)
		})
	}
	wg.Wait()
	if statsErr != nil {
		return MediaDetail{}, statsErr
	}
	detail.NextMovie = nextMovie
	return detail, nil
}

func (s *Service) rawMediaDetail(ctx context.Context, mediaType string, tmdbID int) (json.RawMessage, error) {
	cacheKey := mediaType + ":" + strconv.Itoa(tmdbID)
	return s.detailCache.GetOrLoad(ctx, cacheKey, detailCacheTTL, func(loadCtx context.Context) (json.RawMessage, error) {
		return s.gateway.MediaDetail(loadCtx, mediaType, tmdbID)
	})
}

func (s *Service) SpecialsDetail(ctx context.Context, tmdbID int) (MediaDetail, error) {
	root, err := decodeJSON[tmdbMediaDetail](s.rawMediaDetail(ctx, "tv", tmdbID))
	if err != nil {
		return MediaDetail{}, err
	}
	detail, ok := mapSpecialsDetail(root)
	if !ok {
		return MediaDetail{}, NotFoundError{Resource: "Specials"}
	}
	var (
		statsErr error
		wg       sync.WaitGroup
	)
	detailSnapshot := detail
	wg.Go(func() {
		s.refreshCachedMedia(ctx, "tv", int64(tmdbID), "specials", detailSnapshot)
	})
	wg.Go(func() {
		statsErr = s.applyCommunityStats(ctx, &detail, int64(tmdbID), "specials")
	})
	wg.Wait()
	if statsErr != nil {
		return MediaDetail{}, statsErr
	}
	return detail, nil
}

// SpecialsParentTitle undoes the suffix mapSpecialsDetail adds to a show's title.
func SpecialsParentTitle(variant string, title string) *string {
	parent, ok := strings.CutSuffix(title, ": Specials")
	if variant != "specials" || !ok {
		return nil
	}
	return &parent
}

func mapSpecialsDetail(root tmdbMediaDetail) (MediaDetail, bool) {
	special := specialSeason(root.Seasons)
	if special == nil {
		return MediaDetail{}, false
	}
	parentTitle := mediaDetailTitle(root, "tv")
	title := parentTitle + ": Specials"
	posterPath := special.PosterPath
	if posterPath == nil {
		posterPath = stringPointer(root.PosterPath)
	}
	rating := special.Rating10
	if rating == nil {
		rating = root.VoteAverage
	}
	return MediaDetail{
		ID:                root.ID,
		MediaType:         "tv",
		Title:             title,
		OriginalTitle:     stringPointer(title),
		Overview:          stringPointer(root.Overview),
		Status:            stringPointer(root.Status),
		ReleaseDate:       special.AirDate,
		ReleaseYear:       yearFromPointerDate(special.AirDate),
		Genres:            names(root.Genres),
		Runtime:           new(episodeRuntime(root)),
		SeasonCount:       new(1),
		EpisodeCount:      new(special.EpisodeCount),
		NetworkOrStudio:   stringPointer(firstName(root.Networks)),
		Country:           stringPointer(firstString(root.OriginCountry)),
		Certification:     stringPointer(tvCertification(root.ContentRatings.Results)),
		PosterPath:        posterPath,
		BackdropPath:      stringPointer(root.BackdropPath),
		Rating10:          rating,
		CommunityScore100: communityScore100(rating),
		VoteCount:         root.VoteCount,
		Adult:             root.Adult,
		Directors:         mediaDirectors(root.Credits.Crew),
		Cast:              mediaCast(root.Credits.Cast),
		Tags:              mediaTags(root.Keywords, "tv"),
		Seasons:           []MediaSeason{*special},
		MediaVariant:      "specials",
		ParentTitle:       stringPointer(parentTitle),
	}, true
}

func (s *Service) SeasonEpisodes(ctx context.Context, mediaType string, tmdbID int, seasonNumber int) ([]SeasonEpisode, error) {
	if mediaType != "tv" {
		return nil, InvalidRequestError{Message: "Episodes are only available for TV media"}
	}
	root, err := s.seasonDetail(ctx, tmdbID, seasonNumber)
	if err != nil {
		return nil, err
	}
	episodes := make([]SeasonEpisode, 0, len(root.Episodes))
	for _, item := range root.Episodes {
		episodes = append(episodes, SeasonEpisode{
			ID:            item.ID,
			EpisodeNumber: item.EpisodeNumber,
			Title:         item.Name,
			AirDate:       stringPointer(item.AirDate),
			Runtime:       new(item.Runtime),
			Rating10:      item.VoteAverage,
			StillPath:     stringPointer(item.StillPath),
			EpisodeType:   stringPointer(item.EpisodeType),
		})
	}
	return episodes, nil
}

func (s *Service) SeasonEpisode(ctx context.Context, mediaType string, tmdbID int, seasonNumber int, episodeNumber int) (EpisodeDetail, error) {
	if mediaType != "tv" {
		return EpisodeDetail{}, InvalidRequestError{Message: "Episodes are only available for TV media"}
	}
	root, err := s.seasonDetail(ctx, tmdbID, seasonNumber)
	if err != nil {
		return EpisodeDetail{}, err
	}
	for _, item := range root.Episodes {
		if item.EpisodeNumber == episodeNumber {
			return EpisodeDetail{
				ID:            item.ID,
				SeasonNumber:  seasonNumber,
				EpisodeNumber: item.EpisodeNumber,
				Title:         item.Name,
				Overview:      stringPointer(item.Overview),
				AirDate:       stringPointer(item.AirDate),
				Runtime:       new(item.Runtime),
				Rating10:      item.VoteAverage,
				StillPath:     stringPointer(item.StillPath),
				EpisodeType:   stringPointer(item.EpisodeType),
			}, nil
		}
	}
	return EpisodeDetail{}, NotFoundError{Resource: "Episode"}
}

func (s *Service) PersonDetail(ctx context.Context, personID int) (PersonDetail, error) {
	cacheKey := strconv.Itoa(personID)
	root, err := decodeJSON[tmdbPersonDetail](s.personCache.GetOrLoad(ctx, cacheKey, personCacheTTL, func(loadCtx context.Context) (json.RawMessage, error) {
		return s.gateway.PersonDetail(loadCtx, personID)
	}))
	if err != nil {
		return PersonDetail{}, err
	}
	credits := personCombinedCredits(root)
	return PersonDetail{
		ID:                 root.ID,
		Name:               root.Name,
		ProfilePath:        stringPointer(root.ProfilePath),
		KnownForDepartment: stringPointer(root.KnownForDepartment),
		Biography:          stringPointer(root.Biography),
		CombinedCredits:    credits,
	}, nil
}

func (s *Service) seasonDetail(ctx context.Context, tmdbID int, seasonNumber int) (tmdbSeasonDetail, error) {
	cacheKey := strconv.Itoa(tmdbID) + ":" + strconv.Itoa(seasonNumber)
	return decodeJSON[tmdbSeasonDetail](s.seasonCache.GetOrLoad(ctx, cacheKey, detailCacheTTL, func(loadCtx context.Context) (json.RawMessage, error) {
		return s.gateway.SeasonDetail(loadCtx, tmdbID, seasonNumber)
	}))
}

func decodeJSON[T any](payload json.RawMessage, err error) (T, error) {
	var value T
	if err != nil {
		return value, err
	}
	err = json.Unmarshal(payload, &value)
	return value, err
}

func (s *Service) mapMediaPage(ctx context.Context, payload json.RawMessage, defaultMediaType string) (PagedResponse[MediaSummary], error) {
	var root tmdbPage[tmdbMediaItem]
	if err := json.Unmarshal(payload, &root); err != nil {
		return PagedResponse[MediaSummary]{}, err
	}
	genres, err := s.genreMap(ctx, defaultMediaType)
	if err != nil {
		return PagedResponse[MediaSummary]{}, err
	}
	results := make([]MediaSummary, 0, len(root.Results))
	for _, item := range root.Results {
		mediaType := item.MediaType
		if mediaType == "" {
			mediaType = defaultMediaType
		}
		results = append(results, mediaSummary(item, mediaType, genres))
	}
	return pageOf(root.Page, root.TotalResults, root.TotalPages, results), nil
}

func (s *Service) genreMap(ctx context.Context, mediaType string) (map[int]string, error) {
	return s.genreCache.GetOrLoad(ctx, mediaType, genreCacheTTL, func(loadCtx context.Context) (map[int]string, error) {
		payload, err := s.gateway.Genres(loadCtx, mediaType)
		if err != nil {
			return nil, err
		}
		var root struct {
			Genres []struct {
				ID   int    `json:"id"`
				Name string `json:"name"`
			} `json:"genres"`
		}
		if err := json.Unmarshal(payload, &root); err != nil {
			return nil, err
		}
		genres := make(map[int]string, len(root.Genres))
		for _, genre := range root.Genres {
			if genre.ID != 0 && genre.Name != "" {
				genres[genre.ID] = genre.Name
			}
		}
		return genres, nil
	})
}

type tmdbPage[T any] struct {
	Page         int   `json:"page"`
	TotalPages   int   `json:"total_pages"`
	TotalResults int64 `json:"total_results"`
	Results      []T   `json:"results"`
}

type tmdbSearchItem struct {
	tmdbMediaItem
	ProfilePath        string   `json:"profile_path"`
	Popularity         *float64 `json:"popularity"`
	KnownForDepartment string   `json:"known_for_department"`
}

type tmdbMediaItem struct {
	ID           int      `json:"id"`
	MediaType    string   `json:"media_type"`
	Title        string   `json:"title"`
	Name         string   `json:"name"`
	ReleaseDate  string   `json:"release_date"`
	FirstAirDate string   `json:"first_air_date"`
	PosterPath   string   `json:"poster_path"`
	BackdropPath string   `json:"backdrop_path"`
	GenreIDs     []int    `json:"genre_ids"`
	VoteAverage  *float64 `json:"vote_average"`
	VoteCount    *int     `json:"vote_count"`
}

type tmdbMediaDetail struct {
	ID                  int        `json:"id"`
	Title               string     `json:"title"`
	Name                string     `json:"name"`
	OriginalTitle       string     `json:"original_title"`
	OriginalName        string     `json:"original_name"`
	Overview            string     `json:"overview"`
	Status              string     `json:"status"`
	ReleaseDate         string     `json:"release_date"`
	FirstAirDate        string     `json:"first_air_date"`
	Genres              []tmdbName `json:"genres"`
	Runtime             int        `json:"runtime"`
	EpisodeRunTime      []int      `json:"episode_run_time"`
	NumberOfSeasons     int        `json:"number_of_seasons"`
	NumberOfEpisodes    int        `json:"number_of_episodes"`
	PosterPath          string     `json:"poster_path"`
	BackdropPath        string     `json:"backdrop_path"`
	VoteAverage         *float64   `json:"vote_average"`
	VoteCount           *int       `json:"vote_count"`
	Adult               bool       `json:"adult"`
	ProductionCompanies []tmdbName `json:"production_companies"`
	ProductionCountries []tmdbName `json:"production_countries"`
	Networks            []tmdbName `json:"networks"`
	OriginCountry       []string   `json:"origin_country"`
	ReleaseDates        struct {
		Results []tmdbMovieCertification `json:"results"`
	} `json:"release_dates"`
	ContentRatings struct {
		Results []tmdbTVCertification `json:"results"`
	} `json:"content_ratings"`
	Credits struct {
		Cast []tmdbCast `json:"cast"`
		Crew []tmdbCrew `json:"crew"`
	} `json:"credits"`
	Keywords struct {
		Keywords []tmdbName `json:"keywords"`
		Results  []tmdbName `json:"results"`
	} `json:"keywords"`
	LastEpisodeToAir struct {
		Runtime int `json:"runtime"`
	} `json:"last_episode_to_air"`
	NextEpisodeToAir    *tmdbNextEpisode `json:"next_episode_to_air"`
	Seasons             []tmdbSeason     `json:"seasons"`
	BelongsToCollection struct {
		ID int `json:"id"`
	} `json:"belongs_to_collection"`
}

type tmdbNextEpisode struct {
	SeasonNumber  int    `json:"season_number"`
	EpisodeNumber int    `json:"episode_number"`
	AirDate       string `json:"air_date"`
}

type tmdbName struct {
	Name string `json:"name"`
}

type tmdbCast struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Character   string `json:"character"`
	ProfilePath string `json:"profile_path"`
}

type tmdbCrew struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Job         string `json:"job"`
	ProfilePath string `json:"profile_path"`
}

type tmdbSeason struct {
	SeasonNumber int      `json:"season_number"`
	Name         string   `json:"name"`
	EpisodeCount int      `json:"episode_count"`
	PosterPath   string   `json:"poster_path"`
	VoteAverage  *float64 `json:"vote_average"`
	AirDate      string   `json:"air_date"`
}

type tmdbMovieCertification struct {
	Country     string `json:"iso_3166_1"`
	ReleaseDate []struct {
		Certification string `json:"certification"`
	} `json:"release_dates"`
}

type tmdbTVCertification struct {
	Country string `json:"iso_3166_1"`
	Rating  string `json:"rating"`
}

type tmdbSeasonDetail struct {
	Episodes []tmdbEpisode `json:"episodes"`
}

type tmdbEpisode struct {
	ID            int      `json:"id"`
	EpisodeNumber int      `json:"episode_number"`
	Name          string   `json:"name"`
	Overview      string   `json:"overview"`
	AirDate       string   `json:"air_date"`
	Runtime       int      `json:"runtime"`
	VoteAverage   *float64 `json:"vote_average"`
	StillPath     string   `json:"still_path"`
	EpisodeType   string   `json:"episode_type"`
}

type tmdbPersonDetail struct {
	ID                 int    `json:"id"`
	Name               string `json:"name"`
	ProfilePath        string `json:"profile_path"`
	KnownForDepartment string `json:"known_for_department"`
	Biography          string `json:"biography"`
	CombinedCredits    struct {
		Cast []tmdbMediaItem  `json:"cast"`
		Crew []tmdbPersonCrew `json:"crew"`
	} `json:"combined_credits"`
}

type tmdbPersonCrew struct {
	tmdbMediaItem
	Job string `json:"job"`
}

type tmdbCollectionDetail struct {
	Parts []tmdbMediaItem `json:"parts"`
}

func pageOf[T any](page int, totalElements int64, totalPages int, content []T) PagedResponse[T] {
	return PagedResponse[T]{
		Content:       content,
		Page:          page,
		Size:          len(content),
		TotalElements: totalElements,
		TotalPages:    totalPages,
		Last:          page >= totalPages,
	}
}

func mediaSummary(item tmdbMediaItem, mediaType string, genres map[int]string) MediaSummary {
	return MediaSummary{
		ID:                item.ID,
		MediaType:         mediaType,
		Title:             mediaItemTitle(item, mediaType),
		ReleaseYear:       mediaItemReleaseYear(item, mediaType),
		PosterPath:        stringPointer(item.PosterPath),
		BackdropPath:      stringPointer(item.BackdropPath),
		GenreNames:        genreNames(item.GenreIDs, genres),
		Rating10:          item.VoteAverage,
		CommunityScore100: communityScore100(item.VoteAverage),
		VoteCount:         item.VoteCount,
		MediaVariant:      "main",
	}
}

func mapMediaDetail(root tmdbMediaDetail, mediaType string) MediaDetail {
	releaseDate := root.ReleaseDate
	originalTitle := root.OriginalTitle
	runtime := root.Runtime
	seasonCount := 0
	episodeCount := 1
	networkOrStudio := firstName(root.ProductionCompanies)
	country := firstName(root.ProductionCountries)
	certification := movieCertification(root.ReleaseDates.Results)
	if mediaType == "tv" {
		releaseDate = root.FirstAirDate
		originalTitle = root.OriginalName
		runtime = episodeRuntime(root)
		seasonCount = root.NumberOfSeasons
		episodeCount = root.NumberOfEpisodes
		networkOrStudio = firstName(root.Networks)
		country = firstString(root.OriginCountry)
		certification = tvCertification(root.ContentRatings.Results)
	}
	return MediaDetail{
		ID:                root.ID,
		MediaType:         mediaType,
		Title:             mediaDetailTitle(root, mediaType),
		OriginalTitle:     stringPointer(originalTitle),
		Overview:          stringPointer(root.Overview),
		Status:            stringPointer(root.Status),
		ReleaseDate:       stringPointer(releaseDate),
		ReleaseYear:       yearFromDate(releaseDate),
		Genres:            names(root.Genres),
		Runtime:           new(runtime),
		SeasonCount:       new(seasonCount),
		EpisodeCount:      new(episodeCount),
		NetworkOrStudio:   stringPointer(networkOrStudio),
		Country:           stringPointer(country),
		Certification:     stringPointer(certification),
		PosterPath:        stringPointer(root.PosterPath),
		BackdropPath:      stringPointer(root.BackdropPath),
		Rating10:          root.VoteAverage,
		CommunityScore100: communityScore100(root.VoteAverage),
		VoteCount:         root.VoteCount,
		Adult:             root.Adult,
		Directors:         mediaDirectors(root.Credits.Crew),
		Cast:              mediaCast(root.Credits.Cast),
		Tags:              mediaTags(root.Keywords, mediaType),
		Seasons:           mediaSeasons(root.Seasons),
		MediaVariant:      "main",
		Specials:          specialSeason(root.Seasons),
		NextEpisodeToAir:  nextEpisodeToAir(root.NextEpisodeToAir),
	}
}

func (s *Service) applyCommunityStats(ctx context.Context, detail *MediaDetail, tmdbID int64, variant string) error {
	if s.communityStats == nil {
		return nil
	}
	if detail.MediaType != "tv" {
		stats, err := s.communityStats.MediaCommunityStats(ctx, detail.MediaType, tmdbID, variant)
		if err != nil {
			return err
		}
		detail.CommunityRating10 = stats.Rating10
		detail.CommunityRatingCount = stats.RatingCount
		return nil
	}
	var (
		stats       CommunityStats
		statsErr    error
		seasonStats map[int]CommunityStats
		seasonErr   error
		wg          sync.WaitGroup
	)
	wg.Go(func() {
		stats, statsErr = s.communityStats.MediaCommunityStats(ctx, detail.MediaType, tmdbID, variant)
	})
	wg.Go(func() {
		seasonStats, seasonErr = s.communityStats.SeasonCommunityStats(ctx, detail.MediaType, tmdbID, variant)
	})
	wg.Wait()
	if statsErr != nil {
		return statsErr
	}
	if seasonErr != nil {
		return seasonErr
	}
	detail.CommunityRating10 = stats.Rating10
	detail.CommunityRatingCount = stats.RatingCount
	for index := range detail.Seasons {
		if stats, ok := seasonStats[detail.Seasons[index].SeasonNumber]; ok {
			detail.Seasons[index].CommunityRating10 = stats.Rating10
			detail.Seasons[index].CommunityRatingCount = stats.RatingCount
		}
	}
	if detail.Specials != nil {
		if stats, ok := seasonStats[detail.Specials.SeasonNumber]; ok {
			detail.Specials.CommunityRating10 = stats.Rating10
			detail.Specials.CommunityRatingCount = stats.RatingCount
		}
	}
	return nil
}

func nextEpisodeToAir(next *tmdbNextEpisode) *NextEpisodeToAir {
	if next == nil || next.SeasonNumber <= 0 || next.EpisodeNumber <= 0 {
		return nil
	}
	return &NextEpisodeToAir{
		SeasonNumber:  next.SeasonNumber,
		EpisodeNumber: next.EpisodeNumber,
		AirDate:       stringPointer(next.AirDate),
	}
}

func (s *Service) nextLaterMovie(ctx context.Context, movie tmdbMediaDetail) *MediaSummary {
	currentReleaseDate := parseDate(movie.ReleaseDate)
	if movie.ID == 0 || movie.BelongsToCollection.ID == 0 || currentReleaseDate == nil {
		return nil
	}
	cacheKey := strconv.Itoa(movie.BelongsToCollection.ID)
	collection, err := decodeJSON[tmdbCollectionDetail](s.collectionCache.GetOrLoad(ctx, cacheKey, collectionCacheTTL, func(loadCtx context.Context) (json.RawMessage, error) {
		return s.gateway.CollectionDetail(loadCtx, movie.BelongsToCollection.ID)
	}))
	if err != nil {
		return nil
	}
	var next *tmdbMediaItem
	var nextDate *time.Time
	for index := range collection.Parts {
		part := &collection.Parts[index]
		if part.ID == 0 || part.ID == movie.ID {
			continue
		}
		partDate := parseDate(part.ReleaseDate)
		if partDate == nil || !partDate.After(*currentReleaseDate) {
			continue
		}
		if nextDate == nil || partDate.Before(*nextDate) {
			next = part
			nextDate = partDate
		}
	}
	if next == nil {
		return nil
	}
	summary := mediaSummary(*next, "movie", map[int]string{})
	return &summary
}

func mediaDetailTitle(root tmdbMediaDetail, mediaType string) string {
	if mediaType == "movie" {
		return root.Title
	}
	return root.Name
}

func names(items []tmdbName) []string {
	values := make([]string, 0, len(items))
	for _, item := range items {
		if item.Name != "" {
			values = append(values, item.Name)
		}
	}
	return values
}

func mediaDirectors(items []tmdbCrew) []MediaDirector {
	directors := make([]MediaDirector, 0)
	seenIDs := make(map[int]struct{})
	seenNames := make(map[string]struct{})
	for _, item := range items {
		if !strings.EqualFold(strings.TrimSpace(item.Job), "Director") {
			continue
		}
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		if item.ID > 0 {
			if _, ok := seenIDs[item.ID]; ok {
				continue
			}
			seenIDs[item.ID] = struct{}{}
		} else {
			key := strings.ToLower(name)
			if _, ok := seenNames[key]; ok {
				continue
			}
			seenNames[key] = struct{}{}
		}
		directors = append(directors, MediaDirector{
			ID:          item.ID,
			Name:        name,
			ProfilePath: stringPointer(item.ProfilePath),
		})
		if len(directors) >= 12 {
			break
		}
	}
	return directors
}

func personCombinedCredits(root tmdbPersonDetail) []PersonCredit {
	credits := make([]PersonCredit, 0, len(root.CombinedCredits.Cast)+len(root.CombinedCredits.Crew))
	seen := make(map[string]struct{})
	appendItem := func(item tmdbMediaItem) {
		if item.MediaType != "movie" && item.MediaType != "tv" {
			return
		}
		key := item.MediaType + ":" + strconv.Itoa(item.ID)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		credits = append(credits, PersonCredit{
			ID:                item.ID,
			MediaType:         item.MediaType,
			Title:             mediaItemTitle(item, item.MediaType),
			ReleaseYear:       mediaItemReleaseYear(item, item.MediaType),
			PosterPath:        stringPointer(item.PosterPath),
			Rating10:          item.VoteAverage,
			CommunityScore100: communityScore100(item.VoteAverage),
		})
	}
	appendDirected := func() {
		for _, item := range root.CombinedCredits.Crew {
			if !strings.EqualFold(strings.TrimSpace(item.Job), "Director") {
				continue
			}
			appendItem(item.tmdbMediaItem)
		}
	}
	appendCast := func() {
		for _, item := range root.CombinedCredits.Cast {
			appendItem(item)
		}
	}
	if strings.EqualFold(strings.TrimSpace(root.KnownForDepartment), "Directing") {
		appendDirected()
		appendCast()
	} else {
		appendCast()
		appendDirected()
	}
	return credits
}

func mediaCast(items []tmdbCast) []MediaCast {
	cast := make([]MediaCast, 0, min(len(items), 12))
	for _, item := range items[:min(len(items), 12)] {
		cast = append(cast, MediaCast{
			ID:          item.ID,
			Name:        item.Name,
			Character:   stringPointer(item.Character),
			ProfilePath: stringPointer(item.ProfilePath),
		})
	}
	return cast
}

func mediaTags(keywords struct {
	Keywords []tmdbName `json:"keywords"`
	Results  []tmdbName `json:"results"`
}, mediaType string) []string {
	if mediaType == "movie" {
		return names(keywords.Keywords)
	}
	return names(keywords.Results)
}

func mediaSeasons(items []tmdbSeason) []MediaSeason {
	seasons := make([]MediaSeason, 0, len(items))
	for _, item := range items {
		if item.SeasonNumber <= 0 {
			continue
		}
		seasons = append(seasons, mediaSeason(item))
	}
	return seasons
}

func specialSeason(items []tmdbSeason) *MediaSeason {
	for _, item := range items {
		if item.SeasonNumber == 0 {
			season := mediaSeason(item)
			return &season
		}
	}
	return nil
}

func mediaSeason(item tmdbSeason) MediaSeason {
	return MediaSeason{
		SeasonNumber: item.SeasonNumber,
		Name:         item.Name,
		EpisodeCount: item.EpisodeCount,
		PosterPath:   stringPointer(item.PosterPath),
		Rating10:     seasonRating10(item.VoteAverage),
		AirDate:      stringPointer(item.AirDate),
	}
}

func movieCertification(items []tmdbMovieCertification) string {
	if value := firstMovieCertification(items, "US"); value != "" {
		return value
	}
	for _, item := range items {
		for _, releaseDate := range item.ReleaseDate {
			if releaseDate.Certification != "" {
				return releaseDate.Certification
			}
		}
	}
	return ""
}

func firstMovieCertification(items []tmdbMovieCertification, country string) string {
	for _, item := range items {
		if item.Country != country {
			continue
		}
		for _, releaseDate := range item.ReleaseDate {
			if releaseDate.Certification != "" {
				return releaseDate.Certification
			}
		}
	}
	return ""
}

func tvCertification(items []tmdbTVCertification) string {
	if value := firstTVCertification(items, "US"); value != "" {
		return value
	}
	for _, item := range items {
		if item.Rating != "" {
			return item.Rating
		}
	}
	return ""
}

func firstTVCertification(items []tmdbTVCertification, country string) string {
	for _, item := range items {
		if item.Country == country && item.Rating != "" {
			return item.Rating
		}
	}
	return ""
}

func firstName(items []tmdbName) string {
	for _, item := range items {
		if item.Name != "" {
			return item.Name
		}
	}
	return ""
}

func firstString(items []string) string {
	if len(items) == 0 {
		return ""
	}
	return items[0]
}

// episodeRuntime falls back to the latest episode because TMDB leaves
// episode_run_time empty for most shows.
func episodeRuntime(root tmdbMediaDetail) int {
	if len(root.EpisodeRunTime) > 0 {
		return root.EpisodeRunTime[0]
	}
	return root.LastEpisodeToAir.Runtime
}

func mediaItemTitle(item tmdbMediaItem, mediaType string) string {
	if mediaType == "movie" {
		return item.Title
	}
	return item.Name
}

func mediaItemReleaseYear(item tmdbMediaItem, mediaType string) *int {
	date := item.ReleaseDate
	if mediaType == "tv" {
		date = item.FirstAirDate
	}
	return yearFromDate(date)
}

func parseDate(value string) *time.Time {
	if value == "" {
		return nil
	}
	parsed, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return nil
	}
	return &parsed
}

func yearFromDate(date string) *int {
	if len(date) < 4 {
		return nil
	}
	year, err := strconv.Atoi(date[:4])
	if err != nil {
		return nil
	}
	return &year
}

func yearFromPointerDate(date *string) *int {
	if date == nil {
		return nil
	}
	return yearFromDate(*date)
}

func genreNames(ids []int, genres map[int]string) []string {
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if name := genres[id]; name != "" {
			names = append(names, name)
		}
	}
	return names
}

func validateMediaType(mediaType string) error {
	if mediaType != "movie" && mediaType != "tv" {
		return InvalidRequestError{Message: "mediaType must be movie or tv"}
	}
	return nil
}

func communityScore100(rating *float64) *int {
	if rating == nil {
		return nil
	}
	score := int(math.Round(*rating * 10))
	return &score
}

func seasonRating10(rating *float64) *float64 {
	if rating == nil || *rating <= 0 {
		return nil
	}
	return rating
}

func stringPointer(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
