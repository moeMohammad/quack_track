package feed

import "time"

type Actor struct {
	ID        string
	Username  string
	AvatarURL *string
	Role      string
	IsActive  bool
}

type MediaSummary struct {
	MediaType    string
	TMDBID       int64
	Title        string
	PosterPath   *string
	MediaVariant string
	ParentTitle  *string
}

type Post struct {
	ID        string
	UserID    string
	MediaID   *string
	Body      string
	CreatedAt time.Time
}

type PostTarget struct {
	ID       string
	AuthorID string
	Body     string
}

type FeedItem struct {
	ID             string
	FeedItemType   string
	Actor          Actor
	Media          *MediaSummary
	Body           *string
	ActivityType   *string
	ReviewID       *string
	SeasonNumber   *int
	EpisodeNumber  *int
	CreatedAt      time.Time
	LikeCount      int64
	CommentCount   int64
	LikedByViewer  bool
	GeneratedPost  bool
	UnderlyingPost *string
}

type Comment struct {
	ID              string
	PostID          string
	Author          Actor
	ReplyToUser     *Actor
	ReplyToUserID   *string
	ParentCommentID *string
	Body            string
	CreatedAt       time.Time
}

type Notification struct {
	RecipientID      string
	ActorID          string
	NotificationType string
	PostID           *string
	CommentID        *string
	Preview          *string
}

type ActorSummaryResponse struct {
	ID        string  `json:"id"`
	Username  string  `json:"username"`
	AvatarURL *string `json:"avatarUrl"`
	Role      string  `json:"role"`
}

type FeedMediaSummaryResponse struct {
	MediaType    string  `json:"mediaType"`
	TMDBID       int64   `json:"tmdbId"`
	Title        string  `json:"title"`
	PosterPath   *string `json:"posterPath"`
	MediaVariant string  `json:"mediaVariant"`
	ParentTitle  *string `json:"parentTitle"`
}

type FeedItemResponse struct {
	ID            string                    `json:"id"`
	FeedItemType  string                    `json:"feedItemType"`
	Actor         ActorSummaryResponse      `json:"actor"`
	Media         *FeedMediaSummaryResponse `json:"media"`
	Body          *string                   `json:"body"`
	ActivityType  *string                   `json:"activityType"`
	ReviewID      *string                   `json:"reviewId"`
	SeasonNumber  *int                      `json:"seasonNumber"`
	EpisodeNumber *int                      `json:"episodeNumber"`
	CreatedAt     string                    `json:"createdAt"`
	LikeCount     int64                     `json:"likeCount"`
	CommentCount  int64                     `json:"commentCount"`
	LikedByViewer bool                      `json:"likedByViewer"`
}

type PostCommentResponse struct {
	ID              string                `json:"id"`
	Author          ActorSummaryResponse  `json:"author"`
	ReplyToUser     *ActorSummaryResponse `json:"replyToUser"`
	ParentCommentID *string               `json:"parentCommentId"`
	Body            string                `json:"body"`
	CreatedAt       string                `json:"createdAt"`
}

type PagedResponse[T any] struct {
	Content       []T   `json:"content"`
	Page          int   `json:"page"`
	Size          int   `json:"size"`
	TotalElements int64 `json:"totalElements"`
	TotalPages    int   `json:"totalPages"`
	Last          bool  `json:"last"`
}

type CreatePostRequest struct {
	Body string `json:"body"`
}

type CreateCommentRequest struct {
	Body            string  `json:"body"`
	ParentCommentID *string `json:"parentCommentId"`
}

type FeedTypeSet struct {
	Status bool
	Review bool
	Post   bool
}

func allFeedTypes() FeedTypeSet {
	return FeedTypeSet{Status: true, Review: true, Post: true}
}

func noFeedTypes() FeedTypeSet {
	return FeedTypeSet{}
}

func stringPointer(value string) *string {
	return &value
}
