package seo

import (
	"bytes"
	"cmp"
	"context"
	"encoding/xml"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/reviews"
	"quacktrack/backend/internal/timefmt"
	"quacktrack/backend/internal/ttlcache"
)

const siteName = "QuackTrack"
const indexRobots = "index,follow"
const noindexRobots = "noindex,follow"
const tmdbImageBase = "https://image.tmdb.org/t/p"
const defaultOGImage = "/assets/og-default.png"

// MinIndexableReviewChars is the shortest review body whose standalone review
// page is worth indexing. Shorter reviews still appear on their title's page.
const MinIndexableReviewChars = 100

// MinIndexableCollectionItems is the fewest items a public collection needs
// before its standalone page is offered for indexing.
const MinIndexableCollectionItems = 3

const snapshotReviewLimit = 6
const snapshotReviewExcerptChars = 600
const snapshotCastLimit = 12
const snapshotSeasonLimit = 30
const snapshotCollectionLimit = 8
const metaDescriptionMaxRunes = 160

const sitemapCacheTTL = 10 * time.Minute
const renderCacheTTL = 5 * time.Minute

// browseMediaLimit caps how many reviewed titles of each type /browse links.
// It is deliberately generous: /browse is the one page meant to link every
// indexable title, so none of them depends on the sitemap alone.
const browseMediaLimit = 100

type Service struct {
	config Config
	store  Store
	deps   Dependencies

	sitemapCache *ttlcache.Cache[string]
	renderCache  *ttlcache.Cache[RenderResponse]
}

func NewService(config Config, store Store, deps ...Dependencies) *Service {
	config.SiteURL = strings.TrimRight(config.SiteURL, "/")
	if config.SitemapPageSize <= 0 {
		config.SitemapPageSize = 5000
	}
	if config.CacheSeconds <= 0 {
		config.CacheSeconds = 3600
	}
	service := &Service{
		config:       config,
		store:        store,
		sitemapCache: ttlcache.New[string](64),
		renderCache:  ttlcache.New[RenderResponse](512),
	}
	if len(deps) > 0 {
		service.deps = deps[0]
	}
	return service
}

func (s *Service) CacheSeconds() int64 {
	return s.config.CacheSeconds
}

func (s *Service) RobotsTxt() string {
	return "User-agent: *\n" +
		"Allow: /\n" +
		"Disallow: /api/\n" +
		"Disallow: /admin\n" +
		"Disallow: /settings/\n" +
		"Disallow: /notifications\n" +
		"Disallow: /profile\n" +
		"Disallow: /login\n" +
		"Disallow: /signup\n" +
		"Disallow: /forgot-password\n" +
		"Disallow: /reset-password\n" +
		"Disallow: /search\n" +
		"\n" +
		"User-agent: meta-externalagent\n" +
		"Disallow: /\n" +
		"\n" +
		"Sitemap: " + s.config.SiteURL + "/sitemap_index.xml\n"
}

func (s *Service) SitemapIndex(ctx context.Context) (string, error) {
	return s.sitemapCache.GetOrLoad(ctx, "index", sitemapCacheTTL, func(loadCtx context.Context) (string, error) {
		movies, tv, users, reviewCount, collectionCount, err := s.store.CountSitemapIndexCtx(loadCtx)
		if err != nil {
			return "", err
		}
		root := struct {
			XMLName  xml.Name            `xml:"sitemapindex"`
			Xmlns    string              `xml:"xmlns,attr"`
			Sitemaps []sitemapIndexEntry `xml:"sitemap"`
		}{Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9"}
		root.Sitemaps = append(root.Sitemaps, sitemapIndexEntry{Loc: s.config.SiteURL + "/sitemap_pages.xml"})
		root.Sitemaps = appendSitemapPages(root.Sitemaps, s.config.SiteURL, "sitemap_movies", movies, s.config.SitemapPageSize)
		root.Sitemaps = appendSitemapPages(root.Sitemaps, s.config.SiteURL, "sitemap_tv", tv, s.config.SitemapPageSize)
		root.Sitemaps = appendSitemapPages(root.Sitemaps, s.config.SiteURL, "sitemap_users", users, s.config.SitemapPageSize)
		root.Sitemaps = appendSitemapPages(root.Sitemaps, s.config.SiteURL, "sitemap_reviews", reviewCount, s.config.SitemapPageSize)
		root.Sitemaps = appendSitemapPages(root.Sitemaps, s.config.SiteURL, "sitemap_collections", collectionCount, s.config.SitemapPageSize)
		return xmlString(root)
	})
}

func (s *Service) PagesSitemap() (string, error) {
	return urlSetXML([]sitemapURL{
		{Loc: s.config.SiteURL + "/"},
		{Loc: s.config.SiteURL + "/browse"},
		{Loc: s.config.SiteURL + "/about"},
		{Loc: s.config.SiteURL + "/contact"},
		{Loc: s.config.SiteURL + "/privacy"},
		{Loc: s.config.SiteURL + "/terms"},
	})
}

func (s *Service) MediaSitemap(ctx context.Context, mediaType string, page int) (string, error) {
	list := func(ctx context.Context, limit int, offset int) ([]SitemapMedia, error) {
		return s.store.ListSitemapMediaCtx(ctx, mediaType, limit, offset)
	}
	return sitemapPage(ctx, s, "media:"+mediaType, page, list, func(row SitemapMedia) (string, time.Time) {
		return mediaPath(row), row.UpdatedAt
	})
}

func (s *Service) UserSitemap(ctx context.Context, page int) (string, error) {
	return sitemapPage(ctx, s, "users", page, s.store.ListSitemapUsersCtx, func(row SitemapUser) (string, time.Time) {
		return canonicalProfilePath(row.Username), row.UpdatedAt
	})
}

func (s *Service) ReviewSitemap(ctx context.Context, page int) (string, error) {
	return sitemapPage(ctx, s, "reviews", page, s.store.ListSitemapReviewsCtx, func(row SitemapReview) (string, time.Time) {
		return canonicalReviewPath(row.ID), row.UpdatedAt
	})
}

func (s *Service) CollectionSitemap(ctx context.Context, page int) (string, error) {
	return sitemapPage(ctx, s, "collections", page, s.store.ListSitemapCollectionsCtx, func(row SitemapCollection) (string, time.Time) {
		return canonicalCollectionPath(row.Username, row.Slug), row.UpdatedAt
	})
}

// sitemapPage renders one cached, one-based sitemap page. entry maps a row to
// its site-relative path and last modification time.
func sitemapPage[T any](
	ctx context.Context,
	s *Service,
	name string,
	page int,
	list func(ctx context.Context, limit int, offset int) ([]T, error),
	entry func(T) (string, time.Time),
) (string, error) {
	if page < 1 {
		return "", NewHTTPError(http.StatusNotFound, "Sitemap pages are one-based")
	}
	key := name + ":" + strconv.Itoa(page)
	return s.sitemapCache.GetOrLoad(ctx, key, sitemapCacheTTL, func(loadCtx context.Context) (string, error) {
		rows, err := list(loadCtx, s.config.SitemapPageSize, (page-1)*s.config.SitemapPageSize)
		if err != nil {
			return "", err
		}
		if page > 1 && len(rows) == 0 {
			return "", NewHTTPError(http.StatusNotFound, "Sitemap page not found")
		}
		urls := make([]sitemapURL, 0, len(rows))
		for _, row := range rows {
			path, updatedAt := entry(row)
			urls = append(urls, sitemapURL{
				Loc:     s.config.SiteURL + path,
				LastMod: timefmt.RFC3339(updatedAt),
			})
		}
		return urlSetXML(urls)
	})
}

func (s *Service) RenderForPath(ctx context.Context, rawPath string) (RenderResponse, error) {
	cacheKey := strings.TrimSpace(rawPath)
	return s.renderCache.GetOrLoad(ctx, cacheKey, renderCacheTTL, func(loadCtx context.Context) (RenderResponse, error) {
		resp, err := s.renderForPathUncached(loadCtx, rawPath)
		if hasNonRootTrailingSlash(rawPath) && resp.RedirectPath == nil && resp.CanonicalPath != "" && resp.CanonicalPath != "/" {
			resp.RedirectPath = new(resp.CanonicalPath)
		}
		return resp, err
	})
}

func (s *Service) renderForPathUncached(ctx context.Context, rawPath string) (RenderResponse, error) {
	path := normalizePath(rawPath)
	if path == "/" {
		return s.homeRender(ctx)
	}
	if path == "/browse" {
		return s.browseRender(ctx)
	}
	if page, ok := staticPages[path]; ok {
		return staticRender(path, page), nil
	}
	segments := pathSegments(path)
	if len(segments) == 0 {
		return s.homeRender(ctx)
	}
	if len(segments) == 2 && segments[0] == "people" {
		personID, err := parseIDSlug(segments[1], "personId")
		if err != nil {
			return RenderResponse{}, err
		}
		return s.personRender(ctx, personID, path)
	}
	if len(segments) == 3 && segments[0] == "tv" && segments[2] == "specials" {
		tmdbID, err := parseIDSlug(segments[1], "tmdbId")
		if err != nil {
			return RenderResponse{}, err
		}
		return s.specialsRender(ctx, tmdbID, path)
	}
	if len(segments) == 5 && segments[0] == "tv" && segments[2] == "specials" && segments[3] == "episode" {
		tmdbID, err := parseIDSlug(segments[1], "tmdbId")
		if err != nil {
			return RenderResponse{}, err
		}
		episodeNumber, err := parseIDSlug(segments[4], "episode")
		if err != nil {
			return RenderResponse{}, err
		}
		return s.episodeRender(ctx, tmdbID, 0, episodeNumber, path)
	}
	if len(segments) == 2 && isPublicMediaType(segments[0]) {
		tmdbID, err := parseIDSlug(segments[1], "tmdbId")
		if err != nil {
			return RenderResponse{}, err
		}
		return s.mediaRender(ctx, segments[0], tmdbID, path)
	}
	if len(segments) == 3 && segments[0] == "media" {
		tmdbID, err := parsePositiveInt(segments[2], "tmdbId")
		if err != nil {
			return RenderResponse{}, err
		}
		return s.mediaRender(ctx, segments[1], tmdbID, path)
	}
	if len(segments) == 6 && segments[0] == "tv" && segments[2] == "season" && segments[4] == "episode" {
		tmdbID, err := parseIDSlug(segments[1], "tmdbId")
		if err != nil {
			return RenderResponse{}, err
		}
		seasonNumber, err := parseNonNegativeInt(segments[3], "season")
		if err != nil {
			return RenderResponse{}, err
		}
		episodeNumber, err := parseIDSlug(segments[5], "episode")
		if err != nil {
			return RenderResponse{}, err
		}
		return s.episodeRender(ctx, tmdbID, seasonNumber, episodeNumber, path)
	}
	if len(segments) == 7 && segments[0] == "media" && segments[1] == "tv" && segments[3] == "seasons" && segments[5] == "episodes" {
		tmdbID, err := parsePositiveInt(segments[2], "tmdbId")
		if err != nil {
			return RenderResponse{}, err
		}
		seasonNumber, err := parseNonNegativeInt(segments[4], "season")
		if err != nil {
			return RenderResponse{}, err
		}
		episodeNumber, err := parsePositiveInt(segments[6], "episode")
		if err != nil {
			return RenderResponse{}, err
		}
		return s.episodeRender(ctx, tmdbID, seasonNumber, episodeNumber, path)
	}
	if len(segments) == 2 && (segments[0] == "user" || segments[0] == "u") {
		return s.profileRender(ctx, decodeSegment(segments[1]), path)
	}
	if len(segments) == 3 && (segments[0] == "user" || segments[0] == "u") && segments[2] == "reviews" {
		return s.profileReviewsRender(ctx, decodeSegment(segments[1]), path, reviewPageNumber(rawPath))
	}
	if len(segments) == 3 && (segments[0] == "user" || segments[0] == "u") && profileTabs[segments[2]] {
		username := decodeSegment(segments[1])
		// Legacy /u/:username/:tab redirects to the canonical /user/:username
		// profile; /user/:username/:tab canonicalizes without redirecting.
		requested := canonicalProfilePath(username)
		if segments[0] == "u" {
			requested = path
		}
		return s.profileRender(ctx, username, requested)
	}
	if len(segments) == 4 && (segments[0] == "user" && segments[2] == "collection" || segments[0] == "u" && segments[2] == "collections") {
		return s.collectionRender(ctx, decodeSegment(segments[1]), decodeSegment(segments[3]), path)
	}
	if len(segments) == 2 && segments[0] == "reviews" {
		reviewID, err := parseReviewID(segments[1])
		if err != nil {
			return RenderResponse{}, err
		}
		return s.reviewRender(ctx, reviewID, path)
	}
	return RenderResponse{}, NewHTTPError(http.StatusNotFound, "SEO payload not available for this route")
}

func (s *Service) homeRender(ctx context.Context) (RenderResponse, error) {
	description := "Track movies and TV shows on QuackTrack, discover what to watch next, follow community reviews, and keep your watchlist in one place."
	website := map[string]any{
		"@context":    "https://schema.org",
		"@type":       "WebSite",
		"name":        siteName,
		"description": description,
		"url":         s.config.SiteURL + "/",
	}
	organization := map[string]any{
		"@context": "https://schema.org",
		"@type":    "Organization",
		"name":     siteName,
		"url":      s.config.SiteURL + "/",
		"logo":     defaultOGImage,
		"sameAs":   []string{"https://discord.gg/gtMWWYYV"},
	}

	sections := []SnapshotSection{
		{
			Heading: "Track everything you watch",
			Paragraphs: []string{
				"QuackTrack is a movie and TV tracker. Log the films you have seen, check off episodes as you watch a series, score titles, mark favorites and rewatches, and keep a watchlist of what to see next.",
				"Write reviews of movies, shows, seasons, and single episodes, and vote on the most helpful reviews from other viewers.",
				"Follow friends to see what they are watching, build public collections of your favorite titles, find where a title is streaming in your region, and get recommendations based on your own watch history.",
			},
		},
	}
	var (
		popularSections []SnapshotSection
		popularErr      error
		recentReviews   []SnapshotReview
		reviewsErr      error
		wg              sync.WaitGroup
	)
	wg.Go(func() {
		popularSections, popularErr = s.popularMediaSections(ctx, 12, "Popular movies on QuackTrack", "Popular TV shows on QuackTrack")
	})
	wg.Go(func() {
		recentReviews, reviewsErr = s.recentReviewSnapshots(ctx, snapshotReviewLimit)
	})
	wg.Wait()
	if err := cmp.Or(popularErr, reviewsErr); err != nil {
		return RenderResponse{}, err
	}
	sections = append(sections, popularSections...)

	return RenderResponse{
		Title:          "QuackTrack | Track Movies, TV Shows & Discover What to Watch",
		Description:    description,
		CanonicalPath:  "/",
		RedirectPath:   nil,
		Robots:         indexRobots,
		ImageURL:       new(defaultOGImage),
		StructuredData: []map[string]any{website, organization},
		Snapshot: Snapshot{
			Type:           "website",
			Label:          "Movies and TV",
			Title:          siteName,
			Description:    description,
			ImageURL:       new(defaultOGImage),
			ImageAlt:       "QuackTrack",
			Facts:          []string{"Movies", "TV Shows", "Reviews", "Watchlists"},
			Sections:       sections,
			ReviewsHeading: "Latest community reviews",
			Reviews:        recentReviews,
			Links: []SnapshotLink{
				{Label: "Browse movies and TV shows", Href: "/browse"},
				{Label: "About QuackTrack", Href: "/about"},
			},
		},
	}, nil
}

func (s *Service) browseRender(ctx context.Context) (RenderResponse, error) {
	description := "Browse the movies and TV shows QuackTrack members are tracking, rating, and reviewing, and add them to your watchlist."
	page := map[string]any{
		"@context":    "https://schema.org",
		"@type":       "CollectionPage",
		"name":        "Browse Movies & TV Shows",
		"description": description,
		"url":         "/browse",
	}
	sections, err := s.popularMediaSections(ctx, browseMediaLimit, "Movies members are reviewing", "TV shows members are reviewing")
	if err != nil {
		return RenderResponse{}, err
	}
	return RenderResponse{
		Title:          "Browse Movies & TV Shows | QuackTrack",
		Description:    description,
		CanonicalPath:  "/browse",
		RedirectPath:   nil,
		Robots:         indexRobots,
		ImageURL:       new(defaultOGImage),
		StructuredData: []map[string]any{page, breadcrumb("Browse", "/browse")},
		Snapshot: Snapshot{
			Type:        "website",
			Label:       "Browse",
			Title:       "Browse Movies & TV Shows",
			Description: description,
			ImageURL:    new(defaultOGImage),
			ImageAlt:    "QuackTrack",
			Facts:       []string{"Movies", "TV Shows"},
			Sections:    sections,
			Links:       []SnapshotLink{{Label: "QuackTrack home", Href: "/"}},
		},
	}, nil
}

// popularMediaSections links crawlers to the reviewed, indexable titles with
// the most community activity, which is where internal link equity should
// flow. Every indexable title needs a link from here or it is reachable only
// through the sitemap.
func (s *Service) popularMediaSections(ctx context.Context, limit int, movieHeading string, tvHeading string) ([]SnapshotSection, error) {
	groups := []struct {
		mediaType string
		heading   string
	}{{"movie", movieHeading}, {"tv", tvHeading}}
	results := make([][]SitemapMedia, len(groups))
	errs := make([]error, len(groups))
	var wg sync.WaitGroup
	for i, group := range groups {
		wg.Go(func() {
			results[i], errs[i] = s.store.ListPopularMedia(ctx, group.mediaType, limit)
		})
	}
	wg.Wait()
	sections := []SnapshotSection{}
	for i, group := range groups {
		if errs[i] != nil {
			return nil, errs[i]
		}
		if len(results[i]) == 0 {
			continue
		}
		links := make([]SnapshotLink, 0, len(results[i]))
		for _, item := range results[i] {
			links = append(links, SnapshotLink{Label: item.Title, Href: mediaPath(item)})
		}
		sections = append(sections, SnapshotSection{Heading: group.heading, Links: links})
	}
	return sections, nil
}

func (s *Service) recentReviewSnapshots(ctx context.Context, limit int) ([]SnapshotReview, error) {
	items, err := s.store.ListRecentSitemapReviews(ctx, limit)
	if err != nil {
		return nil, err
	}
	snapshots := make([]SnapshotReview, 0, len(items))
	for _, item := range items {
		snapshots = append(snapshots, SnapshotReview{
			Author:  item.Username,
			Subject: item.MediaTitle,
			Body:    excerpt(item.Body, snapshotReviewExcerptChars),
			Date:    formatSnapshotDate(item.UpdatedAt.UTC().Format(time.RFC3339)),
			Href:    canonicalReviewPath(item.ID),
		})
	}
	return snapshots, nil
}

func (s *Service) personRender(ctx context.Context, personID int, requestedPath string) (RenderResponse, error) {
	person, err := s.deps.Catalog.PersonDetail(ctx, personID)
	if err != nil {
		return RenderResponse{}, err
	}
	canonicalPath := canonicalPersonPath(person.ID, person.Name)
	description := summaryPointerOrFallback(person.Biography, fmt.Sprintf("Discover filmography, biography, and credits for %s on %s.", person.Name, siteName))
	imageURL := tmdbImage(person.ProfilePath, "h632")
	facts := []string{}
	if person.KnownForDepartment != nil && *person.KnownForDepartment != "" {
		facts = append(facts, *person.KnownForDepartment)
	}
	facts = append(facts, fmt.Sprintf("%d credits", len(person.CombinedCredits)))

	// Credits are plain text, not links: person pages are noindex, and linking
	// every credit let crawlers walk the entire TMDB graph (title -> cast ->
	// credits -> ...), flooding the index queue with thin, unengaged pages.
	credits := make([]string, 0, min(len(person.CombinedCredits), snapshotCastLimit))
	for _, credit := range person.CombinedCredits[:min(len(person.CombinedCredits), snapshotCastLimit)] {
		if credit.ReleaseYear != nil {
			credits = append(credits, fmt.Sprintf("%s (%d)", credit.Title, *credit.ReleaseYear))
		} else {
			credits = append(credits, credit.Title)
		}
	}
	var sections []SnapshotSection
	if len(credits) > 0 {
		sections = []SnapshotSection{{Heading: "Known for", Paragraphs: []string{strings.Join(credits, ", ")}}}
	}

	personSchema := map[string]any{
		"@context": "https://schema.org",
		"@type":    "Person",
		"name":     person.Name,
		"url":      canonicalPath,
	}
	if person.KnownForDepartment != nil && *person.KnownForDepartment != "" {
		personSchema["jobTitle"] = *person.KnownForDepartment
	}
	if imageURL != nil {
		personSchema["image"] = *imageURL
	}
	if person.Biography != nil && *person.Biography != "" {
		personSchema["description"] = *person.Biography
	}

	return RenderResponse{
		Title:          fmt.Sprintf("%s - Credits & Biography | %s", person.Name, siteName),
		Description:    description,
		CanonicalPath:  canonicalPath,
		RedirectPath:   redirectPath(requestedPath, canonicalPath),
		Robots:         noindexRobots,
		ImageURL:       imageURL,
		StructuredData: []map[string]any{personSchema, breadcrumb(person.Name, canonicalPath)},
		Snapshot: Snapshot{
			Type:        "person",
			Label:       "Person",
			Title:       person.Name,
			Description: fullPointerOrFallback(person.Biography, description),
			ImageURL:    imageURL,
			ImageAlt:    person.Name + " Profile",
			Facts:       facts,
			Sections:    sections,
		},
	}, nil
}

type staticPage struct {
	schemaType  string
	name        string
	description string
	label       string
	heading     string
	facts       []string
}

var staticPages = map[string]staticPage{
	"/about": {
		schemaType:  "AboutPage",
		name:        "About Us",
		description: "Learn more about QuackTrack, our mission, and the features we offer for tracking movies and TV shows.",
		label:       "About",
		heading:     "About QuackTrack",
		facts:       []string{"About Us", "Our Mission"},
	},
	"/contact": {
		schemaType:  "ContactPage",
		name:        "Contact Us",
		description: "Get in touch with the QuackTrack team. We would love to hear your feedback, feature requests, or questions.",
		label:       "Contact",
		heading:     "Contact QuackTrack",
		facts:       []string{"Support", "Feedback", "Inquiries"},
	},
	"/privacy": {
		schemaType:  "WebPage",
		name:        "Privacy Policy",
		description: "Read the QuackTrack Privacy Policy to learn how we collect, use, and protect your personal information.",
		label:       "Privacy",
		heading:     "Privacy Policy",
		facts:       []string{"Privacy Protection", "Data Usage"},
	},
	"/terms": {
		schemaType:  "WebPage",
		name:        "Terms of Service",
		description: "Read the QuackTrack Terms of Service to understand the rules and guidelines for using our platform.",
		label:       "Terms",
		heading:     "Terms of Service",
		facts:       []string{"Terms & Conditions", "User Guidelines"},
	},
}

func staticRender(path string, page staticPage) RenderResponse {
	title := page.name + " | QuackTrack"
	schema := map[string]any{
		"@context":    "https://schema.org",
		"@type":       page.schemaType,
		"name":        title,
		"description": page.description,
		"url":         path,
	}
	return RenderResponse{
		Title:          title,
		Description:    page.description,
		CanonicalPath:  path,
		RedirectPath:   nil,
		Robots:         indexRobots,
		ImageURL:       new(defaultOGImage),
		StructuredData: []map[string]any{schema, breadcrumb(page.name, path)},
		Snapshot: Snapshot{
			Type:        "website",
			Label:       page.label,
			Title:       page.heading,
			Description: page.description,
			ImageURL:    new(defaultOGImage),
			ImageAlt:    "QuackTrack Logo",
			Facts:       page.facts,
			Links:       []SnapshotLink{{Label: "Go to Home", Href: "/"}},
		},
	}
}

func (s *Service) mediaRender(ctx context.Context, kind string, tmdbID int, requestedPath string) (RenderResponse, error) {
	if !isPublicMediaType(kind) {
		return RenderResponse{}, NewHTTPError(http.StatusNotFound, "Unsupported media route")
	}
	var (
		detail       catalog.MediaDetail
		detailErr    error
		mediaReviews []reviews.ReviewResponse
		reviewsErr   error
		wg           sync.WaitGroup
	)
	wg.Go(func() {
		detail, detailErr = s.deps.Catalog.MediaDetailWithoutCollection(ctx, kind, tmdbID)
	})
	wg.Go(func() {
		mediaReviews, reviewsErr = s.publicReviews(ctx, kind, tmdbID, "main", "media", nil, nil)
	})
	wg.Wait()
	if err := cmp.Or(detailErr, reviewsErr); err != nil {
		return RenderResponse{}, err
	}
	titleWithYear := detail.Title
	if detail.ReleaseYear != nil {
		titleWithYear = fmt.Sprintf("%s (%d)", detail.Title, *detail.ReleaseYear)
	}
	description := summaryPointerOrFallback(detail.Overview, fmt.Sprintf("Track %s on %s. View cast, ratings, community reviews, and watchlist details.", detail.Title, siteName))
	imageURL := tmdbImage(detail.PosterPath, "w500")
	canonicalPath := canonicalMediaPath(kind, tmdbID, detail.Title)
	snapshot := mediaSnapshot(kind, detail, fullPointerOrFallback(detail.Overview, description), imageURL)
	snapshot.Reviews = snapshotReviews(mediaReviews)
	return RenderResponse{
		Title:          fmt.Sprintf("%s - Cast, Reviews & Watchlist | %s", titleWithYear, siteName),
		Description:    description,
		CanonicalPath:  canonicalPath,
		RedirectPath:   redirectPath(requestedPath, canonicalPath),
		Robots:         reviewedRobots(mediaReviews),
		ImageURL:       imageURL,
		StructuredData: []map[string]any{mediaSchema(kind, detail, canonicalPath, imageURL, mediaReviews), breadcrumb(detail.Title, canonicalPath)},
		Snapshot:       snapshot,
	}, nil
}

// publicReviews returns the top public reviews for a title, season, or
// episode. Reviews are QuackTrack's own content, so they are what separates
// these pages from every other site republishing the same TMDB metadata.
// Failures fail the whole snapshot: without its reviews the page would be
// cached as noindex.
func (s *Service) publicReviews(ctx context.Context, mediaType string, tmdbID int, variant string, targetType string, seasonNumber *int, episodeNumber *int) ([]reviews.ReviewResponse, error) {
	if s.deps.Reviews == nil {
		return nil, nil
	}
	page, err := s.deps.Reviews.ListReviews(ctx, nil, mediaType, int64(tmdbID), variant, targetType, seasonNumber, episodeNumber, "top", 0, 50)
	if err != nil {
		return nil, err
	}
	items := make([]reviews.ReviewResponse, 0, min(len(page.Content), snapshotReviewLimit))
	for _, review := range page.Content {
		if len(items) >= snapshotReviewLimit {
			break
		}
		if !isPublicVisibility(review.Visibility) || strings.TrimSpace(review.Body) == "" {
			continue
		}
		items = append(items, review)
	}
	return items, nil
}

// reviewedRobots indexes a title, specials, or episode page only when it
// carries public community reviews. Without them the page is TMDB's metadata
// and nothing else, which search engines crawl and then decline to index, and
// offering thousands of such pages drags down how the whole site is judged.
// Keep this in step with sitemapMediaReviewBaseWhere in the postgres store.
func reviewedRobots(items []reviews.ReviewResponse) string {
	if len(items) == 0 {
		return noindexRobots
	}
	return indexRobots
}

func snapshotReviews(items []reviews.ReviewResponse) []SnapshotReview {
	snapshots := make([]SnapshotReview, 0, len(items))
	for _, review := range items {
		snapshot := SnapshotReview{
			Author:    review.Author.Username,
			Body:      excerpt(review.Body, snapshotReviewExcerptChars),
			Sentiment: sentimentLabel(review.Sentiment),
			Date:      formatSnapshotDate(review.CreatedAt),
		}
		// Only link reviews whose own page is indexable, so crawlers are not
		// sent to pages we then tell them to drop.
		if isIndexableReviewBody(review.Body) {
			snapshot.Href = canonicalReviewPath(review.ID)
		}
		snapshots = append(snapshots, snapshot)
	}
	return snapshots
}

func (s *Service) specialsRender(ctx context.Context, tmdbID int, requestedPath string) (RenderResponse, error) {
	var (
		detail          catalog.MediaDetail
		detailErr       error
		specialsReviews []reviews.ReviewResponse
		reviewsErr      error
		wg              sync.WaitGroup
	)
	wg.Go(func() {
		detail, detailErr = s.deps.Catalog.SpecialsDetail(ctx, tmdbID)
	})
	wg.Go(func() {
		specialsReviews, reviewsErr = s.publicReviews(ctx, "tv", tmdbID, "specials", "media", nil, nil)
	})
	wg.Wait()
	if err := cmp.Or(detailErr, reviewsErr); err != nil {
		return RenderResponse{}, err
	}
	parentTitle := detail.Title
	if detail.ParentTitle != nil && strings.TrimSpace(*detail.ParentTitle) != "" {
		parentTitle = *detail.ParentTitle
	} else {
		parentTitle = strings.TrimSuffix(parentTitle, ": Specials")
	}
	description := summaryPointerOrFallback(detail.Overview, fmt.Sprintf("Track %s specials on %s. Review, watchlist, and log special episodes separately from the main show.", parentTitle, siteName))
	imageURL := tmdbImage(detail.PosterPath, "w500")
	parentPath := canonicalMediaPath("tv", tmdbID, parentTitle)
	canonicalPath := canonicalSpecialsPath(tmdbID, parentTitle)
	schema := map[string]any{
		"@context":     "https://schema.org",
		"@type":        "TVSeason",
		"name":         detail.Title,
		"description":  description,
		"seasonNumber": 0,
		"url":          canonicalPath,
		"partOfSeries": map[string]any{"@type": "TVSeries", "name": parentTitle, "url": parentPath},
	}
	if detail.EpisodeCount != nil {
		schema["numberOfEpisodes"] = *detail.EpisodeCount
	}
	if imageURL != nil {
		schema["image"] = *imageURL
	}
	return RenderResponse{
		Title:          fmt.Sprintf("%s: Specials - Reviews & Watchlist | %s", parentTitle, siteName),
		Description:    description,
		CanonicalPath:  canonicalPath,
		RedirectPath:   redirectPath(requestedPath, canonicalPath),
		Robots:         reviewedRobots(specialsReviews),
		ImageURL:       imageURL,
		StructuredData: []map[string]any{schema, breadcrumb(parentTitle, parentPath, "Specials", canonicalPath)},
		Snapshot: Snapshot{
			Type:        "media",
			Label:       "TV Specials",
			Title:       detail.Title,
			Description: fullPointerOrFallback(detail.Overview, description),
			ImageURL:    imageURL,
			ImageAlt:    detail.Title + " Poster",
			Facts: compactFacts(
				"TV Season",
				"Season 0",
				intSuffix(detail.EpisodeCount, " special episodes"),
				ratingFact(detail.CommunityRating10),
			),
			Sections: communitySections(detail),
			Reviews:  snapshotReviews(specialsReviews),
			Links:    []SnapshotLink{{Label: parentTitle, Href: parentPath}},
		},
	}, nil
}

func (s *Service) episodeRender(ctx context.Context, tmdbID int, seasonNumber int, episodeNumber int, requestedPath string) (RenderResponse, error) {
	reviewVariant := "main"
	if seasonNumber == 0 {
		reviewVariant = "specials"
	}
	var (
		show           catalog.MediaDetail
		showErr        error
		episode        catalog.EpisodeDetail
		episodeErr     error
		episodeReviews []reviews.ReviewResponse
		reviewsErr     error
		wg             sync.WaitGroup
	)
	wg.Go(func() {
		show, showErr = s.deps.Catalog.MediaDetailWithoutCollection(ctx, "tv", tmdbID)
	})
	wg.Go(func() {
		episode, episodeErr = s.deps.Catalog.SeasonEpisode(ctx, "tv", tmdbID, seasonNumber, episodeNumber)
	})
	wg.Go(func() {
		episodeReviews, reviewsErr = s.publicReviews(ctx, "tv", tmdbID, reviewVariant, "episode", &seasonNumber, &episodeNumber)
	})
	wg.Wait()
	if err := cmp.Or(showErr, episodeErr, reviewsErr); err != nil {
		return RenderResponse{}, err
	}
	sectionLabel := "Season " + strconv.Itoa(seasonNumber)
	if seasonNumber == 0 {
		sectionLabel = "Specials"
	}
	description := summaryPointerOrFallback(episode.Overview, fmt.Sprintf("Track %s season %d episode %d on %s.", show.Title, seasonNumber, episodeNumber, siteName))
	if seasonNumber == 0 {
		description = summaryPointerOrFallback(episode.Overview, fmt.Sprintf("Track %s special episode %d on %s.", show.Title, episodeNumber, siteName))
	}
	imageURL := tmdbImage(episode.StillPath, "w780")
	fallbackImage := imageURL
	if fallbackImage == nil {
		fallbackImage = tmdbImage(show.PosterPath, "w500")
	}
	showPath := canonicalMediaPath("tv", tmdbID, show.Title)
	canonicalPath := canonicalEpisodePath(tmdbID, show.Title, seasonNumber, episodeNumber, episode.Title)
	parentPath := showPath
	parentLabel := show.Title
	if seasonNumber == 0 {
		parentPath = canonicalSpecialsPath(tmdbID, show.Title)
		parentLabel = show.Title + ": Specials"
	}
	schema := map[string]any{
		"@context":      "https://schema.org",
		"@type":         "TVEpisode",
		"name":          episode.Title,
		"description":   description,
		"episodeNumber": episodeNumber,
		"partOfSeason":  map[string]any{"@type": "TVSeason", "seasonNumber": seasonNumber},
		"partOfSeries":  map[string]any{"@type": "TVSeries", "name": show.Title},
	}
	if imageURL != nil {
		schema["image"] = *imageURL
	}
	return RenderResponse{
		Title:          fmt.Sprintf("%s - %s S%d E%d | %s", episode.Title, show.Title, seasonNumber, episodeNumber, siteName),
		Description:    description,
		CanonicalPath:  canonicalPath,
		RedirectPath:   redirectPath(requestedPath, canonicalPath),
		Robots:         reviewedRobots(episodeReviews),
		ImageURL:       fallbackImage,
		StructuredData: []map[string]any{schema, breadcrumb(parentLabel, parentPath, episode.Title, canonicalPath)},
		Snapshot: Snapshot{
			Type:        "episode",
			Label:       "TV Episode",
			Title:       episode.Title,
			Description: fullPointerOrFallback(episode.Overview, description),
			ImageURL:    imageURL,
			ImageAlt:    episode.Title + " Episode Still",
			Facts: compactFacts(
				sectionLabel,
				"Episode "+strconv.Itoa(episodeNumber),
				stringValue(episode.AirDate),
				intSuffix(episode.Runtime, " min"),
			),
			Reviews: snapshotReviews(episodeReviews),
			Links:   []SnapshotLink{{Label: parentLabel, Href: parentPath}},
		},
	}, nil
}

func (s *Service) profileRender(ctx context.Context, username string, requestedPath string) (RenderResponse, error) {
	profile, err := s.deps.Profiles.GetProfile(ctx, username)
	if err != nil {
		return RenderResponse{}, err
	}
	loggedTitles := profile.Stats.TotalMovies + profile.Stats.TotalShows
	description := summaryStringOrFallback(profile.Bio, fmt.Sprintf("%s tracks %d movies and TV shows on %s.", profile.Username, loggedTitles, siteName))
	canonicalPath := canonicalProfilePath(profile.Username)
	person := map[string]any{"@type": "Person", "name": profile.Username, "url": canonicalPath}
	if profile.AvatarURL != nil && strings.TrimSpace(*profile.AvatarURL) != "" {
		person["image"] = *profile.AvatarURL
	}
	schema := map[string]any{
		"@context":   "https://schema.org",
		"@type":      "ProfilePage",
		"name":       fmt.Sprintf("%s's Movie & TV Profile | %s", profile.Username, siteName),
		"url":        canonicalPath,
		"mainEntity": person,
	}
	var sections []SnapshotSection
	if isPublicVisibility(profile.Visibility) {
		collectionLinks, err := s.publicProfileCollectionLinks(ctx, profile.Username)
		if err != nil {
			return RenderResponse{}, err
		}
		if len(collectionLinks) > 0 {
			sections = append(sections, SnapshotSection{
				Heading: "Public collections",
				Links:   collectionLinks,
			})
		}
	}
	return RenderResponse{
		Title:          fmt.Sprintf("%s's Movie & TV Profile | %s", profile.Username, siteName),
		Description:    description,
		CanonicalPath:  canonicalPath,
		RedirectPath:   redirectPath(requestedPath, canonicalPath),
		Robots:         profileRobots(profile),
		ImageURL:       profile.AvatarURL,
		StructuredData: []map[string]any{schema, breadcrumb(profile.Username, canonicalPath)},
		Snapshot: Snapshot{
			Type:        "profile",
			Label:       "Profile",
			Title:       profile.Username,
			Description: description,
			ImageURL:    profile.AvatarURL,
			ImageAlt:    profile.Username + " Avatar",
			Facts: compactFacts(
				fmt.Sprintf("%d logged titles", loggedTitles),
				fmt.Sprintf("%d followers", profile.FollowersCount),
				fmt.Sprintf("%d following", profile.FollowingCount),
			),
			Sections: sections,
			Links:    []SnapshotLink{{Label: profile.Username + "'s reviews", Href: canonicalPath + "/reviews"}},
		},
	}, nil
}

func (s *Service) publicProfileCollectionLinks(ctx context.Context, username string) ([]SnapshotLink, error) {
	if s.deps.Collections == nil {
		return nil, nil
	}
	list, err := s.deps.Collections.ListUserCollections(ctx, username, nil)
	if err != nil {
		return nil, err
	}
	links := make([]SnapshotLink, 0, min(len(list), snapshotCollectionLimit))
	for _, item := range list {
		if len(links) >= snapshotCollectionLimit {
			break
		}
		if !isPublicVisibility(item.Visibility) || item.ItemCount < MinIndexableCollectionItems {
			continue
		}
		links = append(links, SnapshotLink{
			Label: item.Name,
			Href:  canonicalCollectionPath(username, item.Slug),
		})
	}
	return links, nil
}

func (s *Service) profileReviewsRender(ctx context.Context, username string, requestedPath string, pageNumber int) (RenderResponse, error) {
	profile, err := s.deps.Profiles.GetProfile(ctx, username)
	if err != nil {
		return RenderResponse{}, err
	}
	loggedTitles := profile.Stats.TotalMovies + profile.Stats.TotalShows
	description := summaryStringOrFallback(profile.Bio, fmt.Sprintf("%s has written %d movie and TV reviews on %s.", profile.Username, profile.Stats.ReviewsWritten, siteName))
	profilePath := canonicalProfilePath(profile.Username)
	canonicalPath := profilePath + "/reviews"
	robots := profileRobots(profile)
	if pageNumber > 5 {
		robots = noindexRobots
	}
	schema := map[string]any{
		"@context": "https://schema.org",
		"@type":    "ProfilePage",
		"name":     fmt.Sprintf("%s's Reviews | %s", profile.Username, siteName),
		"url":      canonicalPath,
		"mainEntity": map[string]any{
			"@type": "Person",
			"name":  profile.Username,
			"url":   profilePath,
		},
	}
	var userReviews []SnapshotReview
	if isPublicVisibility(profile.Visibility) {
		userReviews, err = s.publicUserReviewSnapshots(ctx, profile.Username, pageNumber)
		if err != nil {
			return RenderResponse{}, err
		}
	}
	return RenderResponse{
		Title:          fmt.Sprintf("%s's Reviews | %s", profile.Username, siteName),
		Description:    description,
		CanonicalPath:  canonicalPath,
		RedirectPath:   redirectPath(requestedPath, canonicalPath),
		Robots:         robots,
		ImageURL:       profile.AvatarURL,
		StructuredData: []map[string]any{schema, breadcrumb(profile.Username, profilePath, "Reviews", canonicalPath)},
		Snapshot: Snapshot{
			Type:           "profile",
			Label:          "Reviews",
			Title:          profile.Username + "'s Reviews",
			Description:    description,
			ImageURL:       profile.AvatarURL,
			ImageAlt:       profile.Username + " Avatar",
			ReviewsHeading: profile.Username + "'s reviews",
			Reviews:        userReviews,
			Facts: compactFacts(
				fmt.Sprintf("%d logged titles", loggedTitles),
				fmt.Sprintf("%d reviews", profile.Stats.ReviewsWritten),
				fmt.Sprintf("%d followers", profile.FollowersCount),
			),
			Links: []SnapshotLink{{Label: profile.Username, Href: profilePath}},
		},
	}, nil
}

func (s *Service) publicUserReviewSnapshots(ctx context.Context, username string, pageNumber int) ([]SnapshotReview, error) {
	if s.deps.Reviews == nil {
		return nil, nil
	}
	zeroBasedPage := 0
	if pageNumber > 1 {
		zeroBasedPage = pageNumber - 1
	}
	page, err := s.deps.Reviews.ListUserReviews(ctx, nil, username, zeroBasedPage, snapshotReviewLimit)
	if err != nil {
		return nil, err
	}
	items := make([]SnapshotReview, 0, len(page.Content))
	for _, review := range page.Content {
		if !isPublicVisibility(review.Visibility) || strings.TrimSpace(review.Body) == "" {
			continue
		}
		item := SnapshotReview{
			Author:    review.Author.Username,
			Subject:   review.Media.Title,
			Body:      excerpt(review.Body, snapshotReviewExcerptChars),
			Sentiment: sentimentLabel(review.Sentiment),
			Date:      formatSnapshotDate(review.CreatedAt),
		}
		if isIndexableReviewBody(review.Body) {
			item.Href = canonicalReviewPath(review.ID)
		}
		items = append(items, item)
	}
	return items, nil
}

func (s *Service) collectionRender(ctx context.Context, username string, slug string, requestedPath string) (RenderResponse, error) {
	collection, err := s.deps.Collections.GetUserCollection(ctx, username, slug, nil)
	if err != nil {
		return RenderResponse{}, err
	}
	description := summaryPointerOrFallback(collection.Description, fmt.Sprintf("%s is a %s collection with %d titles on %s.", collection.Name, collection.Owner.Username, collection.ItemCount, siteName))
	var imageURL *string
	if len(collection.Items) > 0 {
		imageURL = tmdbImage(collection.Items[0].PosterPath, "w500")
	}
	if imageURL == nil {
		imageURL = collection.Owner.AvatarURL
	}
	ownerPath := canonicalProfilePath(collection.Owner.Username)
	canonicalPath := canonicalCollectionPath(collection.Owner.Username, collection.Slug)
	links := make([]SnapshotLink, 0, min(len(collection.Items), 8))
	for _, item := range collection.Items[:min(len(collection.Items), 8)] {
		title := item.Title
		if item.ParentTitle != nil {
			title = *item.ParentTitle
		}
		links = append(links, SnapshotLink{Label: item.Title, Href: canonicalMediaPathForVariant(item.MediaType, int(item.TMDBID), title, item.MediaVariant)})
	}
	schema := map[string]any{
		"@context":      "https://schema.org",
		"@type":         "CollectionPage",
		"name":          collection.Name,
		"description":   description,
		"author":        map[string]any{"@type": "Person", "name": collection.Owner.Username},
		"numberOfItems": collection.ItemCount,
	}
	robots := visibilityRobots(collection.Visibility)
	if collection.ItemCount < MinIndexableCollectionItems {
		robots = noindexRobots
	}
	return RenderResponse{
		Title:          fmt.Sprintf("%s by %s | %s", collection.Name, collection.Owner.Username, siteName),
		Description:    description,
		CanonicalPath:  canonicalPath,
		RedirectPath:   redirectPath(requestedPath, canonicalPath),
		Robots:         robots,
		ImageURL:       imageURL,
		StructuredData: []map[string]any{schema, breadcrumb(collection.Owner.Username, ownerPath, collection.Name, canonicalPath)},
		Snapshot: Snapshot{
			Type:        "collection",
			Label:       "Collection",
			Title:       collection.Name,
			Description: description,
			ImageURL:    imageURL,
			ImageAlt:    collection.Name + " Collection Poster",
			Facts:       []string{fmt.Sprintf("%d %s", collection.ItemCount, plural(collection.ItemCount, "title", "titles"))},
			Links:       links,
		},
	}, nil
}

func (s *Service) reviewRender(ctx context.Context, reviewID string, canonicalPath string) (RenderResponse, error) {
	review, err := s.deps.Reviews.GetReview(ctx, nil, reviewID)
	if err != nil {
		return RenderResponse{}, err
	}
	subject := reviewSubject(review)
	description := summaryStringOrFallback(review.Body, fmt.Sprintf("%s reviewed %s on %s.", review.Author.Username, subject, siteName))
	imageURL := tmdbImage(review.Media.PosterPath, "w500")
	mediaTitle := review.Media.Title
	if review.Media.ParentTitle != nil {
		mediaTitle = *review.Media.ParentTitle
	}
	mediaPath := canonicalMediaPathForVariant(review.Media.MediaType, int(review.Media.TMDBID), mediaTitle, review.Media.MediaVariant)
	authorPath := canonicalProfilePath(review.Author.Username)
	itemType := "Movie"
	if review.Media.MediaType == "tv" {
		switch {
		case strings.EqualFold(review.TargetType, "episode"):
			itemType = "TVEpisode"
		case strings.EqualFold(review.TargetType, "season") || strings.EqualFold(review.Media.MediaVariant, "specials"):
			itemType = "TVSeason"
		default:
			itemType = "TVSeries"
		}
	}
	itemReviewed := map[string]any{"@type": itemType, "name": subject}
	if subject == review.Media.Title {
		itemReviewed["url"] = mediaPath
	} else {
		itemReviewed["partOfSeries"] = map[string]any{
			"@type": "TVSeries",
			"name":  mediaTitle,
			"url":   canonicalMediaPath("tv", int(review.Media.TMDBID), mediaTitle),
		}
	}
	if imageURL != nil {
		itemReviewed["image"] = *imageURL
	}
	schema := map[string]any{
		"@context":      "https://schema.org",
		"@type":         "Review",
		"url":           canonicalPath,
		"author":        map[string]any{"@type": "Person", "name": review.Author.Username, "url": authorPath},
		"itemReviewed":  itemReviewed,
		"reviewBody":    stripMarkdown(review.Body),
		"datePublished": review.CreatedAt,
		"dateModified":  review.UpdatedAt,
	}
	robots := visibilityRobots(review.Visibility)
	if !isIndexableReviewBody(review.Body) {
		robots = noindexRobots
	}
	return RenderResponse{
		Title:          fmt.Sprintf("%s's Review of %s | %s", review.Author.Username, subject, siteName),
		Description:    description,
		CanonicalPath:  canonicalPath,
		Robots:         robots,
		ImageURL:       imageURL,
		StructuredData: []map[string]any{schema, breadcrumb(review.Media.Title, mediaPath, "Review", canonicalPath)},
		Snapshot: Snapshot{
			Type:  "review",
			Label: "Review",
			Title: review.Author.Username + " on " + subject,
			// The full review is the page's unique content; the meta description
			// is the only place it should be truncated.
			Description: fullStringOrFallback(review.Body, description),
			ImageURL:    imageURL,
			ImageAlt:    review.Media.Title + " Poster",
			Facts: compactFacts(
				prefixedValue("Sentiment: ", review.Sentiment),
				fmt.Sprintf("%d upvotes", review.UpvoteCount),
				fmt.Sprintf("%d downvotes", review.DownvoteCount),
			),
			Links: []SnapshotLink{{Label: review.Media.Title, Href: mediaPath}, {Label: review.Author.Username, Href: authorPath}},
		},
	}, nil
}

// reviewSubject names what was reviewed, such as "Pond Show S1 E2".
func reviewSubject(review reviews.ReviewResponse) string {
	specials := strings.EqualFold(review.Media.MediaVariant, "specials")
	switch {
	case review.EpisodeNumber != nil && specials:
		return fmt.Sprintf("%s Episode %d", review.Media.Title, *review.EpisodeNumber)
	case review.EpisodeNumber != nil && review.SeasonNumber != nil:
		return fmt.Sprintf("%s S%d E%d", review.Media.Title, *review.SeasonNumber, *review.EpisodeNumber)
	case review.SeasonNumber != nil && !specials:
		return fmt.Sprintf("%s Season %d", review.Media.Title, *review.SeasonNumber)
	}
	return review.Media.Title
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

func mediaSchema(kind string, detail catalog.MediaDetail, canonicalPath string, imageURL *string, mediaReviews []reviews.ReviewResponse) map[string]any {
	schemaType := "Movie"
	if kind == "tv" {
		schemaType = "TVSeries"
	}
	schema := map[string]any{
		"@context":    "https://schema.org",
		"@type":       schemaType,
		"name":        detail.Title,
		"description": summaryPointerOrFallback(detail.Overview, detail.Title),
		"url":         canonicalPath,
	}
	if imageURL != nil {
		schema["image"] = *imageURL
	}
	if len(detail.Genres) > 0 {
		schema["genre"] = detail.Genres
	}
	if detail.ReleaseDate != nil && strings.TrimSpace(*detail.ReleaseDate) != "" {
		schema["datePublished"] = strings.TrimSpace(*detail.ReleaseDate)
	}
	if detail.Certification != nil && strings.TrimSpace(*detail.Certification) != "" {
		schema["contentRating"] = *detail.Certification
	}
	if detail.Runtime != nil && *detail.Runtime > 0 {
		schema["duration"] = fmt.Sprintf("PT%dM", *detail.Runtime)
	}
	// Only QuackTrack members' ratings may be marked up: Google's review snippet
	// policy forbids aggregating ratings from other sites such as TMDB.
	if detail.CommunityRating10 != nil && detail.CommunityRatingCount > 0 {
		schema["aggregateRating"] = map[string]any{
			"@type":       "AggregateRating",
			"ratingValue": math.Round(*detail.CommunityRating10*10) / 10,
			"ratingCount": detail.CommunityRatingCount,
			"bestRating":  10,
			"worstRating": 1,
		}
	}
	if len(detail.Directors) > 0 {
		directors := make([]map[string]any, 0, min(len(detail.Directors), 8))
		for _, person := range detail.Directors[:min(len(detail.Directors), 8)] {
			directors = append(directors, map[string]any{"@type": "Person", "name": person.Name})
		}
		schema["director"] = directors
	}
	if len(detail.Cast) > 0 {
		actors := make([]map[string]any, 0, min(len(detail.Cast), 8))
		for _, person := range detail.Cast[:min(len(detail.Cast), 8)] {
			actors = append(actors, map[string]any{"@type": "Person", "name": person.Name})
		}
		schema["actor"] = actors
	}
	if kind == "tv" {
		if detail.SeasonCount != nil {
			schema["numberOfSeasons"] = *detail.SeasonCount
		}
		if detail.EpisodeCount != nil {
			schema["numberOfEpisodes"] = *detail.EpisodeCount
		}
	}
	if len(mediaReviews) > 0 {
		reviewSchemas := make([]map[string]any, 0, len(mediaReviews))
		for _, r := range mediaReviews {
			body := stripMarkdown(r.Body)
			if body == "" {
				continue
			}
			entry := map[string]any{
				"@type":         "Review",
				"author":        map[string]any{"@type": "Person", "name": r.Author.Username, "url": canonicalProfilePath(r.Author.Username)},
				"reviewBody":    excerpt(body, snapshotReviewExcerptChars),
				"datePublished": r.CreatedAt,
				"dateModified":  r.UpdatedAt,
			}
			if isIndexableReviewBody(r.Body) {
				entry["url"] = canonicalReviewPath(r.ID)
			}
			reviewSchemas = append(reviewSchemas, entry)
		}
		if len(reviewSchemas) > 0 {
			schema["review"] = reviewSchemas
		}
	}
	return schema
}

func mediaSnapshot(kind string, detail catalog.MediaDetail, description string, imageURL *string) Snapshot {
	label := "Movie"
	altSuffix := " Movie Poster"
	if kind == "tv" {
		label = "TV"
		altSuffix = " TV Poster"
	}
	runtimeStr := ""
	if detail.Runtime != nil && *detail.Runtime > 0 {
		runtimeStr = fmt.Sprintf("%d mins", *detail.Runtime)
	}
	facts := compactFacts(
		label,
		stringValue(detail.Status),
		stringValue(detail.Certification),
		stringValue(detail.ReleaseDate),
		runtimeStr,
		strings.Join(detail.Genres, ", "),
		stringValue(detail.NetworkOrStudio),
		ratingFact(detail.CommunityRating10),
	)
	sections := communitySections(detail)
	// Director and cast are plain text, not links to person pages: those are
	// noindex, and linking them opened an unbounded crawl path through all of TMDB.
	if len(detail.Directors) > 0 {
		directors := make([]string, 0, min(len(detail.Directors), snapshotCastLimit))
		for _, person := range detail.Directors[:min(len(detail.Directors), snapshotCastLimit)] {
			directors = append(directors, person.Name)
		}
		heading := "Director"
		if len(directors) > 1 {
			heading = "Directors"
		}
		sections = append(sections, SnapshotSection{Heading: heading, Paragraphs: []string{strings.Join(directors, ", ")}})
	}
	if len(detail.Cast) > 0 {
		cast := make([]string, 0, min(len(detail.Cast), snapshotCastLimit))
		for _, person := range detail.Cast[:min(len(detail.Cast), snapshotCastLimit)] {
			cast = append(cast, castLabel(person))
		}
		sections = append(sections, SnapshotSection{Heading: "Cast", Paragraphs: []string{strings.Join(cast, ", ")}})
	}
	if kind == "tv" {
		seasons := []string{}
		for _, season := range detail.Seasons {
			if season.SeasonNumber <= 0 || len(seasons) >= snapshotSeasonLimit {
				continue
			}
			seasons = append(seasons, seasonSummary(season))
		}
		if len(seasons) > 0 {
			sections = append(sections, SnapshotSection{Heading: "Seasons", Paragraphs: seasons})
		}
	}
	return Snapshot{
		Type:        "media",
		Label:       label,
		Title:       detail.Title,
		Description: description,
		ImageURL:    imageURL,
		ImageAlt:    detail.Title + altSuffix,
		Facts:       facts,
		Sections:    sections,
		Links:       []SnapshotLink{{Label: "Browse more movies and TV shows", Href: "/browse"}},
	}
}

// communitySections summarizes QuackTrack members' ratings of a title.
func communitySections(detail catalog.MediaDetail) []SnapshotSection {
	if detail.CommunityRating10 == nil || detail.CommunityRatingCount <= 0 {
		return nil
	}
	return []SnapshotSection{{
		Heading: "QuackTrack community rating",
		Paragraphs: []string{fmt.Sprintf(
			"%s is rated %.1f/10 by %d QuackTrack %s.",
			detail.Title,
			*detail.CommunityRating10,
			detail.CommunityRatingCount,
			plural(int(detail.CommunityRatingCount), "member", "members"),
		)},
	}}
}

func seasonSummary(season catalog.MediaSeason) string {
	name := strings.TrimSpace(season.Name)
	if name == "" {
		name = "Season " + strconv.Itoa(season.SeasonNumber)
	}
	parts := []string{name}
	if season.EpisodeCount > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", season.EpisodeCount, plural(season.EpisodeCount, "episode", "episodes")))
	}
	if season.AirDate != nil && len(*season.AirDate) >= 4 {
		parts = append(parts, "first aired "+*season.AirDate)
	}
	if season.CommunityRating10 != nil && season.CommunityRatingCount > 0 {
		parts = append(parts, fmt.Sprintf("rated %.1f/10 by QuackTrack members", *season.CommunityRating10))
	}
	return strings.Join(parts, " · ")
}

func breadcrumb(currentName string, currentHref string, rest ...string) map[string]any {
	items := []map[string]any{breadcrumbItem(1, "Home", "/"), breadcrumbItem(2, currentName, currentHref)}
	if len(rest) >= 2 {
		items = append(items, breadcrumbItem(3, rest[0], rest[1]))
	}
	return map[string]any{
		"@context":        "https://schema.org",
		"@type":           "BreadcrumbList",
		"itemListElement": items,
	}
}

func breadcrumbItem(position int, name string, href string) map[string]any {
	return map[string]any{
		"@type":    "ListItem",
		"position": position,
		"item":     map[string]any{"@id": href, "name": name},
	}
}

func profileRobots(profile Profile) string {
	loggedTitles := profile.Stats.TotalMovies + profile.Stats.TotalShows
	if !isPublicVisibility(profile.Visibility) || loggedTitles < 5 || profile.Stats.ReviewsWritten <= 0 {
		return noindexRobots
	}
	return indexRobots
}

func visibilityRobots(visibility string) string {
	if isPublicVisibility(visibility) {
		return indexRobots
	}
	return noindexRobots
}

func isPublicVisibility(visibility string) bool {
	return visibility == "" || strings.EqualFold(visibility, "public")
}

func isPublicMediaType(value string) bool {
	return value == "movie" || value == "tv"
}

var profileTabs = map[string]bool{
	"overview":    true,
	"movies":      true,
	"shows":       true,
	"stats":       true,
	"social":      true,
	"followers":   true,
	"following":   true,
	"collections": true,
}

func parseIDSlug(raw string, label string) (int, error) {
	idPart, _, _ := strings.Cut(raw, "-")
	return parsePositiveInt(idPart, label)
}

func parsePositiveInt(raw string, label string) (int, error) {
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 0, NewHTTPError(http.StatusNotFound, "Invalid "+label)
	}
	return value, nil
}

func parseNonNegativeInt(raw string, label string) (int, error) {
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, NewHTTPError(http.StatusNotFound, "Invalid "+label)
	}
	return value, nil
}

func parseReviewID(raw string) (string, error) {
	// A 36-character ID that parses can only be the dashed form.
	if _, err := uuid.Parse(raw); err != nil || len(raw) != 36 {
		return "", NewHTTPError(http.StatusNotFound, "Invalid review route")
	}
	return raw, nil
}

func pathSegments(canonicalPath string) []string {
	trimmed := strings.TrimPrefix(canonicalPath, "/")
	if strings.TrimSpace(trimmed) == "" {
		return []string{}
	}
	return strings.Split(trimmed, "/")
}

func decodeSegment(value string) string {
	decoded, err := url.PathUnescape(value)
	if err != nil {
		return value
	}
	return decoded
}

func reviewPageNumber(rawPath string) int {
	parsed, err := url.Parse(rawPath)
	if err != nil {
		return 1
	}
	page, err := strconv.Atoi(parsed.Query().Get("page"))
	if err != nil || page < 1 {
		return 1
	}
	return page
}

func canonicalMediaPath(kind string, tmdbID int, title string) string {
	return "/" + kind + "/" + strconv.Itoa(tmdbID) + "-" + slugify(title)
}

func canonicalMediaPathForVariant(kind string, tmdbID int, title string, variant string) string {
	if kind == "tv" && strings.EqualFold(variant, "specials") {
		return canonicalSpecialsPath(tmdbID, title)
	}
	return canonicalMediaPath(kind, tmdbID, title)
}

func canonicalSpecialsPath(tmdbID int, showTitle string) string {
	return canonicalMediaPath("tv", tmdbID, strings.TrimSuffix(showTitle, ": Specials")) + "/specials"
}

func canonicalEpisodePath(tmdbID int, showTitle string, seasonNumber int, episodeNumber int, episodeTitle string) string {
	if seasonNumber == 0 {
		return canonicalSpecialsPath(tmdbID, showTitle) + "/episode/" + strconv.Itoa(episodeNumber) + "-" + slugify(episodeTitle)
	}
	return canonicalMediaPath("tv", tmdbID, showTitle) + "/season/" + strconv.Itoa(seasonNumber) + "/episode/" + strconv.Itoa(episodeNumber) + "-" + slugify(episodeTitle)
}

func canonicalPersonPath(personID int, name string) string {
	return "/people/" + strconv.Itoa(personID) + "-" + slugify(name)
}

func canonicalProfilePath(username string) string {
	return "/user/" + url.PathEscape(username)
}

func canonicalCollectionPath(username string, collectionSlug string) string {
	return canonicalProfilePath(username) + "/collection/" + url.PathEscape(collectionSlug)
}

func canonicalReviewPath(reviewID string) string {
	return "/reviews/" + url.PathEscape(reviewID)
}

func isIndexableReviewBody(body string) bool {
	return utf8.RuneCountInString(strings.TrimSpace(body)) >= MinIndexableReviewChars
}

var sentimentLabels = map[string]string{"good": "Good", "meh": "Meh", "bad": "Bad"}

func sentimentLabel(sentiment *string) string {
	if sentiment == nil {
		return ""
	}
	return sentimentLabels[strings.ToLower(strings.TrimSpace(*sentiment))]
}

func formatSnapshotDate(raw string) string {
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return parsed.UTC().Format("January 2, 2006")
}

// excerpt shortens text to at most maxRunes runes, breaking on a word
// boundary when one is close, so multi-byte text is never split mid-rune.
func excerpt(value string, maxRunes int) string {
	value = strings.TrimSpace(value)
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	cut := string(runes[:maxRunes-1])
	if index := strings.LastIndexAny(cut, " \n\t"); index > len(cut)/2 {
		cut = cut[:index]
	}
	return strings.TrimSpace(cut) + "…"
}

func redirectPath(requestedPath string, canonicalPath string) *string {
	if requestedPath == canonicalPath {
		return nil
	}
	return &canonicalPath
}

func fullPointerOrFallback(raw *string, fallback string) string {
	return fullStringOrFallback(stringValue(raw), fallback)
}

func fullStringOrFallback(raw string, fallback string) string {
	if value := strings.TrimSpace(raw); value != "" {
		return value
	}
	return fallback
}

func summaryPointerOrFallback(raw *string, fallback string) string {
	return summaryStringOrFallback(stringValue(raw), fallback)
}

func summaryStringOrFallback(raw string, fallback string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		value = fallback
	}
	return trimSummary(value)
}

var (
	markdownImagePattern  = regexp.MustCompile(`!\[[^\]]*]\([^)]+\)`)
	markdownLinkPattern   = regexp.MustCompile(`\[([^\]]+)]\([^)]+\)`)
	markdownSyntaxPattern = regexp.MustCompile(`[*_~` + "`" + `>#|]`)
	whitespacePattern     = regexp.MustCompile(`\s+`)
)

func stripMarkdown(value string) string {
	cleaned := markdownImagePattern.ReplaceAllString(value, "")
	cleaned = markdownLinkPattern.ReplaceAllString(cleaned, "$1")
	cleaned = markdownSyntaxPattern.ReplaceAllString(cleaned, "")
	cleaned = whitespacePattern.ReplaceAllString(cleaned, " ")
	return strings.TrimSpace(cleaned)
}

func trimSummary(value string) string {
	return excerpt(stripMarkdown(value), metaDescriptionMaxRunes)
}

func tmdbImage(path *string, size string) *string {
	if path == nil || strings.TrimSpace(*path) == "" {
		return nil
	}
	value := strings.TrimSpace(*path)
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return &value
	}
	if !strings.HasPrefix(value, "/") {
		value = "/" + value
	}
	value = tmdbImageBase + "/" + size + value
	return &value
}

func castLabel(person catalog.MediaCast) string {
	if person.Character == nil || strings.TrimSpace(*person.Character) == "" {
		return person.Name
	}
	return person.Name + " as " + *person.Character
}

func compactFacts(values ...string) []string {
	seen := map[string]bool{}
	facts := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		facts = append(facts, value)
	}
	return facts
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func intSuffix(value *int, suffix string) string {
	if value == nil {
		return ""
	}
	return strconv.Itoa(*value) + suffix
}

func ratingFact(value *float64) string {
	if value == nil {
		return ""
	}
	return fmt.Sprintf("Community rating %.1f/10", *value)
}

func prefixedValue(prefix string, value *string) string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return ""
	}
	return prefix + *value
}

func plural(count int, singular string, plural string) string {
	if count == 1 {
		return singular
	}
	return plural
}

type sitemapIndexEntry struct {
	Loc string `xml:"loc"`
}

func appendSitemapPages(items []sitemapIndexEntry, siteURL string, prefix string, count int64, pageSize int) []sitemapIndexEntry {
	pages := (int(count) + pageSize - 1) / pageSize
	for page := 1; page <= pages; page++ {
		items = append(items, sitemapIndexEntry{Loc: siteURL + "/" + prefix + "_" + strconv.Itoa(page) + ".xml"})
	}
	return items
}

func urlSetXML(urls []sitemapURL) (string, error) {
	root := struct {
		XMLName xml.Name     `xml:"urlset"`
		Xmlns   string       `xml:"xmlns,attr"`
		URLs    []sitemapURL `xml:"url"`
	}{Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9", URLs: urls}
	return xmlString(root)
}

func xmlString(value any) (string, error) {
	var buffer bytes.Buffer
	buffer.WriteString(xml.Header)
	encoder := xml.NewEncoder(&buffer)
	if err := encoder.Encode(value); err != nil {
		return "", err
	}
	if err := encoder.Flush(); err != nil {
		return "", err
	}
	return buffer.String(), nil
}

func mediaPath(item SitemapMedia) string {
	return canonicalMediaPathForVariant(item.MediaType, int(item.TMDBID), item.Title, item.Variant)
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(value string) string {
	normalized := value
	if !isASCII(value) {
		t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
		normalized, _, _ = transform.String(t, value)
	}
	normalized = strings.ToLower(strings.ReplaceAll(normalized, "&", " and "))
	slug := strings.Trim(nonSlug.ReplaceAllString(normalized, "-"), "-")
	if slug == "" {
		return "untitled"
	}
	return slug
}

func isASCII(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func hasNonRootTrailingSlash(raw string) bool {
	path, _, _ := strings.Cut(strings.TrimSpace(raw), "?")
	return len(path) > 1 && strings.HasSuffix(path, "/")
}

func normalizePath(raw string) string {
	path := strings.TrimSpace(raw)
	if path == "" {
		return "/browse"
	}
	path, _, _ = strings.Cut(path, "?")
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if path == "/" {
		return "/"
	}
	return strings.TrimRight(path, "/")
}
