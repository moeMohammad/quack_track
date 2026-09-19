package seo

import (
	"context"
	"time"

	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/collections"
	"quacktrack/backend/internal/reviews"
)

type Config struct {
	SiteURL         string
	SitemapPageSize int
	CacheSeconds    int64
}

type Dependencies struct {
	Catalog     CatalogProvider
	Profiles    ProfileProvider
	Reviews     ReviewProvider
	Collections CollectionProvider
}

type CatalogProvider interface {
	MediaDetail(context.Context, string, int) (catalog.MediaDetail, error)
	SpecialsDetail(context.Context, int) (catalog.MediaDetail, error)
	SeasonEpisode(context.Context, string, int, int, int) (catalog.EpisodeDetail, error)
	PersonDetail(context.Context, int) (catalog.PersonDetail, error)
}

type ProfileProvider interface {
	GetProfile(context.Context, string) (Profile, error)
}

type ReviewProvider interface {
	GetReview(context.Context, *string, string) (reviews.ReviewResponse, error)
}

type CollectionProvider interface {
	GetUserCollection(context.Context, string, string, *string) (collections.CollectionDetailResponse, error)
}

type Store interface {
	CountSitemapMedia(mediaType string) (int64, error)
	ListSitemapMedia(mediaType string, limit int, offset int) ([]SitemapMedia, error)
	CountSitemapUsers() (int64, error)
	ListSitemapUsers(limit int, offset int) ([]SitemapUser, error)
	SyncMedia(context.Context, string, int64, string, catalog.MediaDetail) error
	IsMediaEngaged(ctx context.Context, mediaType string, tmdbID int64, variant string) (bool, error)
}

type SitemapMedia struct {
	MediaType string
	TMDBID    int64
	Title     string
	Variant   string
	UpdatedAt time.Time
}

type SitemapUser struct {
	Username  string
	UpdatedAt time.Time
}

type Profile struct {
	Username       string
	Bio            string
	AvatarURL      *string
	FollowersCount int64
	FollowingCount int64
	Visibility     string
	Stats          ProfileStats
}

type ProfileStats struct {
	TotalShows     int64
	TotalMovies    int64
	ReviewsWritten int64
}

type RenderResponse struct {
	Title          string           `json:"title"`
	Description    string           `json:"description"`
	CanonicalPath  string           `json:"canonicalPath"`
	RedirectPath   *string          `json:"redirectPath"`
	Robots         string           `json:"robots"`
	ImageURL       *string          `json:"imageUrl"`
	StructuredData []map[string]any `json:"structuredData"`
	Snapshot       Snapshot         `json:"snapshot"`
}

type Snapshot struct {
	Type        string         `json:"type"`
	Label       string         `json:"label"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	ImageURL    *string        `json:"imageUrl"`
	ImageAlt    string         `json:"imageAlt"`
	Facts       []string       `json:"facts"`
	Links       []SnapshotLink `json:"links"`
}

type SnapshotLink struct {
	Label string `json:"label"`
	Href  string `json:"href"`
}
