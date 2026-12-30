package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quacktrack/backend/internal/library"
)

func TestLibraryRoutesUseAuthenticatedUserAndVariant(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "user-id", Email: "duck@example.com", Username: "duck", Role: "user"}}
	libraryApp := &fakeLibrary{
		item: library.ItemResponse{
			MediaType:    "movie",
			TMDBID:       101,
			Status:       new("completed"),
			Favorite:     true,
			Score:        new(8.0),
			Rewatches:    0,
			MediaVariant: "main",
		},
	}
	server := NewServer(ServerConfig{App: app, Library: libraryApp, SessionCookieName: "qt_session"})

	response := serve(server, signedIn(http.MethodGet, "/api/library/movie/101?variant=specials", ""))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	if libraryApp.userID != "user-id" || libraryApp.mediaType != "movie" || libraryApp.tmdbID != 101 || libraryApp.variant != "specials" {
		t.Fatalf("library args user=%q media=%q tmdb=%d variant=%q", libraryApp.userID, libraryApp.mediaType, libraryApp.tmdbID, libraryApp.variant)
	}
	if body := response.Body.String(); !strings.Contains(body, `"status":"completed"`) || !strings.Contains(body, `"favorite":true`) {
		t.Fatalf("body = %s, want library item JSON", body)
	}
}

func TestLibraryFollowingStatusesRoute(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "viewer-id", Email: "duck@example.com", Username: "duck", Role: "user"}}
	libraryApp := &fakeLibrary{
		followingStatuses: []library.FollowingStatusResponse{{
			UserID:    "friend-1",
			Username:  "gadwall",
			AvatarURL: new("https://cdn.example.com/gadwall.webp"),
			Status:    "completed",
			Score:     new(8.5),
		}},
	}
	server := NewServer(ServerConfig{App: app, Library: libraryApp, SessionCookieName: "qt_session"})

	unauthRes := serve(server, httptest.NewRequest(http.MethodGet, "/api/library/tv/101/following", nil))
	if unauthRes.Code != http.StatusUnauthorized {
		t.Fatalf("unauth status = %d, want %d", unauthRes.Code, http.StatusUnauthorized)
	}

	response := serve(server, signedIn(http.MethodGet, "/api/library/tv/101/following?variant=specials", ""))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	if libraryApp.userID != "viewer-id" || libraryApp.mediaType != "tv" || libraryApp.tmdbID != 101 || libraryApp.variant != "specials" {
		t.Fatalf("args user=%q media=%q tmdb=%d variant=%q", libraryApp.userID, libraryApp.mediaType, libraryApp.tmdbID, libraryApp.variant)
	}
	body := response.Body.String()
	if !strings.Contains(body, `"username":"gadwall"`) || !strings.Contains(body, `"status":"completed"`) || !strings.Contains(body, `"score":8.5`) {
		t.Fatalf("body = %s, want following statuses JSON with score", body)
	}
}

func TestLibraryUpsertAndFavoriteRoutes(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "user-id", Email: "duck@example.com", Username: "duck", Role: "user"}}
	libraryApp := &fakeLibrary{
		item:     library.ItemResponse{MediaType: "movie", TMDBID: 101, Status: new("planning"), MediaVariant: "main"},
		favorite: library.FavoriteResponse{MediaType: "movie", TMDBID: 101, Favorite: true, MediaVariant: "main"},
		rewatch:  library.RewatchPassResponse{MediaType: "movie", TMDBID: 101, Scope: "movie", Status: "completed", Rewatches: 1},
	}
	server := NewServer(ServerConfig{App: app, Library: libraryApp, SessionCookieName: "qt_session"})

	upsertResponse := serve(server, signedIn(http.MethodPut, "/api/library/movie/101", `{"status":"planning"}`))
	if upsertResponse.Code != http.StatusOK {
		t.Fatalf("upsert status = %d, want %d; body=%s", upsertResponse.Code, http.StatusOK, upsertResponse.Body.String())
	}
	if libraryApp.upsertStatus == nil || *libraryApp.upsertStatus != "planning" {
		t.Fatalf("upsert status arg = %#v, want planning", libraryApp.upsertStatus)
	}

	favoriteResponse := serve(server, signedIn(http.MethodPost, "/api/library/movie/101/favorite", ""))
	if favoriteResponse.Code != http.StatusOK {
		t.Fatalf("favorite status = %d, want %d; body=%s", favoriteResponse.Code, http.StatusOK, favoriteResponse.Body.String())
	}
	if !strings.Contains(favoriteResponse.Body.String(), `"favorite":true`) {
		t.Fatalf("favorite body = %s, want favorite true", favoriteResponse.Body.String())
	}

	rewatchResponse := serve(server, signedIn(http.MethodPost, "/api/library/movie/101/rewatches", ""))
	if rewatchResponse.Code != http.StatusOK || !strings.Contains(rewatchResponse.Body.String(), `"rewatches":1`) {
		t.Fatalf("rewatch status=%d body=%s, want rewatch response", rewatchResponse.Code, rewatchResponse.Body.String())
	}
	if libraryApp.rewatchMediaType != "movie" || libraryApp.rewatchTMDBID != 101 {
		t.Fatalf("rewatch args media=%q tmdb=%d, want movie 101", libraryApp.rewatchMediaType, libraryApp.rewatchTMDBID)
	}
}

func TestLibraryAiringSoonRouteUsesAuthenticatedUser(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "user-id", Email: "duck@example.com", Username: "duck", Role: "user"}}
	libraryApp := &fakeLibrary{
		airingSoon: []library.AiringSoonResponse{{
			MediaType:     "tv",
			TMDBID:        202,
			Title:         "Northwind",
			PosterPath:    new("/northwind.jpg"),
			SeasonNumber:  5,
			EpisodeNumber: 5,
			AirDate:       new("2026-05-23"),
		}},
	}
	server := NewServer(ServerConfig{App: app, Library: libraryApp, SessionCookieName: "qt_session"})

	response := serve(server, signedIn(http.MethodGet, "/api/library/airing-soon", ""))

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"episodeNumber":5`) {
		t.Fatalf("status=%d body=%s, want airing soon response", response.Code, response.Body.String())
	}
	if libraryApp.userID != "user-id" {
		t.Fatalf("userID = %q, want user-id", libraryApp.userID)
	}
}

func TestLibraryEpisodeProgressRoutes(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "user-id", Email: "duck@example.com", Username: "duck", Role: "user"}}
	libraryApp := &fakeLibrary{
		progress: library.EpisodeProgressResponse{
			MediaType:    "tv",
			TMDBID:       202,
			SeasonNumber: 1,
			Episodes:     []library.EpisodeProgressItem{{EpisodeNumber: 2, Watched: true}},
		},
		episode: library.EpisodeProgressEntry{
			MediaType:     "tv",
			TMDBID:        202,
			SeasonNumber:  1,
			EpisodeNumber: 2,
			Watched:       true,
		},
		batch: library.EpisodeProgressBatchResponse{
			MediaType:              "tv",
			TMDBID:                 202,
			SeasonNumber:           1,
			Accepted:               []library.EpisodeProgressEntry{{MediaType: "tv", TMDBID: 202, SeasonNumber: 1, EpisodeNumber: 2, Watched: true}},
			RejectedEpisodeNumbers: []int{},
		},
	}
	server := NewServer(ServerConfig{App: app, Library: libraryApp, SessionCookieName: "qt_session"})

	getResponse := serve(server, signedIn(http.MethodGet, "/api/library/tv/202/episodes?season=1", ""))
	if getResponse.Code != http.StatusOK || !strings.Contains(getResponse.Body.String(), `"episodeNumber":2`) {
		t.Fatalf("get response status=%d body=%s, want episode progress", getResponse.Code, getResponse.Body.String())
	}

	putResponse := serve(server, signedIn(http.MethodPut, "/api/library/tv/202/episodes/1/2", `{"watched":true}`))
	if putResponse.Code != http.StatusOK || libraryApp.episodeWatched == nil || !*libraryApp.episodeWatched {
		t.Fatalf("put status=%d watched=%#v body=%s, want watched true", putResponse.Code, libraryApp.episodeWatched, putResponse.Body.String())
	}

	batchResponse := serve(server, signedIn(http.MethodPut, "/api/library/tv/202/episodes/1", `{"changes":[{"episodeNumber":2,"watched":true}]}`))
	if batchResponse.Code != http.StatusOK || !strings.Contains(batchResponse.Body.String(), `"accepted"`) {
		t.Fatalf("batch response status=%d body=%s, want accepted batch", batchResponse.Code, batchResponse.Body.String())
	}
}

func TestLibrarySeasonEntryRoutes(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "user-id", Email: "duck@example.com", Username: "duck", Role: "user"}}
	libraryApp := &fakeLibrary{
		season: library.SeasonEntryResponse{
			MediaType:           "tv",
			TMDBID:              202,
			SeasonNumber:        1,
			Status:              new("watching"),
			Score:               new(8.5),
			WatchedEpisodeCount: 2,
			Rewatches:           1,
		},
	}
	server := NewServer(ServerConfig{App: app, Library: libraryApp, SessionCookieName: "qt_session"})

	getResponse := serve(server, signedIn(http.MethodGet, "/api/library/tv/202/seasons/1?variant=specials", ""))
	if getResponse.Code != http.StatusOK || !strings.Contains(getResponse.Body.String(), `"seasonNumber":1`) {
		t.Fatalf("get response status=%d body=%s, want season entry", getResponse.Code, getResponse.Body.String())
	}
	if libraryApp.userID != "user-id" || libraryApp.mediaType != "tv" || libraryApp.tmdbID != 202 || libraryApp.seasonNumber != 1 || libraryApp.variant != "specials" {
		t.Fatalf("season get args user=%q media=%q tmdb=%d season=%d variant=%q", libraryApp.userID, libraryApp.mediaType, libraryApp.tmdbID, libraryApp.seasonNumber, libraryApp.variant)
	}

	putResponse := serve(server, signedIn(http.MethodPut, "/api/library/tv/202/seasons/1", `{"status":"watching","score":8.5,"rewatches":1}`))
	if putResponse.Code != http.StatusOK {
		t.Fatalf("put status=%d body=%s, want OK", putResponse.Code, putResponse.Body.String())
	}
	if libraryApp.seasonStatus == nil || *libraryApp.seasonStatus != "watching" || libraryApp.seasonScore == nil || *libraryApp.seasonScore != 8.5 || libraryApp.seasonRewatches == nil || *libraryApp.seasonRewatches != 1 {
		t.Fatalf("season request status=%#v score=%#v rewatches=%#v, want request fields", libraryApp.seasonStatus, libraryApp.seasonScore, libraryApp.seasonRewatches)
	}
}

func TestLibraryNextEpisodeRoutes(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "user-id", Email: "duck@example.com", Username: "duck", Role: "user"}}
	libraryApp := &fakeLibrary{
		next: library.NextEpisodeInfoResponse{
			CanAdvance:  true,
			NextEpisode: &library.EpisodePosition{SeasonNumber: 1, EpisodeNumber: 2},
			LastWatched: &library.EpisodePosition{SeasonNumber: 1, EpisodeNumber: 1},
		},
		episode: library.EpisodeProgressEntry{
			MediaType:     "tv",
			TMDBID:        202,
			SeasonNumber:  1,
			EpisodeNumber: 2,
			Watched:       true,
		},
		markNextOK: true,
	}
	server := NewServer(ServerConfig{App: app, Library: libraryApp, SessionCookieName: "qt_session"})

	getResponse := serve(server, signedIn(http.MethodGet, "/api/library/tv/202/next-episode?variant=specials", ""))
	if getResponse.Code != http.StatusOK || !strings.Contains(getResponse.Body.String(), `"canAdvance":true`) || !strings.Contains(getResponse.Body.String(), `"nextEpisode":{"seasonNumber":1,"episodeNumber":2}`) {
		t.Fatalf("get response status=%d body=%s, want next episode info", getResponse.Code, getResponse.Body.String())
	}
	if libraryApp.userID != "user-id" || libraryApp.mediaType != "tv" || libraryApp.tmdbID != 202 || libraryApp.variant != "specials" {
		t.Fatalf("next args user=%q media=%q tmdb=%d variant=%q", libraryApp.userID, libraryApp.mediaType, libraryApp.tmdbID, libraryApp.variant)
	}

	postResponse := serve(server, signedIn(http.MethodPost, "/api/library/tv/202/mark-next-episode", ""))
	if postResponse.Code != http.StatusOK || !strings.Contains(postResponse.Body.String(), `"episodeNumber":2`) {
		t.Fatalf("post response status=%d body=%s, want marked episode", postResponse.Code, postResponse.Body.String())
	}

	libraryApp.markNextOK = false
	postNoneResponse := serve(server, signedIn(http.MethodPost, "/api/library/tv/202/mark-next-episode", ""))
	if postNoneResponse.Code != http.StatusNoContent {
		t.Fatalf("post none status=%d body=%s, want 204", postNoneResponse.Code, postNoneResponse.Body.String())
	}
}

func TestLibrarySeasonRewatchRoutes(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "user-id", Email: "duck@example.com", Username: "duck", Role: "user"}}
	libraryApp := &fakeLibrary{
		rewatchProgress: library.RewatchProgressResponse{
			MediaType:       "tv",
			TMDBID:          202,
			SeasonNumber:    1,
			Status:          new("active"),
			SeasonRewatches: 0,
			Episodes:        []library.EpisodeProgressItem{{EpisodeNumber: 2, Watched: true}},
		},
		rewatchEpisode: library.RewatchEpisodeProgressEntry{
			MediaType:     "tv",
			TMDBID:        202,
			SeasonNumber:  1,
			EpisodeNumber: 2,
			Watched:       true,
		},
		rewatchBatch: library.RewatchEpisodeProgressBatchResponse{
			MediaType:              "tv",
			TMDBID:                 202,
			SeasonNumber:           1,
			Accepted:               []library.RewatchEpisodeProgressEntry{{MediaType: "tv", TMDBID: 202, SeasonNumber: 1, EpisodeNumber: 2, Watched: true}},
			RejectedEpisodeNumbers: []int{},
		},
	}
	server := NewServer(ServerConfig{App: app, Library: libraryApp, SessionCookieName: "qt_session"})

	getResponse := serve(server, signedIn(http.MethodGet, "/api/library/tv/202/seasons/1/rewatch?variant=specials", ""))
	if getResponse.Code != http.StatusOK || !strings.Contains(getResponse.Body.String(), `"episodes"`) {
		t.Fatalf("get status=%d body=%s, want rewatch progress", getResponse.Code, getResponse.Body.String())
	}
	if libraryApp.variant != "specials" || libraryApp.seasonNumber != 1 {
		t.Fatalf("get args variant=%q season=%d, want specials season 1", libraryApp.variant, libraryApp.seasonNumber)
	}

	startResponse := serve(server, signedIn(http.MethodPost, "/api/library/tv/202/seasons/1/rewatch/start", ""))
	if startResponse.Code != http.StatusOK || !strings.Contains(startResponse.Body.String(), `"status":"active"`) {
		t.Fatalf("start status=%d body=%s, want active rewatch", startResponse.Code, startResponse.Body.String())
	}

	putResponse := serve(server, signedIn(http.MethodPut, "/api/library/tv/202/seasons/1/rewatch/episodes/2", `{"watched":true}`))
	if putResponse.Code != http.StatusOK || libraryApp.rewatchWatched == nil || !*libraryApp.rewatchWatched {
		t.Fatalf("put status=%d watched=%#v body=%s, want watched true", putResponse.Code, libraryApp.rewatchWatched, putResponse.Body.String())
	}

	batchResponse := serve(server, signedIn(http.MethodPut, "/api/library/tv/202/seasons/1/rewatch/episodes", `{"changes":[{"episodeNumber":2,"watched":true}]}`))
	if batchResponse.Code != http.StatusOK || !strings.Contains(batchResponse.Body.String(), `"accepted"`) {
		t.Fatalf("batch status=%d body=%s, want accepted batch", batchResponse.Code, batchResponse.Body.String())
	}
}

func TestUserLibraryProfileRoutesResolveUserAndDelegateToLibrary(t *testing.T) {
	app := &fakeApp{authUser: AuthUser{ID: "profile-user-id", Email: "duck@example.com", Username: "mohammad", Role: "user"}}
	libraryApp := &fakeLibrary{
		list: []library.LibraryItemDetailResponse{
			{MediaType: "movie", TMDBID: 101, Title: "The Quiet Hour", Status: new("completed"), Seasons: []library.LibrarySeasonSummary{}, Genres: []string{}, MediaVariant: "main"},
		},
		counts: library.LibraryStatusCountsResponse{All: 1, Completed: 1},
		page: library.PagedResponse[library.LibraryItemDetailResponse]{
			Content:       []library.LibraryItemDetailResponse{{MediaType: "movie", TMDBID: 101, Title: "The Quiet Hour", Seasons: []library.LibrarySeasonSummary{}, Genres: []string{}, MediaVariant: "main"}},
			Page:          0,
			Size:          25,
			TotalElements: 1,
			TotalPages:    1,
			Last:          true,
		},
	}
	server := NewServer(ServerConfig{App: app, Library: libraryApp})

	listResponse := serve(server, httptest.NewRequest(http.MethodGet, "/api/users/mohammad/library?mediaType=movie&status=completed", nil))
	if listResponse.Code != http.StatusOK || !strings.Contains(listResponse.Body.String(), `"title":"The Quiet Hour"`) {
		t.Fatalf("list status=%d body=%s, want library item detail", listResponse.Code, listResponse.Body.String())
	}
	if app.publicUsername != "mohammad" || libraryApp.userID != "profile-user-id" || libraryApp.mediaType != "movie" || libraryApp.status != "completed" {
		t.Fatalf("list args username=%q user=%q media=%q status=%q", app.publicUsername, libraryApp.userID, libraryApp.mediaType, libraryApp.status)
	}

	inProgressResponse := serve(server, httptest.NewRequest(http.MethodGet, "/api/users/mohammad/library?inProgress=true", nil))
	if inProgressResponse.Code != http.StatusOK || libraryApp.inProgressUserID != "profile-user-id" {
		t.Fatalf("in progress status=%d user=%q, want profile-user-id", inProgressResponse.Code, libraryApp.inProgressUserID)
	}

	countsResponse := serve(server, httptest.NewRequest(http.MethodGet, "/api/users/mohammad/library/counts?mediaType=movie", nil))
	if countsResponse.Code != http.StatusOK || !strings.Contains(countsResponse.Body.String(), `"completed":1`) {
		t.Fatalf("counts status=%d body=%s, want counts JSON", countsResponse.Code, countsResponse.Body.String())
	}

	pageResponse := serve(server, httptest.NewRequest(http.MethodGet, "/api/users/mohammad/library/page?mediaType=movie&status=completed&page=0&size=25&sort=rating&direction=desc", nil))
	if pageResponse.Code != http.StatusOK || !strings.Contains(pageResponse.Body.String(), `"totalElements":1`) {
		t.Fatalf("page status=%d body=%s, want paged JSON", pageResponse.Code, pageResponse.Body.String())
	}
	if libraryApp.pageSort != "rating" || libraryApp.pageDirection != "desc" || libraryApp.pageNumber != 0 || libraryApp.pageSize != 25 {
		t.Fatalf("page args sort=%q direction=%q page=%d size=%d", libraryApp.pageSort, libraryApp.pageDirection, libraryApp.pageNumber, libraryApp.pageSize)
	}
}

type fakeLibrary struct {
	importUserID     string
	importItems      int
	item              library.ItemResponse
	followingStatuses []library.FollowingStatusResponse
	favorite          library.FavoriteResponse
	rewatch          library.RewatchPassResponse
	rewatchProgress  library.RewatchProgressResponse
	rewatchEpisode   library.RewatchEpisodeProgressEntry
	rewatchBatch     library.RewatchEpisodeProgressBatchResponse
	progress         library.EpisodeProgressResponse
	episode          library.EpisodeProgressEntry
	batch            library.EpisodeProgressBatchResponse
	season           library.SeasonEntryResponse
	next             library.NextEpisodeInfoResponse
	list             []library.LibraryItemDetailResponse
	counts           library.LibraryStatusCountsResponse
	page             library.PagedResponse[library.LibraryItemDetailResponse]
	airingSoon       []library.AiringSoonResponse
	userID           string
	mediaType        string
	status           string
	tmdbID           int64
	variant          string
	upsertStatus     *string
	episodeWatched   *bool
	seasonNumber     int
	seasonStatus     *string
	seasonScore      *float64
	seasonRewatches  *int
	markNextOK       bool
	rewatchMediaType string
	rewatchTMDBID    int64
	rewatchWatched   *bool
	inProgressUserID string
	pageSort         string
	pageDirection    string
	pageNumber       int
	pageSize         int
}

func (f *fakeLibrary) GetItem(_ context.Context, userID string, mediaType string, tmdbID int64, variant string) (library.ItemResponse, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.variant = variant
	return f.item, nil
}

func (f *fakeLibrary) ListFollowingStatusesForMedia(_ context.Context, userID string, mediaType string, tmdbID int64, variant string) ([]library.FollowingStatusResponse, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.variant = variant
	return f.followingStatuses, nil
}

func (f *fakeLibrary) UpsertItem(_ context.Context, userID string, mediaType string, tmdbID int64, variant string, request library.UpsertItemRequest) (library.ItemResponse, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.variant = variant
	f.upsertStatus = request.Status
	return f.item, nil
}

func (f *fakeLibrary) DeleteItem(_ context.Context, userID string, mediaType string, tmdbID int64, variant string) error {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.variant = variant
	return nil
}

func (f *fakeLibrary) ToggleFavorite(_ context.Context, userID string, mediaType string, tmdbID int64, variant string) (library.FavoriteResponse, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.variant = variant
	return f.favorite, nil
}

func (f *fakeLibrary) LogMovieRewatch(_ context.Context, userID string, mediaType string, tmdbID int64) (library.RewatchPassResponse, error) {
	f.userID = userID
	f.rewatchMediaType = mediaType
	f.rewatchTMDBID = tmdbID
	return f.rewatch, nil
}

func (f *fakeLibrary) ImportBatch(_ context.Context, userID string, request library.ImportRequest) (library.ImportResponse, error) {
	f.importUserID = userID
	f.importItems = len(request.Items)
	return library.ImportResponse{Results: []library.ImportResult{{Outcome: library.ImportOutcomeImported}}}, nil
}

func (f *fakeLibrary) AiringSoon(_ context.Context, userID string) ([]library.AiringSoonResponse, error) {
	f.userID = userID
	return f.airingSoon, nil
}

func (f *fakeLibrary) GetEpisodeProgress(_ context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string) (library.EpisodeProgressResponse, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.variant = variant
	return f.progress, nil
}

func (f *fakeLibrary) SetEpisodeWatched(_ context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, episodeNumber int, variant string, request library.EpisodeProgressRequest) (library.EpisodeProgressEntry, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.variant = variant
	f.episodeWatched = &request.Watched
	return f.episode, nil
}

func (f *fakeLibrary) SetEpisodeWatchedBatch(_ context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string, request library.EpisodeProgressBatchRequest) (library.EpisodeProgressBatchResponse, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.variant = variant
	return f.batch, nil
}

func (f *fakeLibrary) GetSeasonEntry(_ context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string) (library.SeasonEntryResponse, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.seasonNumber = seasonNumber
	f.variant = variant
	return f.season, nil
}

func (f *fakeLibrary) UpsertSeasonEntry(_ context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string, request library.SeasonEntryRequest) (library.SeasonEntryResponse, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.seasonNumber = seasonNumber
	f.variant = variant
	f.seasonStatus = request.Status
	f.seasonScore = request.Score
	f.seasonRewatches = request.Rewatches
	return f.season, nil
}

func (f *fakeLibrary) PeekNextEpisode(_ context.Context, userID string, mediaType string, tmdbID int64, variant string) (library.NextEpisodeInfoResponse, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.variant = variant
	return f.next, nil
}

func (f *fakeLibrary) MarkNextEpisode(_ context.Context, userID string, mediaType string, tmdbID int64, variant string) (library.EpisodeProgressEntry, bool, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.variant = variant
	return f.episode, f.markNextOK, nil
}

func (f *fakeLibrary) GetSeasonRewatch(_ context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string) (library.RewatchProgressResponse, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.seasonNumber = seasonNumber
	f.variant = variant
	return f.rewatchProgress, nil
}

func (f *fakeLibrary) StartSeasonRewatch(_ context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string) (library.RewatchProgressResponse, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.seasonNumber = seasonNumber
	f.variant = variant
	return f.rewatchProgress, nil
}

func (f *fakeLibrary) SetRewatchEpisodeWatched(_ context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, episodeNumber int, variant string, request library.EpisodeProgressRequest) (library.RewatchEpisodeProgressEntry, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.seasonNumber = seasonNumber
	f.variant = variant
	f.rewatchWatched = &request.Watched
	return f.rewatchEpisode, nil
}

func (f *fakeLibrary) SetRewatchEpisodeWatchedBatch(_ context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string, request library.EpisodeProgressBatchRequest) (library.RewatchEpisodeProgressBatchResponse, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.tmdbID = tmdbID
	f.seasonNumber = seasonNumber
	f.variant = variant
	return f.rewatchBatch, nil
}

func (f *fakeLibrary) ListForUser(_ context.Context, userID string, mediaType string, status string) ([]library.LibraryItemDetailResponse, error) {
	f.userID = userID
	f.mediaType = mediaType
	f.status = status
	return f.list, nil
}

func (f *fakeLibrary) ListInProgressForUser(_ context.Context, userID string) ([]library.LibraryItemDetailResponse, error) {
	f.inProgressUserID = userID
	return f.list, nil
}

func (f *fakeLibrary) CountsForUser(_ context.Context, userID string, mediaType string) (library.LibraryStatusCountsResponse, error) {
	f.userID = userID
	f.mediaType = mediaType
	return f.counts, nil
}

func (f *fakeLibrary) PageForUser(_ context.Context, userID string, mediaType string, status string, sort string, direction string, page int, size int) (library.PagedResponse[library.LibraryItemDetailResponse], error) {
	f.userID = userID
	f.mediaType = mediaType
	f.status = status
	f.pageSort = sort
	f.pageDirection = direction
	f.pageNumber = page
	f.pageSize = size
	return f.page, nil
}
