package library

import "time"

type UpsertItemRequest struct {
	Status      *string  `json:"status"`
	Score       *float64 `json:"score"`
	StartedAt   *string  `json:"startedAt"`
	CompletedAt *string  `json:"completedAt"`
	Rewatches   *int     `json:"rewatches"`
}

type ItemResponse struct {
	MediaType    string   `json:"mediaType"`
	TMDBID       int64    `json:"tmdbId"`
	Status       *string  `json:"status"`
	Favorite     bool     `json:"favorite"`
	Score        *float64 `json:"score"`
	StartedAt    *string  `json:"startedAt"`
	CompletedAt  *string  `json:"completedAt"`
	Rewatches    int      `json:"rewatches"`
	MediaVariant string   `json:"mediaVariant"`
}

type FavoriteResponse struct {
	MediaType    string `json:"mediaType"`
	TMDBID       int64  `json:"tmdbId"`
	Favorite     bool   `json:"favorite"`
	MediaVariant string `json:"mediaVariant"`
}

type FollowingStatusResponse struct {
	UserID    string  `json:"userId"`
	Username  string  `json:"username"`
	AvatarURL *string `json:"avatarUrl"`
	Status    string  `json:"status"`
}

type EpisodeProgressRequest struct {
	Watched bool `json:"watched"`
}

type EpisodeProgressChange struct {
	EpisodeNumber int  `json:"episodeNumber"`
	Watched       bool `json:"watched"`
}

type EpisodeProgressBatchRequest struct {
	Changes []EpisodeProgressChange `json:"changes"`
}

type EpisodeProgressItem struct {
	EpisodeNumber int  `json:"episodeNumber"`
	Watched       bool `json:"watched"`
}

type EpisodeProgressResponse struct {
	MediaType    string                `json:"mediaType"`
	TMDBID       int64                 `json:"tmdbId"`
	SeasonNumber int                   `json:"seasonNumber"`
	Episodes     []EpisodeProgressItem `json:"episodes"`
}

type EpisodeProgressEntry struct {
	MediaType     string `json:"mediaType"`
	TMDBID        int64  `json:"tmdbId"`
	SeasonNumber  int    `json:"seasonNumber"`
	EpisodeNumber int    `json:"episodeNumber"`
	Watched       bool   `json:"watched"`
}

type EpisodeProgressBatchResponse struct {
	MediaType              string                 `json:"mediaType"`
	TMDBID                 int64                  `json:"tmdbId"`
	SeasonNumber           int                    `json:"seasonNumber"`
	Accepted               []EpisodeProgressEntry `json:"accepted"`
	RejectedEpisodeNumbers []int                  `json:"rejectedEpisodeNumbers"`
	SeasonCompleted        bool                   `json:"seasonCompleted"`
	ActivitySummary        *string                `json:"activitySummary"`
}

type SeasonEntryRequest struct {
	Status      *string  `json:"status"`
	Score       *float64 `json:"score"`
	Rewatches   *int     `json:"rewatches"`
	StartedAt   *string  `json:"startedAt"`
	CompletedAt *string  `json:"completedAt"`
}

type SeasonEntryResponse struct {
	MediaType           string   `json:"mediaType"`
	TMDBID              int64    `json:"tmdbId"`
	SeasonNumber        int      `json:"seasonNumber"`
	Status              *string  `json:"status"`
	Score               *float64 `json:"score"`
	WatchedEpisodeCount int      `json:"watchedEpisodeCount"`
	TotalEpisodeCount   *int     `json:"totalEpisodeCount"`
	IsCompleted         bool     `json:"isCompleted"`
	StartedAt           *string  `json:"startedAt"`
	CompletedAt         *string  `json:"completedAt"`
	Rewatches           int      `json:"rewatches"`
}

type NextEpisodeInfoResponse struct {
	CanAdvance  bool             `json:"canAdvance"`
	NextEpisode *EpisodePosition `json:"nextEpisode"`
	LastWatched *EpisodePosition `json:"lastWatched"`
}

type EpisodePosition struct {
	SeasonNumber  int `json:"seasonNumber"`
	EpisodeNumber int `json:"episodeNumber"`
}

type RewatchPassResponse struct {
	MediaType     string  `json:"mediaType"`
	TMDBID        int64   `json:"tmdbId"`
	Scope         string  `json:"scope"`
	SeasonNumber  *int    `json:"seasonNumber"`
	Status        string  `json:"status"`
	StartedAt     *string `json:"startedAt"`
	CompletedAt   *string `json:"completedAt"`
	Rewatches     int     `json:"rewatches"`
	ShowRewatches int     `json:"showRewatches"`
}

type RewatchProgressResponse struct {
	MediaType       string                `json:"mediaType"`
	TMDBID          int64                 `json:"tmdbId"`
	SeasonNumber    int                   `json:"seasonNumber"`
	Status          *string               `json:"status"`
	StartedAt       *string               `json:"startedAt"`
	CompletedAt     *string               `json:"completedAt"`
	SeasonRewatches int                   `json:"seasonRewatches"`
	ShowRewatches   int                   `json:"showRewatches"`
	Episodes        []EpisodeProgressItem `json:"episodes"`
}

type RewatchEpisodeProgressEntry struct {
	MediaType       string `json:"mediaType"`
	TMDBID          int64  `json:"tmdbId"`
	SeasonNumber    int    `json:"seasonNumber"`
	EpisodeNumber   int    `json:"episodeNumber"`
	Watched         bool   `json:"watched"`
	PassCompleted   bool   `json:"passCompleted"`
	SeasonRewatches int    `json:"seasonRewatches"`
	ShowRewatches   int    `json:"showRewatches"`
}

type RewatchEpisodeProgressBatchResponse struct {
	MediaType              string                        `json:"mediaType"`
	TMDBID                 int64                         `json:"tmdbId"`
	SeasonNumber           int                           `json:"seasonNumber"`
	Accepted               []RewatchEpisodeProgressEntry `json:"accepted"`
	RejectedEpisodeNumbers []int                         `json:"rejectedEpisodeNumbers"`
	PassCompleted          bool                          `json:"passCompleted"`
	SeasonRewatches        int                           `json:"seasonRewatches"`
	ShowRewatches          int                           `json:"showRewatches"`
	ActivitySummary        *string                       `json:"activitySummary"`
}

type AiringSoonResponse struct {
	MediaType     string  `json:"mediaType"`
	TMDBID        int64   `json:"tmdbId"`
	Title         string  `json:"title"`
	PosterPath    *string `json:"posterPath"`
	SeasonNumber  int     `json:"seasonNumber"`
	EpisodeNumber int     `json:"episodeNumber"`
	AirDate       *string `json:"airDate"`
}

type LibraryStatusCountsResponse struct {
	All       int64 `json:"all"`
	Watching  int64 `json:"watching"`
	Completed int64 `json:"completed"`
	Planning  int64 `json:"planning"`
	Paused    int64 `json:"paused"`
	Dropped   int64 `json:"dropped"`
}

type LibraryItemDetailResponse struct {
	MediaType                string                 `json:"mediaType"`
	TMDBID                   int64                  `json:"tmdbId"`
	Title                    string                 `json:"title"`
	ReleaseYear              *int                   `json:"releaseYear"`
	ReleaseDate              *string                `json:"releaseDate"`
	SeasonCount              *int                   `json:"seasonCount"`
	AiredSeasonCount         *int                   `json:"airedSeasonCount"`
	PosterPath               *string                `json:"posterPath"`
	BackdropPath             *string                `json:"backdropPath"`
	Rating10                 *float64               `json:"rating10"`
	Status                   *string                `json:"status"`
	Favorite                 bool                   `json:"favorite"`
	Score                    *float64               `json:"score"`
	StartedAt                *string                `json:"startedAt"`
	CompletedAt              *string                `json:"completedAt"`
	LastInteractedAt         *string                `json:"lastInteractedAt"`
	Seasons                  []LibrarySeasonSummary `json:"seasons"`
	WatchedEpisodeCount      int                    `json:"watchedEpisodeCount"`
	Rewatches                int                    `json:"rewatches"`
	ActiveRewatch            *ActiveRewatchSummary  `json:"activeRewatch"`
	Genres                   []string               `json:"genres"`
	HasUnwatchedAiredEpisode *bool                  `json:"hasUnwatchedAiredEpisode"`
	MediaVariant             string                 `json:"mediaVariant"`
	ParentTitle              *string                `json:"parentTitle"`
}

type LibrarySeasonSummary struct {
	SeasonNumber        int      `json:"seasonNumber"`
	Status              *string  `json:"status"`
	Score               *float64 `json:"score"`
	Completed           bool     `json:"completed"`
	WatchedEpisodeCount int      `json:"watchedEpisodeCount"`
	TotalEpisodeCount   *int     `json:"totalEpisodeCount"`
	StartedAt           *string  `json:"startedAt"`
	CompletedAt         *string  `json:"completedAt"`
	Rewatches           int      `json:"rewatches"`
}

type ActiveRewatchSummary struct {
	SeasonNumber        int     `json:"seasonNumber"`
	NextEpisodeNumber   *int    `json:"nextEpisodeNumber"`
	WatchedEpisodeCount int     `json:"watchedEpisodeCount"`
	TotalEpisodeCount   *int    `json:"totalEpisodeCount"`
	StartedAt           *string `json:"startedAt"`
}

type PagedResponse[T any] struct {
	Content       []T   `json:"content"`
	Page          int   `json:"page"`
	Size          int   `json:"size"`
	TotalElements int64 `json:"totalElements"`
	TotalPages    int   `json:"totalPages"`
	Last          bool  `json:"last"`
}

type Media struct {
	ID                  string
	MediaType           string
	TMDBID              int64
	Variant             string
	ParentMediaID       *string
	VariantSeasonNumber *int
	Title               string
	ReleaseDate         *time.Time
	ReleaseYear         *int
	PosterPath          *string
	BackdropPath        *string
	Rating10            *float64
	Genres              []string
}

type EpisodeProgress struct {
	ID             string
	LibraryEntryID string
	SeasonNumber   int
	EpisodeNumber  int
	Watched        bool
	WatchCount     int
	FirstWatchedAt *time.Time
	LastWatchedAt  *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type SeasonProgress struct {
	ID                       string
	LibraryEntryID           string
	SeasonNumber             int
	WatchedEpisodeCount      int
	TotalEpisodeCount        *int
	Completed                bool
	LastWatchedEpisodeNumber *int
	FirstWatchedAt           *time.Time
	LastWatchedAt            *time.Time
	StartedAtOverride        *time.Time
	CompletedAtOverride      *time.Time
	Status                   string
	Score                    *float64
	Rewatches                int
	CreatedAt                time.Time
	UpdatedAt                time.Time
}

type RewatchPass struct {
	ID             string
	LibraryEntryID string
	MediaType      string
	Scope          string
	SeasonNumber   *int
	Status         string
	StartedAt      time.Time
	CompletedAt    *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type RewatchEpisodeProgress struct {
	ID            string
	RewatchPassID string
	SeasonNumber  int
	EpisodeNumber int
	Watched       bool
	WatchedAt     *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type LibraryActivity struct {
	ID             string
	PostID         string
	ActorID        string
	ActivityType   string
	MediaID        string
	LibraryEntryID string
	Body           string
	Metadata       string
	SeasonNumber   *int
	EpisodeNumber  *int
	CreatedAt      time.Time
}

type Entry struct {
	ID               string
	UserID           string
	MediaID          string
	Status           string
	Score            *float64
	Favorite         bool
	FavoritedAt      *time.Time
	StartedAt        *time.Time
	CompletedAt      *time.Time
	LastInteractedAt time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}
