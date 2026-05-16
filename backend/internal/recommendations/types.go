package recommendations

import "time"

type BrowseResponse struct {
	GeneratedAt            string               `json:"generatedAt"`
	RecommendedForYou      []RecommendationItem `json:"recommendedForYou"`
	PeopleYouFollowWatched []RecommendationItem `json:"peopleYouFollowWatched"`
}

type RecommendationItem struct {
	ID                int      `json:"id"`
	MediaType         string   `json:"mediaType"`
	Title             string   `json:"title"`
	ReleaseYear       *int     `json:"releaseYear"`
	PosterPath        *string  `json:"posterPath"`
	BackdropPath      *string  `json:"backdropPath"`
	GenreNames        []string `json:"genreNames"`
	Rating10          *float64 `json:"rating10"`
	CommunityScore100 *int     `json:"communityScore100"`
	VoteCount         *int     `json:"voteCount"`
	Reason            string   `json:"reason"`
	SourceCount       int      `json:"sourceCount"`
	ReasonCode        *string  `json:"reasonCode"`
	SourceTypes       []string `json:"sourceTypes"`
	Exploration       bool     `json:"exploration"`
}

type CachedRun struct {
	GeneratedAt       time.Time
	ExpiresAt         time.Time
	TasteFingerprint  string
	FollowFingerprint string
}

type CacheItem struct {
	Section  string
	Rank     int
	Response RecommendationItem
	Score    float64
	Metadata map[string]any
}

type RecommendationEventRequest struct {
	EventType    string         `json:"eventType"`
	MediaType    string         `json:"mediaType"`
	MediaVariant *string        `json:"mediaVariant"`
	TMDBID       *int64         `json:"tmdbId"`
	Section      *string        `json:"section"`
	Rank         *int           `json:"rank"`
	ReasonCode   *string        `json:"reasonCode"`
	RequestID    *string        `json:"requestId"`
	Metadata     map[string]any `json:"metadata"`
}

type RecommendationEvent struct {
	EventType    string
	MediaType    string
	MediaVariant string
	TMDBID       int64
	Section      *string
	Rank         *int
	ReasonCode   *string
	RequestID    *string
	Metadata     map[string]any
}

type RecommendationEventSignal struct {
	EventType  string
	MediaType  string
	TMDBID     int64
	Section    *string
	Rank       *int
	ReasonCode *string
	CreatedAt  time.Time
}

type MediaKey struct {
	MediaType string
	TMDBID    int64
}

type TasteItem struct {
	Genres   []string
	Status   string
	Score    *float64
	Favorite bool
}

type CandidateItem struct {
	MediaType         string
	TMDBID            int64
	Title             string
	ReleaseYear       *int
	PosterPath        *string
	BackdropPath      *string
	GenreNames        []string
	Rating10          *float64
	CommunityScore100 *int
	VoteCount         *int
}

type CollaborativeCandidate struct {
	Item            CandidateItem
	SimilarityScore float64
	CoUserCount     int
}

type SocialSource struct {
	UserID   string
	Username string
}

type SocialCandidate struct {
	Item             CandidateItem
	Sources          []SocialSource
	AverageScore     *float64
	AnyFavorite      bool
	LastInteractedAt *time.Time
}
