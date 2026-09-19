package seo

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/collections"
	"quacktrack/backend/internal/reviews"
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
	assertHTTPError(t, err, http.StatusNotFound, "Sitemap pages are one-based")
}

func TestBrowseRender(t *testing.T) {
	service := NewService(Config{}, &fakeStore{})

	response, err := service.RenderForPath(context.Background(), "/")
	if err != nil {
		t.Fatalf("RenderForPath returned error: %v", err)
	}
	if response.CanonicalPath != "/" || response.Robots != "index,follow" || response.Snapshot.Type != "website" {
		t.Fatalf("response = %#v, want home SEO payload with canonical /", response)
	}
	if response.RedirectPath != nil {
		t.Fatalf("RedirectPath = %q, want nil: the homepage must serve a 200 with a canonical link, not a 301", *response.RedirectPath)
	}

	browseResp, err := service.RenderForPath(context.Background(), "/browse")
	if err != nil {
		t.Fatalf("RenderForPath(/browse) returned error: %v", err)
	}
	if browseResp.CanonicalPath != "/browse" || browseResp.Robots != "index,follow" {
		t.Fatalf("browseResp = %#v, want browse SEO payload with canonical /browse", browseResp)
	}

	_, err = service.RenderForPath(context.Background(), "/unknown")
	assertHTTPError(t, err, http.StatusNotFound, "SEO payload not available for this route")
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
	}}})

	response, err := service.RenderForPath(context.Background(), "/movie/101-old-title")
	if err != nil {
		t.Fatalf("RenderForPath returned error: %v", err)
	}
	if response.CanonicalPath != "/movie/101-duck-and-cover" || response.RedirectPath == nil || *response.RedirectPath != response.CanonicalPath {
		t.Fatalf("response = %#v, want canonical movie redirect", response)
	}
	if response.Title != "Duck & Cover (2026) - Cast, Reviews & Watchlist | QuackTrack" || response.ImageURL == nil || *response.ImageURL != "https://image.tmdb.org/t/p/w500/poster.png" {
		t.Fatalf("response = %#v, want media SEO title and image", response)
	}
	if response.StructuredData[0]["@type"] != "Movie" || response.Snapshot.Type != "media" {
		t.Fatalf("response = %#v, want movie schema and media snapshot", response)
	}
}

func TestMediaRenderSyncsLocalMediaRow(t *testing.T) {
	year := 2026
	poster := "/poster.png"
	overview := "A precise overview."
	store := &fakeStore{}
	service := NewService(Config{}, store, Dependencies{Catalog: &fakeCatalog{media: catalog.MediaDetail{
		ID:          101,
		MediaType:   "movie",
		Title:       "Duck & Cover",
		Overview:    &overview,
		ReleaseYear: &year,
		PosterPath:  &poster,
		Genres:      []string{"Drama"},
	}}})

	if _, err := service.RenderForPath(context.Background(), "/movie/101-duck-and-cover"); err != nil {
		t.Fatalf("RenderForPath returned error: %v", err)
	}

	if len(store.syncedMedia) != 1 {
		t.Fatalf("syncedMedia = %#v, want one synced media row", store.syncedMedia)
	}
	synced := store.syncedMedia[0]
	if synced.mediaType != "movie" || synced.tmdbID != 101 || synced.variant != "main" || synced.title != "Duck & Cover" {
		t.Fatalf("synced = %#v, want main movie media", synced)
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

	response, err := service.RenderForPath(context.Background(), "/people/19292-donald-duck")
	if err != nil {
		t.Fatalf("RenderForPath returned error: %v", err)
	}
	if response.CanonicalPath != "/people/19292-donald-duck" || response.Title != "Donald Duck - Credits & Biography | QuackTrack" {
		t.Fatalf("response = %#v, want person SEO payload", response)
	}
	if response.Snapshot.Type != "person" || len(response.Snapshot.Links) != 1 || response.Snapshot.Links[0].Label != "Duck & Cover" {
		t.Fatalf("response.Snapshot = %#v, want person snapshot with credits", response.Snapshot)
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
		response, err := service.RenderForPath(context.Background(), tc.path)
		if err != nil {
			t.Fatalf("RenderForPath(%s) returned error: %v", tc.path, err)
		}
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

	response, err := service.RenderForPath(context.Background(), "/u/Duck%20Fan/reviews?page=6")
	if err != nil {
		t.Fatalf("RenderForPath returned error: %v", err)
	}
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

	response, err := service.RenderForPath(context.Background(), "/user/duckfan/followers")
	if err != nil {
		t.Fatalf("RenderForPath returned error: %v", err)
	}
	if response.CanonicalPath != "/user/duckfan" || response.RedirectPath != nil {
		t.Fatalf("response = %#v, want tab canonicalized to profile without redirect", response)
	}

	_, err = service.RenderForPath(context.Background(), "/user/duckfan/not-a-tab")
	assertHTTPError(t, err, http.StatusNotFound, "SEO payload not available for this route")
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
			ItemCount:   1,
			Visibility:  "private",
			Items: []collections.CollectionItemResponse{{
				MediaType: "tv", TMDBID: 22, Title: "Pond Show", PosterPath: &poster, MediaVariant: "main",
			}},
		}},
		Reviews: &fakeReviews{review: reviews.ReviewResponse{
			ID:   "123e4567-e89b-12d3-a456-426614174000",
			Body: "A thoughtful review.",
			Author: reviews.ActorSummary{
				Username: "Duck Fan",
			},
			Media:      reviews.MediaSummary{MediaType: "movie", TMDBID: 11, Title: "Duck Movie", PosterPath: &poster, MediaVariant: "main"},
			Visibility: "private",
		}},
	})

	collection, err := service.RenderForPath(context.Background(), "/user/Duck%20Fan/collection/best-episodes")
	if err != nil {
		t.Fatalf("collection RenderForPath returned error: %v", err)
	}
	if collection.Robots != "noindex,follow" || collection.Snapshot.Type != "collection" {
		t.Fatalf("collection = %#v, want private collection snapshot", collection)
	}

	review, err := service.RenderForPath(context.Background(), "/reviews/123e4567-e89b-12d3-a456-426614174000")
	if err != nil {
		t.Fatalf("review RenderForPath returned error: %v", err)
	}
	if review.Robots != "noindex,follow" || review.Snapshot.Type != "review" {
		t.Fatalf("review = %#v, want private review snapshot", review)
	}
}

func TestMediaRenderRobotsEngagedVsUnengaged(t *testing.T) {
	year := 2026
	poster := "/poster.png"
	overview := "An overview."
	catalogDep := Dependencies{Catalog: &fakeCatalog{media: catalog.MediaDetail{
		ID:          101,
		MediaType:   "movie",
		Title:       "Duck & Cover",
		Overview:    &overview,
		ReleaseYear: &year,
		PosterPath:  &poster,
	}}}

	// Unengaged media gets noindex,follow
	unengagedStore := &fakeStore{}
	unengagedService := NewService(Config{}, unengagedStore, catalogDep)
	resp, err := unengagedService.RenderForPath(context.Background(), "/movie/101-duck-and-cover")
	if err != nil {
		t.Fatalf("RenderForPath returned error: %v", err)
	}
	if resp.Robots != "noindex,follow" {
		t.Fatalf("unengaged media robots = %q, want noindex,follow", resp.Robots)
	}

	// Engaged media gets index,follow
	engagedStore := &fakeStore{engagedMedia: map[string]bool{"movie:101:main": true}}
	engagedService := NewService(Config{}, engagedStore, catalogDep)
	engagedResp, err := engagedService.RenderForPath(context.Background(), "/movie/101-duck-and-cover")
	if err != nil {
		t.Fatalf("RenderForPath returned error: %v", err)
	}
	if engagedResp.Robots != "index,follow" {
		t.Fatalf("engaged media robots = %q, want index,follow", engagedResp.Robots)
	}
}

func TestPersonRenderRobotsNoindex(t *testing.T) {
	bio := "An actor bio."
	service := NewService(Config{}, &fakeStore{}, Dependencies{Catalog: &fakeCatalog{
		person: catalog.PersonDetail{
			ID:        501,
			Name:      "Donald Duck",
			Biography: &bio,
		},
	}})
	resp, err := service.RenderForPath(context.Background(), "/people/501-donald-duck")
	if err != nil {
		t.Fatalf("RenderForPath returned error: %v", err)
	}
	if resp.Robots != "noindex,follow" {
		t.Fatalf("person robots = %q, want noindex,follow", resp.Robots)
	}
}

type fakeStore struct {
	movieCount   int64
	tvCount      int64
	userCount    int64
	media        []SitemapMedia
	users        []SitemapUser
	syncedMedia  []syncedMedia
	engagedMedia map[string]bool
}

type syncedMedia struct {
	mediaType string
	tmdbID    int64
	variant   string
	title     string
}

type fakeCatalog struct {
	media    catalog.MediaDetail
	specials catalog.MediaDetail
	episode  catalog.EpisodeDetail
	person   catalog.PersonDetail
}

func (f *fakeCatalog) MediaDetail(context.Context, string, int) (catalog.MediaDetail, error) {
	return f.media, nil
}

func (f *fakeCatalog) SpecialsDetail(context.Context, int) (catalog.MediaDetail, error) {
	return f.specials, nil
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
}

func (f *fakeCollections) GetUserCollection(context.Context, string, string, *string) (collections.CollectionDetailResponse, error) {
	return f.collection, nil
}

type fakeReviews struct {
	review reviews.ReviewResponse
}

func (f *fakeReviews) GetReview(context.Context, *string, string) (reviews.ReviewResponse, error) {
	return f.review, nil
}

func (f *fakeStore) CountSitemapMedia(mediaType string) (int64, error) {
	if mediaType == "movie" {
		return f.movieCount, nil
	}
	return f.tvCount, nil
}

func (f *fakeStore) ListSitemapMedia(string, int, int) ([]SitemapMedia, error) {
	return f.media, nil
}

func (f *fakeStore) CountSitemapUsers() (int64, error) {
	return f.userCount, nil
}

func (f *fakeStore) ListSitemapUsers(int, int) ([]SitemapUser, error) {
	return f.users, nil
}

func (f *fakeStore) SyncMedia(_ context.Context, mediaType string, tmdbID int64, variant string, detail catalog.MediaDetail) error {
	f.syncedMedia = append(f.syncedMedia, syncedMedia{
		mediaType: mediaType,
		tmdbID:    tmdbID,
		variant:   variant,
		title:     detail.Title,
	})
	return nil
}

func (f *fakeStore) IsMediaEngaged(_ context.Context, mediaType string, tmdbID int64, variant string) (bool, error) {
	if f.engagedMedia != nil {
		key := mediaType + ":" + strconv.FormatInt(tmdbID, 10) + ":" + variant
		return f.engagedMedia[key], nil
	}
	return false, nil
}

func assertHTTPError(t *testing.T, err error, status int, message string) {
	t.Helper()
	httpErr, ok := err.(interface {
		HTTPStatus() int
		HTTPMessage() string
	})
	if !ok {
		t.Fatalf("error %T does not expose HTTP status", err)
	}
	if httpErr.HTTPStatus() != status || httpErr.HTTPMessage() != message {
		t.Fatalf("error = (%d, %q), want (%d, %q)", httpErr.HTTPStatus(), httpErr.HTTPMessage(), status, message)
	}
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
