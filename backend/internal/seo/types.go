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
	MediaDetailWithoutCollection(context.Context, string, int) (catalog.MediaDetail, error)
	SpecialsDetail(context.Context, int) (catalog.MediaDetail, error)
	SeasonEpisode(context.Context, string, int, int, int) (catalog.EpisodeDetail, error)
	PersonDetail(context.Context, int) (catalog.PersonDetail, error)
}

type ProfileProvider interface {
	GetProfile(context.Context, string) (Profile, error)
}

type ReviewProvider interface {
	GetReview(context.Context, *string, string) (reviews.ReviewResponse, error)
	ListReviews(ctx context.Context, viewerID *string, mediaType string, tmdbID int64, variant string, targetType string, seasonNumber *int, episodeNumber *int, sortField string, page int, size int) (reviews.PagedResponse[reviews.ReviewResponse], error)
	ListUserReviews(ctx context.Context, viewerID *string, username string, page int, size int) (reviews.PagedResponse[reviews.ReviewResponse], error)
}

type CollectionProvider interface {
	GetUserCollection(context.Context, string, string, *string) (collections.CollectionDetailResponse, error)
	ListUserCollections(context.Context, string, *string) ([]collections.CollectionSummaryResponse, error)
}

type Store interface {
	CountSitemapIndexCtx(ctx context.Context) (movies int64, tv int64, users int64, reviews int64, collections int64, err error)
	ListSitemapMediaCtx(ctx context.Context, mediaType string, limit int, offset int) ([]SitemapMedia, error)
	ListSitemapUsersCtx(ctx context.Context, limit int, offset int) ([]SitemapUser, error)
	ListPopularMedia(ctx context.Context, mediaType string, limit int) ([]SitemapMedia, error)
	ListSitemapReviewsCtx(ctx context.Context, limit int, offset int) ([]SitemapReview, error)
	ListRecentSitemapReviews(ctx context.Context, limit int) ([]SitemapReview, error)
	ListSitemapCollectionsCtx(ctx context.Context, limit int, offset int) ([]SitemapCollection, error)
}

type SitemapCollection struct {
	Username  string
	Slug      string
	UpdatedAt time.Time
}

type SitemapMedia struct {
	MediaType string
	TMDBID    int64
	Title     string
	Variant   string
	UpdatedAt time.Time
}

// SitemapReview is a public review substantial enough to be indexed on its own.
type SitemapReview struct {
	ID         string
	Username   string
	MediaTitle string
	Body       string
	UpdatedAt  time.Time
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
	Type        string            `json:"type"`
	Label       string            `json:"label"`
	Title       string            `json:"title"`
	Description string            `json:"description"`
	ImageURL    *string           `json:"imageUrl"`
	ImageAlt    string            `json:"imageAlt"`
	Facts       []string          `json:"facts"`
	Links       []SnapshotLink    `json:"links"`
	Sections    []SnapshotSection `json:"sections,omitempty"`
	// ReviewsHeading overrides the default "Community reviews" heading.
	ReviewsHeading string           `json:"reviewsHeading,omitempty"`
	Reviews        []SnapshotReview `json:"reviews,omitempty"`
}

type SnapshotSection struct {
	Heading    string         `json:"heading"`
	Paragraphs []string       `json:"paragraphs,omitempty"`
	Links      []SnapshotLink `json:"links,omitempty"`
}

// SnapshotReview is community review text shown on a crawler snapshot. Href is
// only set when the review is substantial enough for its own page to be indexed.
type SnapshotReview struct {
	Author string `json:"author"`
	// Subject names the reviewed title when the review is shown away from it.
	Subject   string `json:"subject,omitempty"`
	Body      string `json:"body"`
	Sentiment string `json:"sentiment,omitempty"`
	Date      string `json:"date,omitempty"`
	Href      string `json:"href,omitempty"`
}

type SnapshotLink struct {
	Label string `json:"label"`
	Href  string `json:"href"`
}
