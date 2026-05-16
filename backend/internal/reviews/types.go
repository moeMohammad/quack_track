package reviews

import "time"

type CreateReviewRequest struct {
	Body      string  `json:"body"`
	Sentiment *string `json:"sentiment"`
}

type ReviewVoteRequest struct {
	Vote string `json:"vote"`
}

type PagedResponse[T any] struct {
	Content       []T   `json:"content"`
	Page          int   `json:"page"`
	Size          int   `json:"size"`
	TotalElements int64 `json:"totalElements"`
	TotalPages    int   `json:"totalPages"`
	Last          bool  `json:"last"`
}

type ActorSummary struct {
	ID        string  `json:"id"`
	Username  string  `json:"username"`
	AvatarURL *string `json:"avatarUrl,omitempty"`
	Role      string  `json:"role,omitempty"`
}

type MediaSummary struct {
	MediaType    string  `json:"mediaType"`
	TMDBID       int64   `json:"tmdbId"`
	Title        string  `json:"title"`
	PosterPath   *string `json:"posterPath,omitempty"`
	MediaVariant string  `json:"mediaVariant"`
	ParentTitle  *string `json:"parentTitle,omitempty"`
}

type ReviewResponse struct {
	ID            string       `json:"id"`
	Author        ActorSummary `json:"author"`
	Media         MediaSummary `json:"media"`
	TargetType    string       `json:"targetType"`
	SeasonNumber  *int         `json:"seasonNumber,omitempty"`
	EpisodeNumber *int         `json:"episodeNumber,omitempty"`
	Sentiment     *string      `json:"sentiment,omitempty"`
	Body          string       `json:"body"`
	CreatedAt     string       `json:"createdAt"`
	UpdatedAt     string       `json:"updatedAt"`
	UpvoteCount   int64        `json:"upvoteCount"`
	DownvoteCount int64        `json:"downvoteCount"`
	RankingScore  float64      `json:"rankingScore"`
	ViewerVote    *string      `json:"viewerVote,omitempty"`
	OwnedByViewer bool         `json:"ownedByViewer"`
	Visibility    string       `json:"visibility"`
}

type User struct {
	ID        string
	Username  string
	AvatarURL *string
	Role      string
	IsActive  bool
}

type Review struct {
	ID            string
	UserID        string
	MediaID       string
	TargetType    string
	SeasonNumber  *int
	EpisodeNumber *int
	Sentiment     *string
	Body          string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Visibility    string
}

type ReviewTarget struct {
	TargetType    string
	SeasonNumber  *int
	EpisodeNumber *int
}

type ReviewActivity struct {
	ActorID       string
	ActivityType  string
	MediaID       string
	ReviewID      string
	SeasonNumber  *int
	EpisodeNumber *int
	Metadata      string
}
