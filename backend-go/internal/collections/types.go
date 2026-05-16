package collections

import "time"

type User struct {
	ID        string
	Username  string
	AvatarURL *string
	Role      string
	IsActive  bool
}

type Collection struct {
	ID          string
	UserID      string
	Name        string
	Slug        string
	Description *string
	Visibility  string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type CollectionItem struct {
	ID           string
	CollectionID string
	MediaID      string
	Position     int
	AddedAt      time.Time
}

type CollectionActivity struct {
	ActorID        string
	ActivityType   string
	MediaID        string
	LibraryEntryID string
	Body           string
	Metadata       string
}

type Media struct {
	ID                  string
	MediaType           string
	TMDBID              int64
	Title               string
	ReleaseYear         *int
	PosterPath          *string
	BackdropPath        *string
	Variant             string
	ParentMediaID       *string
	VariantSeasonNumber *int
}

type UserSummaryResponse struct {
	ID        string  `json:"id"`
	Username  string  `json:"username"`
	AvatarURL *string `json:"avatarUrl"`
	Role      string  `json:"role"`
}

type CollectionMediaResponse struct {
	MediaType    string  `json:"mediaType"`
	TMDBID       int64   `json:"tmdbId"`
	Title        string  `json:"title"`
	ReleaseYear  *int    `json:"releaseYear"`
	PosterPath   *string `json:"posterPath"`
	BackdropPath *string `json:"backdropPath"`
	MediaVariant string  `json:"mediaVariant"`
	ParentTitle  *string `json:"parentTitle"`
}

type CollectionItemResponse struct {
	ID           string  `json:"id"`
	MediaType    string  `json:"mediaType"`
	TMDBID       int64   `json:"tmdbId"`
	Title        string  `json:"title"`
	ReleaseYear  *int    `json:"releaseYear"`
	PosterPath   *string `json:"posterPath"`
	BackdropPath *string `json:"backdropPath"`
	Position     int     `json:"position"`
	AddedAt      string  `json:"addedAt"`
	MediaVariant string  `json:"mediaVariant"`
	ParentTitle  *string `json:"parentTitle"`
}

type CollectionSummaryResponse struct {
	ID                     string                    `json:"id"`
	Name                   string                    `json:"name"`
	Slug                   string                    `json:"slug"`
	Description            *string                   `json:"description"`
	ItemCount              int                       `json:"itemCount"`
	PreviewItems           []CollectionMediaResponse `json:"previewItems"`
	CreatedAt              string                    `json:"createdAt"`
	UpdatedAt              string                    `json:"updatedAt"`
	OwnedByViewer          bool                      `json:"ownedByViewer"`
	ContainsRequestedMedia bool                      `json:"containsRequestedMedia"`
	Visibility             string                    `json:"visibility"`
}

type CollectionDetailResponse struct {
	ID            string                   `json:"id"`
	Owner         UserSummaryResponse      `json:"owner"`
	Name          string                   `json:"name"`
	Slug          string                   `json:"slug"`
	Description   *string                  `json:"description"`
	ItemCount     int                      `json:"itemCount"`
	Items         []CollectionItemResponse `json:"items"`
	CreatedAt     string                   `json:"createdAt"`
	UpdatedAt     string                   `json:"updatedAt"`
	OwnedByViewer bool                     `json:"ownedByViewer"`
	Visibility    string                   `json:"visibility"`
}

type CreateCollectionRequest struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

type UpdateCollectionRequest struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

type AddCollectionItemRequest struct {
	MediaType    string `json:"mediaType"`
	TMDBID       int64  `json:"tmdbId"`
	MediaVariant string `json:"mediaVariant"`
}

type ReorderCollectionItemsRequest struct {
	ItemIDs []string `json:"itemIds"`
}
