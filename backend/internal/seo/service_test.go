package seo

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/collections"
	"quacktrack/backend/internal/reviews"
	"quacktrack/backend/internal/testutil"
)

func TestRobotsAndSitemapIndex(t *testing.T) {
	store := &fakeStore{movieCount: 6000, tvCount: 1, userCount: 0}
	service := NewService(Config{SiteURL: "https://quacktrack.test", SitemapPageSize: 5000}, store)

	robots := service.RobotsTxt()
	if !strings.Contains(robots, "Disallow: /api/") || !strings.Contains(robots, "Sitemap: https://quacktrack.test/sitemap_index.xml") {
		t.Fatalf("robots = %q, want disallow rules and sitemap", robots)
	}
	if !strings.Contains(robots, "User-agent: meta-externalagent\nDisallow: /\n") {
		t.Fatalf("robots = %q, want meta-externalagent disallowed", robots)
	}

	xml, err := service.SitemapIndex(context.Background())
	if err != nil {
		t.Fatalf("SitemapIndex returned error: %v", err)
	}
	for _, fragment := range []string{"sitemap_pages.xml", "sitemap_movies_1.xml", "sitemap_movies_2.xml", "sitemap_tv_1.xml"} {
		if !strings.Contains(xml, fragment) {
			t.Fatalf("sitemap index = %s, missing %s", xml, fragment)
		}
	}
	if strings.Contains(xml, "sitemap_users_1.xml") {
		t.Fatalf("sitemap index = %s, should omit empty user sitemap", xml)
	}

	pagesXML, err := service.PagesSitemap()
	if err != nil {
		t.Fatalf("PagesSitemap returned error: %v", err)
	}
	for _, page := range []string{"/", "/browse", "/about", "/contact", "/privacy", "/terms"} {
		expected := "https://quacktrack.test" + page
		if !strings.Contains(pagesXML, expected) {
			t.Fatalf("pages sitemap = %s, missing %s", pagesXML, expected)
		}
	}
}

func TestMediaAndUserSitemaps(t *testing.T) {
	updated := time.Date(2026, 5, 16, 12, 0, 0, 0, time.UTC)
	store := &fakeStore{
		media: []SitemapMedia{{MediaType: "movie", TMDBID: 11, Title: "Duck & Cover", Variant: "main", UpdatedAt: updated}},
		users: []SitemapUser{{Username: "Duck Fan", UpdatedAt: updated}},
	}
	service := NewService(Config{SiteURL: "https://quacktrack.test"}, store)

	mediaXML, err := service.MediaSitemap(context.Background(), "movie", 1)
	if err != nil {
		t.Fatalf("MediaSitemap returned error: %v", err)
	}
	if !strings.Contains(mediaXML, "https://quacktrack.test/movie/11-duck-and-cover") || !strings.Contains(mediaXML, "2026-05-16T12:00:00Z") {
		t.Fatalf("media sitemap = %s, want media URL and lastmod", mediaXML)
	}

	userXML, err := service.UserSitemap(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserSitemap returned error: %v", err)
	}
	if !strings.Contains(userXML, "https://quacktrack.test/user/Duck%20Fan") {
		t.Fatalf("user sitemap = %s, want escaped username", userXML)
	}

	_, err = service.MediaSitemap(context.Background(), "movie", 0)
	testutil.AssertHTTPError(t, err, http.StatusNotFound, "Sitemap pages are one-based")
}

func render(t *testing.T, service *Service, path string) RenderResponse {
	t.Helper()
	response, err := service.RenderForPath(context.Background(), path)
	if err != nil {
		t.Fatalf("RenderForPath(%s) returned error: %v", path, err)
	}
	return response
}

func TestBrowseRender(t *testing.T) {
	service := NewService(Config{}, &fakeStore{})

	response := render(t, service, "/")
	if response.CanonicalPath != "/" || response.Robots != "index,follow" || response.Snapshot.Type != "website" {
		t.Fatalf("response = %#v, want home SEO payload with canonical /", response)
	}
	if response.RedirectPath != nil {
		t.Fatalf("RedirectPath = %q, want nil: the homepage must serve a 200 with a canonical link, not a 301", *response.RedirectPath)
	}

	browseResp := render(t, service, "/browse")
	if browseResp.CanonicalPath != "/browse" || browseResp.Robots != "index,follow" {
		t.Fatalf("browseResp = %#v, want browse SEO payload with canonical /browse", browseResp)
	}

	_, err := service.RenderForPath(context.Background(), "/unknown")
	testutil.AssertHTTPError(t, err, http.StatusNotFound, "SEO payload not available for this route")

	_, err = service.RenderForPath(context.Background(), "/reviews/zzzzzzzz-e89b-12d3-a456-426614174000")
	testutil.AssertHTTPError(t, err, http.StatusNotFound, "Invalid review route")
}

func TestMediaRenderUsesCatalogAndCanonicalSlug(t *testing.T) {
	year := 2026
	poster := "/poster.png"
	overview := "A precise overview."
	rating := 8.4
	service := NewService(Config{}, &fakeStore{}, Dependencies{Catalog: &fakeCatalog{media: catalog.MediaDetail{
		ID:                   101,
		MediaType:            "movie",
		Title:                "Duck & Cover",
		Overview:             &overview,
		ReleaseYear:          &year,
		PosterPath:           &poster,
		CommunityRating10:    &rating,
		CommunityRatingCount: 7,
		Genres:               []string{"Drama"},
		Directors:            []catalog.MediaDirector{{ID: 11, Name: "Nora Vance"}},
		Cast:                 []catalog.MediaCast{{ID: 1, Name: "Elaine Vosse"}},
	}}})

	response := render(t, service, "/movie/101-old-title")
	if response.CanonicalPath != "/movie/101-duck-and-cover" || response.RedirectPath == nil || *response.RedirectPath != response.CanonicalPath {
		t.Fatalf("response = %#v, want canonical movie redirect", response)
	}
	if response.Title != "Duck & Cover (2026) - Cast, Reviews & Watchlist | QuackTrack" || response.ImageURL == nil || *response.ImageURL != "https://image.tmdb.org/t/p/w500/poster.png" {
		t.Fatalf("response = %#v, want media SEO title and image", response)
	}
	if response.StructuredData[0]["@type"] != "Movie" || response.Snapshot.Type != "media" {
		t.Fatalf("response = %#v, want movie schema and media snapshot", response)
	}
	directors, ok := response.StructuredData[0]["director"].([]map[string]any)
	if !ok || len(directors) != 1 || directors[0]["name"] != "Nora Vance" {
		t.Fatalf("movie schema director = %#v, want Nora Vance", response.StructuredData[0]["director"])
	}
	directorSectionIdx := -1
	castSectionIdx := -1
	for i, section := range response.Snapshot.Sections {
		if section.Heading == "Director" {
			directorSectionIdx = i
		}
		if section.Heading == "Cast" {
			castSectionIdx = i
		}
	}
	if directorSectionIdx < 0 || castSectionIdx < 0 || directorSectionIdx >= castSectionIdx {
		t.Fatalf("snapshot sections = %#v, want Director before Cast", response.Snapshot.Sections)
	}
}

func TestPersonRender(t *testing.T) {
	bio := "A famous duck actor."
	dept := "Acting"
	service := NewService(Config{}, &fakeStore{}, Dependencies{Catalog: &fakeCatalog{person: catalog.PersonDetail{
		ID:                 19292,
		Name:               "Donald Duck",
		Biography:          &bio,
		KnownForDepartment: &dept,
		CombinedCredits: []catalog.PersonCredit{
			{ID: 101, MediaType: "movie", Title: "Duck & Cover"},
		},
	}}})

	response := render(t, service, "/people/19292-donald-duck")
	if response.CanonicalPath != "/people/19292-donald-duck" || response.Title != "Donald Duck - Credits & Biography | QuackTrack" {
		t.Fatalf("response = %#v, want person SEO payload", response)
	}
	if response.Robots != "noindex,follow" {
		t.Fatalf("person robots = %q, want noindex,follow", response.Robots)
	}
	if response.Snapshot.Type != "person" || len(response.Snapshot.Links) != 0 {
		t.Fatalf("response.Snapshot = %#v, want person snapshot without credit links", response.Snapshot)
	}
	if len(response.Snapshot.Sections) != 1 || response.Snapshot.Sections[0].Paragraphs[0] != "Duck & Cover" {
		t.Fatalf("response.Snapshot.Sections = %#v, want credits listed as text", response.Snapshot.Sections)
	}
}

func TestStaticRenders(t *testing.T) {
	service := NewService(Config{}, &fakeStore{})

	for _, tc := range []struct {
		path  string
		title string
	}{
		{"/about", "About Us | QuackTrack"},
		{"/contact", "Contact Us | QuackTrack"},
		{"/privacy", "Privacy Policy | QuackTrack"},
		{"/terms", "Terms of Service | QuackTrack"},
	} {
		response := render(t, service, tc.path)
		if response.CanonicalPath != tc.path || response.Title != tc.title {
			t.Fatalf("response for %s = %#v, want title %q", tc.path, response, tc.title)
		}
	}
}

func TestProfileRenderNoindexesThinProfiles(t *testing.T) {
	service := NewService(Config{}, &fakeStore{}, Dependencies{Profiles: &fakeProfiles{profile: Profile{
		Username:       "Duck Fan",
		Bio:            "",
		FollowersCount: 2,
		FollowingCount: 3,
		Visibility:     "public",
		Stats:          ProfileStats{TotalMovies: 2, TotalShows: 1, ReviewsWritten: 0},
	}}})

	response := render(t, service, "/u/Duck%20Fan/reviews?page=6")
	if response.CanonicalPath != "/user/Duck%20Fan/reviews" || response.Robots != "noindex,follow" {
		t.Fatalf("response = %#v, want canonical noindex profile reviews", response)
	}
}

func TestProfileTabRenderCanonicalizesToProfile(t *testing.T) {
	service := NewService(Config{}, &fakeStore{}, Dependencies{Profiles: &fakeProfiles{profile: Profile{
		Username:   "duckfan",
		Visibility: "public",
		Stats:      ProfileStats{TotalMovies: 5, TotalShows: 2, ReviewsWritten: 3},
	}}})

	response := render(t, service, "/user/duckfan/followers")
	if response.CanonicalPath != "/user/duckfan" || response.RedirectPath != nil {
		t.Fatalf("response = %#v, want tab canonicalized to profile without redirect", response)
	}

	_, err := service.RenderForPath(context.Background(), "/user/duckfan/not-a-tab")
	testutil.AssertHTTPError(t, err, http.StatusNotFound, "SEO payload not available for this route")
}

func TestCollectionAndReviewRenderVisibilityRobots(t *testing.T) {
	description := "Private favorites."
	poster := "/poster.png"
	service := NewService(Config{}, &fakeStore{}, Dependencies{
		Collections: &fakeCollections{collection: collections.CollectionDetailResponse{
			Owner:       collections.UserSummaryResponse{Username: "Duck Fan"},
			Name:        "Best Episodes",
			Slug:        "best-episodes",
			Description: &description,
			ItemCount:   MinIndexableCollectionItems,
			Visibility:  "private",
			Items: []collections.CollectionItemResponse{{
				MediaType: "tv", TMDBID: 22, Title: "Pond Show", PosterPath: &poster, MediaVariant: "main",
			}},
		}},
		Reviews: &fakeReviews{review: reviews.ReviewResponse{
			ID:   "123e4567-e89b-12d3-a456-426614174000",
			Body: strings.Repeat("A thoughtful review. ", 10),
			Author: reviews.ActorSummary{
				Username: "Duck Fan",
			},
			Media:      reviews.MediaSummary{MediaType: "movie", TMDBID: 11, Title: "Duck Movie", PosterPath: &poster, MediaVariant: "main"},
			Visibility: "private",
		}},
	})

	collection := render(t, service, "/user/Duck%20Fan/collection/best-episodes")
	if collection.Robots != "noindex,follow" || collection.Snapshot.Type != "collection" {
		t.Fatalf("collection = %#v, want private collection snapshot", collection)
	}

	review := render(t, service, "/reviews/123e4567-e89b-12d3-a456-426614174000")
	if review.Robots != "noindex,follow" || review.Snapshot.Type != "review" {
		t.Fatalf("review = %#v, want private review snapshot", review)
	}
}

func TestMediaRenderIndexedOnlyWithPublicReviews(t *testing.T) {
	year := 2026
	poster := "/poster.png"
	overview := "An overview."
	catalogDep := &fakeCatalog{media: catalog.MediaDetail{
		ID:          101,
		MediaType:   "movie",
		Title:       "Duck & Cover",
		Overview:    &overview,
		ReleaseYear: &year,
		PosterPath:  &poster,
	}}
	publicReview := reviews.ReviewResponse{ID: "11111111-1111-1111-1111-111111111111", Author: reviews.ActorSummary{Username: "duckfan"}, Body: "Loved it.", Visibility: "public"}
	privateReview := reviews.ReviewResponse{ID: "22222222-2222-2222-2222-222222222222", Author: reviews.ActorSummary{Username: "secret"}, Body: "Loved it.", Visibility: "private"}

	cases := []struct {
		name    string
		path    string
		reviews []reviews.ReviewResponse
		want    string
	}{
		// A title someone merely tracked is TMDB metadata and nothing else.
		{"title without reviews", "/movie/101-duck-and-cover", nil, "noindex,follow"},
		{"title with only private reviews", "/movie/101-duck-and-cover", []reviews.ReviewResponse{privateReview}, "noindex,follow"},
		{"title with a public review", "/movie/101-duck-and-cover", []reviews.ReviewResponse{privateReview, publicReview}, "index,follow"},
		{"specials without reviews", "/tv/101-duck-and-cover/specials", nil, "noindex,follow"},
		{"specials with a public review", "/tv/101-duck-and-cover/specials", []reviews.ReviewResponse{publicReview}, "index,follow"},
	}
	for _, tc := range cases {
		service := NewService(Config{}, &fakeStore{}, Dependencies{Catalog: catalogDep, Reviews: &fakeReviews{list: tc.reviews}})
		response, err := service.RenderForPath(context.Background(), tc.path)
		if err != nil {
			t.Fatalf("%s: RenderForPath returned error: %v", tc.name, err)
		}
		if response.Robots != tc.want {
			t.Fatalf("%s: Robots = %q, want %q", tc.name, response.Robots, tc.want)
		}
		if (response.Robots == "index,follow") != (len(response.Snapshot.Reviews) > 0) {
			t.Fatalf("%s: Robots = %q with %d snapshot reviews; indexed pages must show the reviews that earned it", tc.name, response.Robots, len(response.Snapshot.Reviews))
		}
	}
}

type fakeStore struct {
	mu              sync.Mutex
	movieCount      int64
	tvCount         int64
	userCount       int64
	reviewCount     int64
	collectionCount int64
	media           []SitemapMedia
	popularMedia    []SitemapMedia
	popularErr      error
	users           []SitemapUser
	reviews         []SitemapReview
	collections     []SitemapCollection
	// popularLimits records the limit of each ListPopularMedia call.
	popularLimits []int
}

type fakeCatalog struct {
	media   catalog.MediaDetail
	episode catalog.EpisodeDetail
	person  catalog.PersonDetail
}

func (f *fakeCatalog) MediaDetailWithoutCollection(context.Context, string, int) (catalog.MediaDetail, error) {
	return f.media, nil
}

func (f *fakeCatalog) SpecialsDetail(context.Context, int) (catalog.MediaDetail, error) {
	return catalog.MediaDetail{}, nil
}

func (f *fakeCatalog) SeasonEpisode(context.Context, string, int, int, int) (catalog.EpisodeDetail, error) {
	return f.episode, nil
}

func (f *fakeCatalog) PersonDetail(context.Context, int) (catalog.PersonDetail, error) {
	return f.person, nil
}

type fakeProfiles struct {
	profile Profile
}

func (f *fakeProfiles) GetProfile(context.Context, string) (Profile, error) {
	return f.profile, nil
}

type fakeCollections struct {
	collection collections.CollectionDetailResponse
	list       []collections.CollectionSummaryResponse
}

func (f *fakeCollections) GetUserCollection(context.Context, string, string, *string) (collections.CollectionDetailResponse, error) {
	return f.collection, nil
}

func (f *fakeCollections) ListUserCollections(context.Context, string, *string) ([]collections.CollectionSummaryResponse, error) {
	return f.list, nil
}

type fakeReviews struct {
	review      reviews.ReviewResponse
	list        []reviews.ReviewResponse
	userReviews []reviews.ReviewResponse
	listErr     error
	queries     []reviewQuery
}

type reviewQuery struct {
	variant       string
	targetType    string
	seasonNumber  *int
	episodeNumber *int
}

func (f *fakeReviews) GetReview(context.Context, *string, string) (reviews.ReviewResponse, error) {
	return f.review, nil
}

func (f *fakeReviews) ListReviews(_ context.Context, _ *string, _ string, _ int64, variant string, targetType string, seasonNumber *int, episodeNumber *int, _ string, _ int, _ int) (reviews.PagedResponse[reviews.ReviewResponse], error) {
	f.queries = append(f.queries, reviewQuery{variant: variant, targetType: targetType, seasonNumber: seasonNumber, episodeNumber: episodeNumber})
	if f.listErr != nil {
		return reviews.PagedResponse[reviews.ReviewResponse]{}, f.listErr
	}
	return reviews.PagedResponse[reviews.ReviewResponse]{Content: f.list}, nil
}

func (f *fakeReviews) ListUserReviews(context.Context, *string, string, int, int) (reviews.PagedResponse[reviews.ReviewResponse], error) {
	if f.listErr != nil {
		return reviews.PagedResponse[reviews.ReviewResponse]{}, f.listErr
	}
	return reviews.PagedResponse[reviews.ReviewResponse]{Content: f.userReviews}, nil
}

func (f *fakeStore) CountSitemapIndexCtx(context.Context) (int64, int64, int64, int64, int64, error) {
	return f.movieCount, f.tvCount, f.userCount, f.reviewCount, f.collectionCount, nil
}

func (f *fakeStore) ListSitemapMediaCtx(context.Context, string, int, int) ([]SitemapMedia, error) {
	return f.media, nil
}

func (f *fakeStore) ListSitemapUsersCtx(context.Context, int, int) ([]SitemapUser, error) {
	return f.users, nil
}

func (f *fakeStore) ListPopularMedia(_ context.Context, mediaType string, limit int) ([]SitemapMedia, error) {
	f.mu.Lock()
	f.popularLimits = append(f.popularLimits, limit)
	f.mu.Unlock()
	items := []SitemapMedia{}
	for _, item := range f.popularMedia {
		if item.MediaType == mediaType {
			items = append(items, item)
		}
	}
	return items, f.popularErr
}

func (f *fakeStore) ListSitemapReviewsCtx(context.Context, int, int) ([]SitemapReview, error) {
	return f.reviews, nil
}

func (f *fakeStore) ListRecentSitemapReviews(context.Context, int) ([]SitemapReview, error) {
	return f.reviews, nil
}

func (f *fakeStore) ListSitemapCollectionsCtx(_ context.Context, limit int, offset int) ([]SitemapCollection, error) {
	if offset >= len(f.collections) {
		return []SitemapCollection{}, nil
	}
	end := min(offset+limit, len(f.collections))
	return f.collections[offset:end], nil
}

func TestSlugify(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"Pokémon", "pokemon"},
		{"Amélie", "amelie"},
		{"WALL·E & Eve", "wall-e-and-eve"},
		{"The Lord of the Rings: The Fellowship of the Ring", "the-lord-of-the-rings-the-fellowship-of-the-ring"},
		{"   ", "untitled"},
		{"---", "untitled"},
		{"A & B & C", "a-and-b-and-c"},
	}
	for _, tc := range cases {
		got := slugify(tc.input)
		if got != tc.want {
			t.Errorf("slugify(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestMediaRenderShowsCommunityContentWithoutPersonLinks(t *testing.T) {
	overview := "An overview."
	community := 8.24
	tmdbRating := 7.9
	tmdbVotes := 32000
	character := "Duck"
	good := "good"
	longBody := strings.Repeat("A thoughtful and detailed review. ", 5)
	reviewDeps := &fakeReviews{list: []reviews.ReviewResponse{
		{ID: "11111111-1111-1111-1111-111111111111", Author: reviews.ActorSummary{Username: "longform"}, Body: longBody, Sentiment: &good, CreatedAt: "2026-09-01T10:00:00Z", Visibility: "public"},
		{ID: "22222222-2222-2222-2222-222222222222", Author: reviews.ActorSummary{Username: "brief"}, Body: "Loved it.", Visibility: "public"},
		{ID: "33333333-3333-3333-3333-333333333333", Author: reviews.ActorSummary{Username: "secret"}, Body: longBody, Visibility: "private"},
	}}
	service := NewService(Config{}, &fakeStore{}, Dependencies{
		Catalog: &fakeCatalog{media: catalog.MediaDetail{
			ID:                   101,
			MediaType:            "tv",
			Title:                "Pond Life",
			Overview:             &overview,
			Rating10:             &tmdbRating,
			VoteCount:            &tmdbVotes,
			CommunityRating10:    &community,
			CommunityRatingCount: 3,
			Cast:                 []catalog.MediaCast{{ID: 7, Name: "Donald Duck", Character: &character}},
			Seasons: []catalog.MediaSeason{
				{SeasonNumber: 0, Name: "Specials", EpisodeCount: 2},
				{SeasonNumber: 1, Name: "Season 1", EpisodeCount: 10},
			},
		}},
		Reviews: reviewDeps,
	})

	response := render(t, service, "/tv/101-pond-life")
	if response.Robots != "index,follow" {
		t.Fatalf("Robots = %q, want reviewed title indexed", response.Robots)
	}
	for _, link := range allSnapshotLinks(response.Snapshot) {
		if strings.HasPrefix(link.Href, "/people/") {
			t.Fatalf("snapshot links to noindex person page %q; that reopens the TMDB crawl trap", link.Href)
		}
	}
	if !snapshotHasParagraph(response.Snapshot, "Cast", "Donald Duck as Duck") {
		t.Fatalf("Sections = %#v, want cast listed as text", response.Snapshot.Sections)
	}
	if !snapshotHasParagraph(response.Snapshot, "Seasons", "Season 1 · 10 episodes") || snapshotHasParagraph(response.Snapshot, "Seasons", "Specials · 2 episodes") {
		t.Fatalf("Sections = %#v, want regular seasons only", response.Snapshot.Sections)
	}
	if !snapshotHasParagraph(response.Snapshot, "QuackTrack community rating", "Pond Life is rated 8.2/10 by 3 QuackTrack members.") {
		t.Fatalf("Sections = %#v, want community rating summary", response.Snapshot.Sections)
	}

	got := response.Snapshot.Reviews
	if len(got) != 2 {
		t.Fatalf("Reviews = %#v, want the two public reviews", got)
	}
	if got[0].Author != "longform" || got[0].Href != "/reviews/11111111-1111-1111-1111-111111111111" || got[0].Sentiment != "Good" || got[0].Date != "September 1, 2026" {
		t.Fatalf("Reviews[0] = %#v, want linked substantial review", got[0])
	}
	if got[1].Author != "brief" || got[1].Href != "" {
		t.Fatalf("Reviews[1] = %#v, want short review shown without a link to its noindex page", got[1])
	}
	if len(reviewDeps.queries) != 1 || reviewDeps.queries[0].variant != "main" || reviewDeps.queries[0].targetType != "media" {
		t.Fatalf("review queries = %#v, want main media reviews", reviewDeps.queries)
	}

	rating, ok := response.StructuredData[0]["aggregateRating"].(map[string]any)
	if !ok || rating["ratingCount"] != int64(3) || rating["ratingValue"] != 8.2 {
		t.Fatalf("aggregateRating = %#v, want community rating only", response.StructuredData[0]["aggregateRating"])
	}
}

func TestMediaSchemaOmitsThirdPartyRatings(t *testing.T) {
	tmdbRating := 7.9
	tmdbVotes := 32000
	service := NewService(Config{}, &fakeStore{}, Dependencies{Catalog: &fakeCatalog{media: catalog.MediaDetail{
		ID:        101,
		MediaType: "movie",
		Title:     "Duck & Cover",
		Rating10:  &tmdbRating,
		VoteCount: &tmdbVotes,
	}}})

	response := render(t, service, "/movie/101-duck-and-cover")
	if _, ok := response.StructuredData[0]["aggregateRating"]; ok {
		t.Fatalf("schema = %#v, must not mark up TMDB ratings as aggregateRating", response.StructuredData[0])
	}
}

func TestRenderFailsWhenCommunityContentCannotBeLoaded(t *testing.T) {
	service := NewService(Config{}, &fakeStore{}, Dependencies{
		Catalog: &fakeCatalog{media: catalog.MediaDetail{ID: 101, MediaType: "movie", Title: "Duck & Cover"}},
		Reviews: &fakeReviews{listErr: NewHTTPError(http.StatusInternalServerError, "boom")},
	})

	for _, path := range []string{
		"/movie/101-duck-and-cover",
		"/tv/101-duck-and-cover/specials",
		"/tv/101-duck-and-cover/season/1/episode/1-pilot",
	} {
		_, err := service.RenderForPath(context.Background(), path)
		testutil.AssertHTTPError(t, err, http.StatusInternalServerError, "boom")
	}

	service = NewService(Config{}, &fakeStore{popularErr: NewHTTPError(http.StatusInternalServerError, "boom")})
	for _, path := range []string{"/", "/browse"} {
		_, err := service.RenderForPath(context.Background(), path)
		testutil.AssertHTTPError(t, err, http.StatusInternalServerError, "boom")
	}
}

func TestEpisodeRenderIndexedOnlyWithEpisodeReviews(t *testing.T) {
	overview := "An episode overview."
	catalogDep := &fakeCatalog{
		media:   catalog.MediaDetail{ID: 22, MediaType: "tv", Title: "Pond Show"},
		episode: catalog.EpisodeDetail{Title: "Pilot", Overview: &overview},
	}
	withoutReviews := &fakeReviews{}
	service := NewService(Config{}, &fakeStore{}, Dependencies{Catalog: catalogDep, Reviews: withoutReviews})
	response := render(t, service, "/tv/22-pond-show/season/1/episode/1-pilot")
	if response.Robots != "noindex,follow" {
		t.Fatalf("Robots = %q, want unreviewed episode noindexed", response.Robots)
	}
	query := withoutReviews.queries[0]
	if query.variant != "main" || query.targetType != "episode" || *query.seasonNumber != 1 || *query.episodeNumber != 1 {
		t.Fatalf("review query = %#v, want main season 1 episode 1", query)
	}

	withReviews := &fakeReviews{list: []reviews.ReviewResponse{{ID: "44444444-4444-4444-4444-444444444444", Author: reviews.ActorSummary{Username: "duckfan"}, Body: "Great pilot.", Visibility: "public"}}}
	service = NewService(Config{}, &fakeStore{}, Dependencies{Catalog: catalogDep, Reviews: withReviews})
	response = render(t, service, "/tv/22-pond-show/season/1/episode/1-pilot")
	if response.Robots != "index,follow" || len(response.Snapshot.Reviews) != 1 {
		t.Fatalf("response = %#v, want reviewed episode indexed with its review", response)
	}

	specials := &fakeReviews{}
	service = NewService(Config{}, &fakeStore{}, Dependencies{Catalog: catalogDep, Reviews: specials})
	render(t, service, "/tv/22-pond-show/specials/episode/2-extra")
	if specials.queries[0].variant != "specials" || *specials.queries[0].seasonNumber != 0 {
		t.Fatalf("review query = %#v, want specials variant season 0", specials.queries[0])
	}
}

func TestReviewRenderShowsFullBodyAndGatesShortReviews(t *testing.T) {
	longBody := strings.Repeat("Every scene lands. ", 20)
	newService := func(body string) *Service {
		return NewService(Config{}, &fakeStore{}, Dependencies{Reviews: &fakeReviews{review: reviews.ReviewResponse{
			ID:         "123e4567-e89b-12d3-a456-426614174000",
			Body:       body,
			Author:     reviews.ActorSummary{Username: "Duck Fan"},
			Media:      reviews.MediaSummary{MediaType: "movie", TMDBID: 11, Title: "Duck Movie", MediaVariant: "main"},
			Visibility: "public",
		}}})
	}

	response := render(t, newService(longBody), "/reviews/123e4567-e89b-12d3-a456-426614174000")
	if response.Robots != "index,follow" || response.Snapshot.Description != strings.TrimSpace(longBody) {
		t.Fatalf("response = %#v, want indexed review with the full body in the snapshot", response)
	}
	if len([]rune(response.Description)) > 180 {
		t.Fatalf("Description = %q, want meta description still trimmed", response.Description)
	}

	short := render(t, newService("Great."), "/reviews/123e4567-e89b-12d3-a456-426614174000")
	if short.Robots != "noindex,follow" {
		t.Fatalf("Robots = %q, want one-line review noindexed", short.Robots)
	}
}

func TestCollectionRenderNoindexesTinyCollections(t *testing.T) {
	service := NewService(Config{}, &fakeStore{}, Dependencies{Collections: &fakeCollections{collection: collections.CollectionDetailResponse{
		Owner:      collections.UserSummaryResponse{Username: "duckfan"},
		Name:       "Two Picks",
		Slug:       "two-picks",
		ItemCount:  2,
		Visibility: "public",
	}}})

	response := render(t, service, "/user/duckfan/collection/two-picks")
	if response.Robots != "noindex,follow" {
		t.Fatalf("Robots = %q, want collections under three titles noindexed", response.Robots)
	}
}

func TestHomeAndBrowseRendersAreDistinctAndLinkCommunityContent(t *testing.T) {
	updated := time.Date(2026, 9, 10, 8, 0, 0, 0, time.UTC)
	store := &fakeStore{
		popularMedia: []SitemapMedia{
			{MediaType: "movie", TMDBID: 550, Title: "Fight Club", Variant: "main"},
			{MediaType: "tv", TMDBID: 1399, Title: "Game of Thrones", Variant: "main"},
		},
		reviews: []SitemapReview{{ID: "55555555-5555-5555-5555-555555555555", Username: "duckfan", MediaTitle: "Fight Club", Body: "A long review body.", UpdatedAt: updated}},
	}
	service := NewService(Config{}, store)

	home := render(t, service, "/")
	browse := render(t, service, "/browse")
	if home.Title == browse.Title || home.Description == browse.Description {
		t.Fatalf("home and browse share title/description; they would be near-duplicates")
	}
	if len(home.Snapshot.Reviews) != 1 || home.Snapshot.Reviews[0].Subject != "Fight Club" || home.Snapshot.Reviews[0].Href != "/reviews/55555555-5555-5555-5555-555555555555" {
		t.Fatalf("home reviews = %#v, want latest community review linked", home.Snapshot.Reviews)
	}
	hrefs := map[string]bool{}
	for _, link := range allSnapshotLinks(browse.Snapshot) {
		hrefs[link.Href] = true
	}
	if !hrefs["/movie/550-fight-club"] || !hrefs["/tv/1399-game-of-thrones"] {
		t.Fatalf("browse links = %#v, want popular titles linked", hrefs)
	}
	// Home asks for a short list per type, then browse asks for enough to link
	// every reviewed title, so none is reachable through the sitemap alone.
	if want := []int{12, 12, browseMediaLimit, browseMediaLimit}; !slices.Equal(store.popularLimits, want) {
		t.Fatalf("popular media limits = %v, want %v", store.popularLimits, want)
	}
}

func TestSitemapIndexAndReviewSitemap(t *testing.T) {
	updated := time.Date(2026, 9, 10, 8, 0, 0, 0, time.UTC)
	store := &fakeStore{
		reviewCount: 1,
		reviews:     []SitemapReview{{ID: "55555555-5555-5555-5555-555555555555", UpdatedAt: updated}},
	}
	service := NewService(Config{SiteURL: "https://quacktrack.test"}, store)

	index, err := service.SitemapIndex(context.Background())
	if err != nil {
		t.Fatalf("SitemapIndex returned error: %v", err)
	}
	if !strings.Contains(index, "https://quacktrack.test/sitemap_reviews_1.xml") {
		t.Fatalf("sitemap index = %s, want review sitemap", index)
	}

	reviewXML, err := service.ReviewSitemap(context.Background(), 1)
	if err != nil {
		t.Fatalf("ReviewSitemap returned error: %v", err)
	}
	if !strings.Contains(reviewXML, "https://quacktrack.test/reviews/55555555-5555-5555-5555-555555555555") || !strings.Contains(reviewXML, "2026-09-10T08:00:00Z") {
		t.Fatalf("review sitemap = %s, want review URL and lastmod", reviewXML)
	}

	_, err = service.ReviewSitemap(context.Background(), 0)
	testutil.AssertHTTPError(t, err, http.StatusNotFound, "Sitemap pages are one-based")
}

func TestBreadcrumbsStartAtHomepage(t *testing.T) {
	service := NewService(Config{}, &fakeStore{})
	response := render(t, service, "/about")
	items := response.StructuredData[1]["itemListElement"].([]map[string]any)
	if home := items[0]["item"].(map[string]any)["@id"]; home != "/" {
		t.Fatalf("breadcrumb home = %v, want /", home)
	}
}

func TestExcerptKeepsRunesIntact(t *testing.T) {
	if got := excerpt("short", 10); got != "short" {
		t.Fatalf("excerpt = %q, want unchanged", got)
	}
	got := excerpt("ééééé ééééé ééééé", 12)
	if got != "ééééé ééééé…" {
		t.Fatalf("excerpt = %q, want word-boundary cut with ellipsis", got)
	}
}

func TestTrimSummaryStripsMarkdownAndPreservesUTF8(t *testing.T) {
	raw := "**Bold** [link text](https://example.com) ![alt](https://img.example/a.png) > quote " + strings.Repeat("éééé ", 40)
	got := trimSummary(raw)
	if strings.Contains(got, "**") || strings.Contains(got, "https://") || strings.Contains(got, "![") {
		t.Fatalf("trimSummary(%q) = %q, leaked markdown", raw, got)
	}
	if len([]rune(got)) > metaDescriptionMaxRunes {
		t.Fatalf("len(runes) = %d, want <= %d", len([]rune(got)), metaDescriptionMaxRunes)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("trimSummary = %q, want ellipsis suffix", got)
	}
	if strings.ContainsRune(got, '\uFFFD') {
		t.Fatalf("trimSummary produced invalid UTF-8: %q", got)
	}
}

func TestCollectionSitemapAndOutOfRangePage404(t *testing.T) {
	updated := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	store := &fakeStore{
		collectionCount: 1,
		collections:     []SitemapCollection{{Username: "Duck Fan", Slug: "noir-classics", UpdatedAt: updated}},
	}
	service := NewService(Config{SiteURL: "https://quacktrack.test", SitemapPageSize: 10}, store)

	index, err := service.SitemapIndex(context.Background())
	if err != nil {
		t.Fatalf("SitemapIndex error: %v", err)
	}
	if !strings.Contains(index, "https://quacktrack.test/sitemap_collections_1.xml") {
		t.Fatalf("index = %s, want collection sitemap", index)
	}

	colXML, err := service.CollectionSitemap(context.Background(), 1)
	if err != nil {
		t.Fatalf("CollectionSitemap error: %v", err)
	}
	if !strings.Contains(colXML, "https://quacktrack.test/user/Duck%20Fan/collection/noir-classics") {
		t.Fatalf("colXML = %s, want collection URL", colXML)
	}

	_, err = service.CollectionSitemap(context.Background(), 2)
	testutil.AssertHTTPError(t, err, http.StatusNotFound, "Sitemap page not found")
}

func TestTrailingSlashAndSocialTabAndLegacyTabRedirects(t *testing.T) {
	service := NewService(Config{}, &fakeStore{}, Dependencies{
		Profiles: &fakeProfiles{profile: Profile{
			Username:   "duckfan",
			Visibility: "public",
			Stats:      ProfileStats{TotalMovies: 5, TotalShows: 2, ReviewsWritten: 2},
		}},
		Collections: &fakeCollections{list: []collections.CollectionSummaryResponse{
			{Name: "Top Picks", Slug: "top-picks", Visibility: "public", ItemCount: 4},
			{Name: "Too Small", Slug: "too-small", Visibility: "public", ItemCount: 2},
			{Name: "Private", Slug: "private", Visibility: "private", ItemCount: 5},
		}},
		Reviews: &fakeReviews{userReviews: []reviews.ReviewResponse{
			{
				ID:         "55555555-5555-5555-5555-555555555555",
				Author:     reviews.ActorSummary{Username: "duckfan"},
				Media:      reviews.MediaSummary{MediaType: "movie", TMDBID: 11, Title: "Duck Movie", MediaVariant: "main"},
				Body:       strings.Repeat("Thoughtful analysis of pacing and score. ", 4),
				Visibility: "public",
				CreatedAt:  "2026-09-01T10:00:00Z",
			},
		}},
	})

	browseSlash := render(t, service, "/browse/")
	if browseSlash.RedirectPath == nil || *browseSlash.RedirectPath != "/browse" {
		t.Fatalf("browseSlash.RedirectPath = %v, want /browse", browseSlash.RedirectPath)
	}

	socialTab := render(t, service, "/user/duckfan/social")
	if socialTab.CanonicalPath != "/user/duckfan" || socialTab.RedirectPath != nil {
		t.Fatalf("socialTab = %#v, want canonical /user/duckfan without redirect", socialTab)
	}
	if socialTab.StructuredData[0]["@type"] != "ProfilePage" {
		t.Fatalf("schema type = %v, want ProfilePage", socialTab.StructuredData[0]["@type"])
	}
	links := allSnapshotLinks(socialTab.Snapshot)
	if !slices.Contains(links, SnapshotLink{Label: "Top Picks", Href: "/user/duckfan/collection/top-picks"}) {
		t.Fatalf("profile links = %#v, want public collection with >= 3 items", links)
	}
	for _, link := range links {
		if strings.Contains(link.Href, "too-small") || strings.Contains(link.Href, "private") {
			t.Fatalf("profile linked non-indexable collection %q", link.Href)
		}
	}

	legacyTab := render(t, service, "/u/duckfan/movies")
	if legacyTab.RedirectPath == nil || *legacyTab.RedirectPath != "/user/duckfan" {
		t.Fatalf("legacyTab.RedirectPath = %v, want redirect to /user/duckfan", legacyTab.RedirectPath)
	}

	profileReviews := render(t, service, "/user/duckfan/reviews")
	if len(profileReviews.Snapshot.Reviews) != 1 || profileReviews.Snapshot.Reviews[0].Subject != "Duck Movie" {
		t.Fatalf("profileReviews.Snapshot.Reviews = %#v, want populated user review", profileReviews.Snapshot.Reviews)
	}
}

func TestReviewRenderSchemaUsesEpisodeTypeAndMetadata(t *testing.T) {
	poster := "/poster.png"
	service := NewService(Config{}, &fakeStore{}, Dependencies{Reviews: &fakeReviews{review: reviews.ReviewResponse{
		ID:         "123e4567-e89b-12d3-a456-426614174000",
		Body:       strings.Repeat("A **great** episode with sharp writing. ", 4),
		TargetType: "episode", SeasonNumber: new(1), EpisodeNumber: new(2),
		Author:     reviews.ActorSummary{Username: "Duck Fan"},
		Media:      reviews.MediaSummary{MediaType: "tv", TMDBID: 22, Title: "Pond Show", PosterPath: &poster, MediaVariant: "main"},
		CreatedAt:  "2026-09-01T10:00:00Z",
		UpdatedAt:  "2026-09-02T10:00:00Z",
		Visibility: "public",
	}}})

	resp := render(t, service, "/reviews/123e4567-e89b-12d3-a456-426614174000")
	schema := resp.StructuredData[0]
	itemReviewed := schema["itemReviewed"].(map[string]any)
	series, _ := itemReviewed["partOfSeries"].(map[string]any)
	if itemReviewed["@type"] != "TVEpisode" || itemReviewed["name"] != "Pond Show S1 E2" || itemReviewed["url"] != nil || series["url"] != "/tv/22-pond-show" {
		t.Fatalf("itemReviewed = %#v, want the episode as part of its series", itemReviewed)
	}
	if resp.Title != "Duck Fan's Review of Pond Show S1 E2 | QuackTrack" || resp.Snapshot.Title != "Duck Fan on Pond Show S1 E2" {
		t.Fatalf("title = %q, heading = %q, want the episode named", resp.Title, resp.Snapshot.Title)
	}
	if schema["dateModified"] != "2026-09-02T10:00:00Z" {
		t.Fatalf("dateModified = %v, want updatedAt", schema["dateModified"])
	}
}

func allSnapshotLinks(snapshot Snapshot) []SnapshotLink {
	links := append([]SnapshotLink{}, snapshot.Links...)
	for _, section := range snapshot.Sections {
		links = append(links, section.Links...)
	}
	for _, review := range snapshot.Reviews {
		if review.Href != "" {
			links = append(links, SnapshotLink{Label: review.Author, Href: review.Href})
		}
	}
	return links
}

func snapshotHasParagraph(snapshot Snapshot, heading string, prefix string) bool {
	for _, section := range snapshot.Sections {
		if section.Heading != heading {
			continue
		}
		for _, paragraph := range section.Paragraphs {
			if strings.HasPrefix(paragraph, prefix) {
				return true
			}
		}
	}
	return false
}

func TestReviewSubject(t *testing.T) {
	show := reviews.MediaSummary{MediaType: "tv", Title: "Pond Show", MediaVariant: "main"}
	specials := reviews.MediaSummary{MediaType: "tv", Title: "Pond Show: Specials", MediaVariant: "specials"}
	for _, tc := range []struct {
		review reviews.ReviewResponse
		want   string
	}{
		{reviews.ReviewResponse{Media: show}, "Pond Show"},
		{reviews.ReviewResponse{Media: show, SeasonNumber: new(2)}, "Pond Show Season 2"},
		{reviews.ReviewResponse{Media: show, SeasonNumber: new(2), EpisodeNumber: new(3)}, "Pond Show S2 E3"},
		{reviews.ReviewResponse{Media: specials, SeasonNumber: new(0)}, "Pond Show: Specials"},
		{reviews.ReviewResponse{Media: specials, SeasonNumber: new(0), EpisodeNumber: new(3)}, "Pond Show: Specials Episode 3"},
	} {
		if got := reviewSubject(tc.review); got != tc.want {
			t.Errorf("reviewSubject = %q, want %q", got, tc.want)
		}
	}
}
