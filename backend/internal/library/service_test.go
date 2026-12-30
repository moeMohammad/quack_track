package library

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/testutil"
)

func TestGetItemReturnsEmptyResponseWhenMediaIsUnknown(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{})

	response, err := service.GetItem(context.Background(), "user-id", "movie", 101, "main")
	if err != nil {
		t.Fatalf("GetItem returned error: %v", err)
	}

	if response.MediaType != "movie" || response.TMDBID != 101 || response.Status != nil || response.Favorite || response.MediaVariant != "main" {
		t.Fatalf("response = %#v, want empty movie library response", response)
	}
}

func TestUpsertItemAppliesStatusDefaultsAndDateRules(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"movie:101": {
				ID:          101,
				MediaType:   "movie",
				Title:       "The Quiet Hour",
				ReleaseDate: new("2024-03-01"),
				Status:      new("Released"),
				Rating10:    new(7.8),
			},
			"tv:202": {
				ID:          202,
				MediaType:   "tv",
				Title:       "Northwind",
				ReleaseDate: new("2025-01-10"),
				Status:      new("Returning Series"),
				Rating10:    new(8.4),
			},
		},
	})

	movie, err := service.UpsertItem(context.Background(), "user-id", "movie", 101, "main", UpsertItemRequest{Score: new(8.0)})
	if err != nil {
		t.Fatalf("movie UpsertItem returned error: %v", err)
	}
	if movie.Status == nil || *movie.Status != "completed" || movie.Score == nil || *movie.Score != 8.0 {
		t.Fatalf("movie response = %#v, want completed score-only update", movie)
	}
	if movie.CompletedAt == nil || *movie.CompletedAt == "" {
		t.Fatalf("movie CompletedAt = %#v, want automatic completion timestamp", movie.CompletedAt)
	}

	tv, err := service.UpsertItem(context.Background(), "user-id", "tv", 202, "main", UpsertItemRequest{Score: new(7.0)})
	if err != nil {
		t.Fatalf("tv UpsertItem returned error: %v", err)
	}
	if tv.Status == nil || *tv.Status != "watching" || tv.Score == nil || *tv.Score != 7.0 {
		t.Fatalf("tv response = %#v, want watching score-only update", tv)
	}
	if tv.StartedAt == nil || *tv.StartedAt == "" {
		t.Fatalf("tv StartedAt = %#v, want automatic start timestamp", tv.StartedAt)
	}

	_, err = service.UpsertItem(context.Background(), "user-id", "movie", 101, "main", UpsertItemRequest{Status: new("watching")})
	testutil.AssertHTTPError(t, err, 400, "Movies do not support 'watching' - use planning or completed")
}

func TestUpsertItemRejectsUnreleasedCompletionAndRating(t *testing.T) {
	future := time.Now().UTC().AddDate(0, 0, 30).Format(time.DateOnly)
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"movie:101": {
				ID:          101,
				MediaType:   "movie",
				Title:       "Future Movie",
				ReleaseDate: &future,
			},
			"tv:202": {
				ID:          202,
				MediaType:   "tv",
				Title:       "Future Show",
				ReleaseDate: &future,
				Status:      new("Returning Series"),
			},
		},
	})

	_, err := service.UpsertItem(context.Background(), "user-id", "movie", 101, "main", UpsertItemRequest{Status: new("completed")})
	testutil.AssertHTTPError(t, err, 400, "Cannot mark a movie as completed before it has been released")

	_, err = service.UpsertItem(context.Background(), "user-id", "movie", 101, "main", UpsertItemRequest{Score: new(7.0)})
	testutil.AssertHTTPError(t, err, 400, "Cannot rate this movie before it has been released")

	_, err = service.UpsertItem(context.Background(), "user-id", "tv", 202, "main", UpsertItemRequest{Status: new("completed")})
	testutil.AssertHTTPError(t, err, 400, "Cannot mark a show as completed until it has finished airing")

	_, err = service.UpsertItem(context.Background(), "user-id", "tv", 202, "main", UpsertItemRequest{Score: new(7.0)})
	testutil.AssertHTTPError(t, err, 400, "Cannot rate this show before it has premiered")

	for _, score := range []float64{-1, 10.01, 11} {
		_, err = service.UpsertItem(context.Background(), "user-id", "movie", 101, "main", UpsertItemRequest{Score: &score})
		testutil.AssertHTTPError(t, err, 400, "score must be between 0 and 10")
		_, err = service.UpsertSeasonEntry(context.Background(), "user-id", "tv", 202, 1, "main", SeasonEntryRequest{Score: &score})
		testutil.AssertHTTPError(t, err, 400, "score must be between 0 and 10")
	}
}

// endedShow has two finished seasons of two episodes each.
func endedShow() *fakeCatalog {
	aired := new("2024-01-10")
	episodes := []catalog.SeasonEpisode{{EpisodeNumber: 1, AirDate: aired}, {EpisodeNumber: 2, AirDate: aired}}
	return &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:          202,
				MediaType:   "tv",
				Title:       "Northwind",
				ReleaseDate: aired,
				Status:      new("Ended"),
				Seasons: []catalog.MediaSeason{
					{SeasonNumber: 1, EpisodeCount: 2, AirDate: aired},
					{SeasonNumber: 2, EpisodeCount: 2, AirDate: aired},
				},
			},
		},
		episodes: map[string][]catalog.SeasonEpisode{"tv:202:1": episodes, "tv:202:2": episodes},
	}
}

func setEpisodes(t *testing.T, service *Service, season int, watched bool, episodes ...int) {
	t.Helper()
	changes := []EpisodeProgressChange{}
	for _, episode := range episodes {
		changes = append(changes, EpisodeProgressChange{EpisodeNumber: episode, Watched: watched})
	}
	response, err := service.SetEpisodeWatchedBatch(context.Background(), "user-id", "tv", 202, season, "main", EpisodeProgressBatchRequest{Changes: changes})
	if err != nil || len(response.Accepted) != len(episodes) {
		t.Fatalf("SetEpisodeWatchedBatch = %#v err=%v, want every change accepted", response, err)
	}
}

func TestMarkingAnAlreadyWatchedEpisodeKeepsTheShowCompleted(t *testing.T) {
	service := NewService(NewMemoryStore(), endedShow())
	before, err := service.UpsertItem(context.Background(), "user-id", "tv", 202, "main", UpsertItemRequest{Status: new("completed"), CompletedAt: new("2025-01-05T00:00:00Z")})
	if err != nil {
		t.Fatalf("UpsertItem returned error: %v", err)
	}

	setEpisodes(t, service, 1, true, 2)
	if _, err := service.SetEpisodeWatched(context.Background(), "user-id", "tv", 202, 1, 2, "main", EpisodeProgressRequest{Watched: true}); err != nil {
		t.Fatalf("SetEpisodeWatched returned error: %v", err)
	}
	if _, marked, err := service.MarkNextEpisode(context.Background(), "user-id", "tv", 202, "main"); err != nil || marked {
		t.Fatalf("MarkNextEpisode marked=%v err=%v, want nothing to mark", marked, err)
	}

	after, err := service.GetItem(context.Background(), "user-id", "tv", 202, "main")
	if err != nil || *after.Status != "completed" || after.CompletedAt == nil || *after.CompletedAt != *before.CompletedAt {
		t.Fatalf("item = %#v err=%v, want the completed show untouched", after, err)
	}
}

func TestMarkNextEpisodeLeavesAnUnreleasedShowPlanned(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{})
	if _, err := service.UpsertItem(context.Background(), "user-id", "tv", 202, "main", UpsertItemRequest{Status: new("planning")}); err != nil {
		t.Fatalf("UpsertItem returned error: %v", err)
	}
	if _, marked, err := service.MarkNextEpisode(context.Background(), "user-id", "tv", 202, "main"); err != nil || marked {
		t.Fatalf("MarkNextEpisode marked=%v err=%v, want nothing to mark", marked, err)
	}
	item, err := service.GetItem(context.Background(), "user-id", "tv", 202, "main")
	if err != nil || *item.Status != "planning" {
		t.Fatalf("item = %#v err=%v, want planning", item, err)
	}
}

func TestEditingACompletedShowKeepsSeasonDates(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, endedShow())
	if _, err := service.UpsertItem(context.Background(), "user-id", "tv", 202, "main", UpsertItemRequest{Status: new("completed")}); err != nil {
		t.Fatalf("UpsertItem returned error: %v", err)
	}
	entry := importedEntry(t, store, "user-id", "tv", 202)
	before, _ := store.FindSeasonProgressForEntry(context.Background(), entry.ID)

	if _, err := service.UpsertItem(context.Background(), "user-id", "tv", 202, "main", UpsertItemRequest{Score: new(9.0), CompletedAt: new("2025-01-05T00:00:00Z")}); err != nil {
		t.Fatalf("UpsertItem edit returned error: %v", err)
	}

	after, _ := store.FindSeasonProgressForEntry(context.Background(), entry.ID)
	for i := range before {
		if !effectiveSeasonCompletedAt(after[i]).Equal(*effectiveSeasonCompletedAt(before[i])) {
			t.Fatalf("season %d completed at %v, want %v", after[i].SeasonNumber, effectiveSeasonCompletedAt(after[i]), effectiveSeasonCompletedAt(before[i]))
		}
	}
}

func TestUnwatchingAnEpisodeReopensItsSeason(t *testing.T) {
	service := NewService(NewMemoryStore(), endedShow())
	if _, err := service.UpsertSeasonEntry(context.Background(), "user-id", "tv", 202, 1, "main", SeasonEntryRequest{Status: new("completed")}); err != nil {
		t.Fatalf("UpsertSeasonEntry returned error: %v", err)
	}

	setEpisodes(t, service, 1, false, 2)
	season, err := service.GetSeasonEntry(context.Background(), "user-id", "tv", 202, 1, "main")
	if err != nil || *season.Status != "watching" || season.IsCompleted || season.CompletedAt != nil {
		t.Fatalf("season = %#v err=%v, want watching without a completion date", season, err)
	}
	_, err = service.StartSeasonRewatch(context.Background(), "user-id", "tv", 202, 1, "main")
	testutil.AssertHTTPError(t, err, 400, "Complete this season before starting a rewatch")

	setEpisodes(t, service, 2, true, 1, 2)
	item, err := service.GetItem(context.Background(), "user-id", "tv", 202, "main")
	if err != nil || *item.Status != "watching" {
		t.Fatalf("item = %#v err=%v, want watching while an episode is unwatched", item, err)
	}
}

func TestExplicitSeasonStatusOverridesTheWatchedCount(t *testing.T) {
	service := NewService(NewMemoryStore(), endedShow())
	setEpisodes(t, service, 1, true, 1, 2)
	for _, status := range []string{"watching", "dropped"} {
		season, err := service.UpsertSeasonEntry(context.Background(), "user-id", "tv", 202, 1, "main", SeasonEntryRequest{Status: &status})
		if err != nil || *season.Status != status || season.IsCompleted || season.CompletedAt != nil {
			t.Fatalf("season = %#v err=%v, want %s and not completed", season, err, status)
		}
	}
}

// favoritingCatalog runs a hook during the lookup that decides whether the show
// is finished, like a request that arrives while TMDB is being called.
type favoritingCatalog struct {
	*fakeCatalog
	duringLookup func()
}

func (f *favoritingCatalog) MediaMetadata(ctx context.Context, mediaType string, tmdbID int) (catalog.MediaDetail, error) {
	if f.duringLookup != nil {
		hook := f.duringLookup
		f.duringLookup = nil
		hook()
	}
	return f.fakeCatalog.MediaMetadata(ctx, mediaType, tmdbID)
}

func TestCompletingAShowKeepsAFavoriteSavedMeanwhile(t *testing.T) {
	source := &favoritingCatalog{fakeCatalog: endedShow()}
	service := NewService(NewMemoryStore(), source)
	setEpisodes(t, service, 1, true, 1, 2)
	setEpisodes(t, service, 2, true, 1)
	source.duringLookup = func() {
		if _, err := service.ToggleFavorite(context.Background(), "user-id", "tv", 202, "main"); err != nil {
			t.Errorf("ToggleFavorite returned error: %v", err)
		}
	}

	setEpisodes(t, service, 2, true, 2)

	item, err := service.GetItem(context.Background(), "user-id", "tv", 202, "main")
	if err != nil || *item.Status != "completed" || !item.Favorite {
		t.Fatalf("item = %#v err=%v, want a completed favorite", item, err)
	}
}

func TestLongEpisodeRangesPostAShortSummary(t *testing.T) {
	episodes := []int{}
	for episode := 1; episode <= 199; episode += 2 {
		episodes = append(episodes, episode)
	}
	if got := episodeRangeBody("Watched", Media{Title: "Northwind"}, 1, episodes); got != "Watched 100 episodes of Season 1 of Northwind" {
		t.Fatalf("body = %q, want a short summary", got)
	}
}

func TestToggleFavoriteCreatesPlanningEntryThenToggles(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"movie:101": {
				ID:          101,
				MediaType:   "movie",
				Title:       "The Quiet Hour",
				ReleaseDate: new("2024-03-01"),
			},
		},
	})

	first, err := service.ToggleFavorite(context.Background(), "user-id", "movie", 101, "main")
	if err != nil {
		t.Fatalf("first ToggleFavorite returned error: %v", err)
	}
	if !first.Favorite {
		t.Fatalf("first Favorite = false, want true")
	}

	item, err := service.GetItem(context.Background(), "user-id", "movie", 101, "main")
	if err != nil {
		t.Fatalf("GetItem returned error: %v", err)
	}
	if item.Status == nil || *item.Status != "planning" || !item.Favorite {
		t.Fatalf("item after favorite = %#v, want planning favorite entry", item)
	}

	second, err := service.ToggleFavorite(context.Background(), "user-id", "movie", 101, "main")
	if err != nil {
		t.Fatalf("second ToggleFavorite returned error: %v", err)
	}
	if second.Favorite {
		t.Fatalf("second Favorite = true, want false")
	}
}

func TestSpecialsVariantCreatesParentAndSpecialsMedia(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:        202,
				MediaType: "tv",
				Title:     "Northwind",
			},
		},
		specials: map[int]catalog.MediaDetail{
			202: {
				ID:           202,
				MediaType:    "tv",
				Title:        "Northwind: Specials",
				MediaVariant: "specials",
				ParentTitle:  new("Northwind"),
			},
		},
	})

	if _, err := service.UpsertItem(context.Background(), "user-id", "tv", 202, "specials", UpsertItemRequest{Status: new("planning")}); err != nil {
		t.Fatalf("UpsertItem specials returned error: %v", err)
	}
	parent, ok, err := store.FindMedia(context.Background(), "tv", 202, "main")
	if err != nil || !ok {
		t.Fatalf("parent media ok=%v err=%v, want main media row", ok, err)
	}
	specials, ok, err := store.FindMedia(context.Background(), "tv", 202, "specials")
	if err != nil || !ok {
		t.Fatalf("specials media ok=%v err=%v, want specials media row", ok, err)
	}
	if specials.ParentMediaID == nil || *specials.ParentMediaID != parent.ID || specials.VariantSeasonNumber == nil || *specials.VariantSeasonNumber != 0 {
		t.Fatalf("specials parent=%#v season=%#v, want parent %q season 0", specials.ParentMediaID, specials.VariantSeasonNumber, parent.ID)
	}
}

func TestLogMovieRewatchRequiresCompletedMovieAndCountsRewatches(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"movie:101": {ID: 101, MediaType: "movie", Title: "The Quiet Hour", ReleaseDate: new("2024-03-01")},
		},
	})

	_, err := service.LogMovieRewatch(context.Background(), "user-id", "tv", 202)
	testutil.AssertHTTPError(t, err, 400, "Movie rewatches are movie-only")

	_, err = service.LogMovieRewatch(context.Background(), "user-id", "movie", 101)
	testutil.AssertHTTPError(t, err, 400, "Complete the movie before logging a rewatch")

	if _, err := service.UpsertItem(context.Background(), "user-id", "movie", 101, "main", UpsertItemRequest{Status: new("completed")}); err != nil {
		t.Fatalf("UpsertItem returned error: %v", err)
	}
	first, err := service.LogMovieRewatch(context.Background(), "user-id", "movie", 101)
	if err != nil {
		t.Fatalf("first LogMovieRewatch returned error: %v", err)
	}
	if first.Scope != "movie" || first.Status != "completed" || first.SeasonNumber != nil || first.Rewatches != 1 || first.CompletedAt == nil {
		t.Fatalf("first response = %#v, want completed movie rewatch count 1", first)
	}
	second, err := service.LogMovieRewatch(context.Background(), "user-id", "movie", 101)
	if err != nil {
		t.Fatalf("second LogMovieRewatch returned error: %v", err)
	}
	if second.Rewatches != 2 {
		t.Fatalf("second count = %d, want 2", second.Rewatches)
	}
	item, err := service.GetItem(context.Background(), "user-id", "movie", 101, "main")
	if err != nil || item.Rewatches != 2 {
		t.Fatalf("GetItem = %#v err=%v, want 2 rewatches", item, err)
	}
	item, err = service.UpsertItem(context.Background(), "user-id", "movie", 101, "main", UpsertItemRequest{Score: new(8.0)})
	if err != nil || item.Rewatches != 2 {
		t.Fatalf("UpsertItem = %#v err=%v, want 2 rewatches", item, err)
	}
}

func TestNewRewatchPassesLetStoreAssignID(t *testing.T) {
	store := &storeAssignedRewatchIDStore{
		MemoryStore:         NewMemoryStore(),
		knownRewatchPassIDs: map[string]bool{},
	}
	service := NewService(store, &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"movie:101": {ID: 101, MediaType: "movie", Title: "The Quiet Hour", ReleaseDate: new("2024-03-01")},
			"tv:202": {
				ID:          202,
				MediaType:   "tv",
				Title:       "Northwind",
				ReleaseDate: new("2025-01-10"),
				Seasons:     []catalog.MediaSeason{{SeasonNumber: 1, AirDate: new("2025-01-10")}},
			},
		},
	})

	if _, err := service.UpsertItem(context.Background(), "user-id", "movie", 101, "main", UpsertItemRequest{Status: new("completed")}); err != nil {
		t.Fatalf("UpsertItem movie returned error: %v", err)
	}
	if _, err := service.LogMovieRewatch(context.Background(), "user-id", "movie", 101); err != nil {
		t.Fatalf("LogMovieRewatch returned error: %v", err)
	}

	if _, err := service.UpsertItem(context.Background(), "user-id", "tv", 202, "main", UpsertItemRequest{Status: new("watching")}); err != nil {
		t.Fatalf("UpsertItem tv returned error: %v", err)
	}
	if _, err := service.UpsertSeasonEntry(context.Background(), "user-id", "tv", 202, 1, "main", SeasonEntryRequest{Status: new("completed")}); err != nil {
		t.Fatalf("UpsertSeasonEntry returned error: %v", err)
	}
	if _, err := service.StartSeasonRewatch(context.Background(), "user-id", "tv", 202, 1, "main"); err != nil {
		t.Fatalf("StartSeasonRewatch returned error: %v", err)
	}
}

func TestCountsForUserGroupsStatusesByMediaType(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"movie:101": {ID: 101, MediaType: "movie", Title: "One", ReleaseDate: new("2024-03-01")},
			"movie:102": {ID: 102, MediaType: "movie", Title: "Two", ReleaseDate: new("2024-04-01")},
			"tv:202":    {ID: 202, MediaType: "tv", Title: "Northwind", ReleaseDate: new("2025-01-10")},
		},
	})
	if _, err := service.UpsertItem(context.Background(), "user-id", "movie", 101, "main", UpsertItemRequest{Status: new("completed")}); err != nil {
		t.Fatalf("UpsertItem movie 101 returned error: %v", err)
	}
	if _, err := service.UpsertItem(context.Background(), "user-id", "movie", 102, "main", UpsertItemRequest{Status: new("planning")}); err != nil {
		t.Fatalf("UpsertItem movie 102 returned error: %v", err)
	}
	if _, err := service.UpsertItem(context.Background(), "user-id", "tv", 202, "main", UpsertItemRequest{Status: new("watching")}); err != nil {
		t.Fatalf("UpsertItem tv returned error: %v", err)
	}

	counts, err := service.CountsForUser(context.Background(), "user-id", "movie")
	if err != nil {
		t.Fatalf("CountsForUser returned error: %v", err)
	}
	if counts.All != 2 || counts.Completed != 1 || counts.Planning != 1 || counts.Watching != 0 {
		t.Fatalf("counts = %#v, want two movie entries grouped by status", counts)
	}
}

func TestListForUserReturnsLibraryDetailWithSeasonAndEpisodeCounts(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:          202,
				MediaType:   "tv",
				Title:       "Northwind",
				ReleaseDate: new("2025-01-10"),
				ReleaseYear: new(2025),
				PosterPath:  new("/poster.jpg"),
				Rating10:    new(8.4),
				Seasons:     []catalog.MediaSeason{{SeasonNumber: 1, AirDate: new("2025-01-10")}},
			},
		},
	})
	if _, err := service.UpsertItem(context.Background(), "user-id", "tv", 202, "main", UpsertItemRequest{Status: new("watching"), Score: new(7.2)}); err != nil {
		t.Fatalf("UpsertItem returned error: %v", err)
	}
	if _, err := service.UpsertSeasonEntry(context.Background(), "user-id", "tv", 202, 1, "main", SeasonEntryRequest{Status: new("watching"), Score: new(8.0)}); err != nil {
		t.Fatalf("UpsertSeasonEntry returned error: %v", err)
	}
	if _, err := service.SetEpisodeWatched(context.Background(), "user-id", "tv", 202, 1, 2, "main", EpisodeProgressRequest{Watched: true}); err != nil {
		t.Fatalf("SetEpisodeWatched returned error: %v", err)
	}

	items, err := service.ListForUser(context.Background(), "user-id", "tv", "")
	if err != nil {
		t.Fatalf("ListForUser returned error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len(items) = %d, want 1; items=%#v", len(items), items)
	}
	item := items[0]
	if item.MediaType != "tv" || item.TMDBID != 202 || item.Title != "Northwind" || item.Status == nil || *item.Status != "watching" || item.WatchedEpisodeCount != 1 {
		t.Fatalf("item = %#v, want TV detail with watched count", item)
	}
	if len(item.Seasons) != 1 || item.Seasons[0].SeasonNumber != 1 || item.Seasons[0].Status == nil || *item.Seasons[0].Status != "watching" {
		t.Fatalf("seasons = %#v, want S1 watching summary", item.Seasons)
	}
}

func TestListForUserMarksWatchingTVWithAiredUnwatchedEpisode(t *testing.T) {
	past := time.Now().UTC().AddDate(0, 0, -2).Format(time.DateOnly)
	future := time.Now().UTC().AddDate(0, 0, 7).Format(time.DateOnly)
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:          202,
				MediaType:   "tv",
				Title:       "Northwind",
				ReleaseDate: new("2025-01-10"),
				Seasons:     []catalog.MediaSeason{{SeasonNumber: 1, AirDate: &past}, {SeasonNumber: 2, AirDate: &future}},
			},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {
				{EpisodeNumber: 1, Title: "Pilot", AirDate: &past},
				{EpisodeNumber: 2, Title: "Next", AirDate: &future},
			},
		},
	})
	if _, err := service.UpsertItem(context.Background(), "user-id", "tv", 202, "main", UpsertItemRequest{Status: new("watching")}); err != nil {
		t.Fatalf("UpsertItem returned error: %v", err)
	}

	items, err := service.ListForUser(context.Background(), "user-id", "tv", "")
	if err != nil {
		t.Fatalf("ListForUser returned error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len(items) = %d, want 1; items=%#v", len(items), items)
	}
	if items[0].AiredSeasonCount == nil || *items[0].AiredSeasonCount != 1 {
		t.Fatalf("airedSeasonCount = %v, want 1", items[0].AiredSeasonCount)
	}
	if items[0].HasUnwatchedAiredEpisode == nil || !*items[0].HasUnwatchedAiredEpisode {
		t.Fatalf("hasUnwatchedAiredEpisode = %#v, want true", items[0].HasUnwatchedAiredEpisode)
	}

	if _, err := service.SetEpisodeWatched(context.Background(), "user-id", "tv", 202, 1, 1, "main", EpisodeProgressRequest{Watched: true}); err != nil {
		t.Fatalf("SetEpisodeWatched returned error: %v", err)
	}
	items, err = service.ListForUser(context.Background(), "user-id", "tv", "")
	if err != nil {
		t.Fatalf("ListForUser after watched episode returned error: %v", err)
	}
	if items[0].HasUnwatchedAiredEpisode == nil || *items[0].HasUnwatchedAiredEpisode {
		t.Fatalf("hasUnwatchedAiredEpisode after catching up = %#v, want false", items[0].HasUnwatchedAiredEpisode)
	}
}

func startSeasonOneRewatch(t *testing.T, service *Service) {
	t.Helper()
	if _, err := service.UpsertSeasonEntry(context.Background(), "user-id", "tv", 202, 1, "main", SeasonEntryRequest{Status: new("completed")}); err != nil {
		t.Fatalf("UpsertSeasonEntry returned error: %v", err)
	}
	if _, err := service.StartSeasonRewatch(context.Background(), "user-id", "tv", 202, 1, "main"); err != nil {
		t.Fatalf("StartSeasonRewatch returned error: %v", err)
	}
}

func TestListForUserIncludesActiveSeasonRewatchSummary(t *testing.T) {
	past := time.Now().UTC().AddDate(0, 0, -2).Format(time.DateOnly)
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:          202,
				MediaType:   "tv",
				Title:       "Northwind",
				ReleaseDate: new("2025-01-10"),
				Seasons:     []catalog.MediaSeason{{SeasonNumber: 1, AirDate: &past, EpisodeCount: 3}},
			},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {
				{EpisodeNumber: 1, Title: "Pilot", AirDate: &past},
				{EpisodeNumber: 2, Title: "Middle", AirDate: &past},
				{EpisodeNumber: 3, Title: "Finale", AirDate: &past},
			},
		},
	})
	startSeasonOneRewatch(t, service)
	if _, err := service.SetRewatchEpisodeWatched(context.Background(), "user-id", "tv", 202, 1, 1, "main", EpisodeProgressRequest{Watched: true}); err != nil {
		t.Fatalf("SetRewatchEpisodeWatched returned error: %v", err)
	}

	items, err := service.ListForUser(context.Background(), "user-id", "tv", "")
	if err != nil {
		t.Fatalf("ListForUser returned error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len(items) = %d, want 1; items=%#v", len(items), items)
	}
	active := items[0].ActiveRewatch
	if active == nil || active.SeasonNumber != 1 || active.NextEpisodeNumber == nil || *active.NextEpisodeNumber != 2 || active.WatchedEpisodeCount != 1 || active.TotalEpisodeCount == nil || *active.TotalEpisodeCount != 3 || active.StartedAt == nil {
		t.Fatalf("activeRewatch = %#v, want S1 next E2 with 1/3 watched", active)
	}
}

func TestPageForUserAppliesSizeAndSortsByRating(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"movie:101": {ID: 101, MediaType: "movie", Title: "Lower", ReleaseDate: new("2024-03-01")},
			"movie:102": {ID: 102, MediaType: "movie", Title: "Higher", ReleaseDate: new("2024-04-01")},
		},
	})
	if _, err := service.UpsertItem(context.Background(), "user-id", "movie", 101, "main", UpsertItemRequest{Status: new("completed"), Score: new(6.0)}); err != nil {
		t.Fatalf("UpsertItem 101 returned error: %v", err)
	}
	if _, err := service.UpsertItem(context.Background(), "user-id", "movie", 102, "main", UpsertItemRequest{Status: new("completed"), Score: new(9.0)}); err != nil {
		t.Fatalf("UpsertItem 102 returned error: %v", err)
	}

	page, err := service.PageForUser(context.Background(), "user-id", "movie", "completed", "rating", "desc", 0, 1)
	if err != nil {
		t.Fatalf("PageForUser returned error: %v", err)
	}
	if page.TotalElements != 2 || page.TotalPages != 2 || page.Last || len(page.Content) != 1 || page.Content[0].TMDBID != 102 {
		t.Fatalf("page = %#v, want first rated movie page", page)
	}
}

func TestSeasonRewatchRequiresCompletedSeasonAndTracksEpisodes(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:          202,
				MediaType:   "tv",
				Title:       "Northwind",
				ReleaseDate: new("2025-01-10"),
				Seasons:     []catalog.MediaSeason{{SeasonNumber: 1, AirDate: new("2025-01-10")}},
			},
		},
	})

	empty, err := service.GetSeasonRewatch(context.Background(), "user-id", "tv", 202, 1, "main")
	if err != nil {
		t.Fatalf("GetSeasonRewatch empty returned error: %v", err)
	}
	if empty.Status != nil || len(empty.Episodes) != 0 || empty.SeasonRewatches != 0 {
		t.Fatalf("empty = %#v, want empty rewatch progress", empty)
	}

	if _, err := service.UpsertItem(context.Background(), "user-id", "tv", 202, "main", UpsertItemRequest{Status: new("watching")}); err != nil {
		t.Fatalf("UpsertItem returned error: %v", err)
	}
	_, err = service.StartSeasonRewatch(context.Background(), "user-id", "tv", 202, 1, "main")
	testutil.AssertHTTPError(t, err, 400, "Complete this season before starting a rewatch")

	if _, err := service.UpsertSeasonEntry(context.Background(), "user-id", "tv", 202, 1, "main", SeasonEntryRequest{Status: new("completed")}); err != nil {
		t.Fatalf("UpsertSeasonEntry returned error: %v", err)
	}
	started, err := service.StartSeasonRewatch(context.Background(), "user-id", "tv", 202, 1, "main")
	if err != nil {
		t.Fatalf("StartSeasonRewatch returned error: %v", err)
	}
	if started.Status == nil || *started.Status != "active" || started.StartedAt == nil || started.SeasonNumber != 1 {
		t.Fatalf("started = %#v, want active pass", started)
	}

	entry, err := service.SetRewatchEpisodeWatched(context.Background(), "user-id", "tv", 202, 1, 2, "main", EpisodeProgressRequest{Watched: true})
	if err != nil {
		t.Fatalf("SetRewatchEpisodeWatched returned error: %v", err)
	}
	if entry.EpisodeNumber != 2 || !entry.Watched || entry.PassCompleted {
		t.Fatalf("entry = %#v, want watched episode without completing pass", entry)
	}

	progress, err := service.GetSeasonRewatch(context.Background(), "user-id", "tv", 202, 1, "main")
	if err != nil {
		t.Fatalf("GetSeasonRewatch returned error: %v", err)
	}
	if progress.Status == nil || *progress.Status != "active" || len(progress.Episodes) != 1 || progress.Episodes[0].EpisodeNumber != 2 || !progress.Episodes[0].Watched {
		t.Fatalf("progress = %#v, want active progress with watched E2", progress)
	}
}

func TestSeasonRewatchBatchAcceptsValidChangesAndRejectsInvalidEpisodeNumbers(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:          202,
				MediaType:   "tv",
				Title:       "Northwind",
				ReleaseDate: new("2025-01-10"),
				Seasons:     []catalog.MediaSeason{{SeasonNumber: 1, EpisodeCount: 2}},
			},
		},
	})
	startSeasonOneRewatch(t, service)

	response, err := service.SetRewatchEpisodeWatchedBatch(context.Background(), "user-id", "tv", 202, 1, "main", EpisodeProgressBatchRequest{
		Changes: []EpisodeProgressChange{
			{EpisodeNumber: 1, Watched: true},
			{EpisodeNumber: 0, Watched: true},
			{EpisodeNumber: 3, Watched: false},
		},
	})
	if err != nil {
		t.Fatalf("SetRewatchEpisodeWatchedBatch returned error: %v", err)
	}
	if len(response.Accepted) != 2 || response.Accepted[0].EpisodeNumber != 1 || response.Accepted[1].EpisodeNumber != 3 {
		t.Fatalf("accepted = %#v, want episodes 1 and 3", response.Accepted)
	}
	if len(response.RejectedEpisodeNumbers) != 1 || response.RejectedEpisodeNumbers[0] != 0 {
		t.Fatalf("rejected = %#v, want [0]", response.RejectedEpisodeNumbers)
	}
}

func TestSeasonRewatchCompletesPassWhenAllAiredEpisodesAreRewatched(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:          202,
				MediaType:   "tv",
				Title:       "Northwind",
				ReleaseDate: new("2025-01-10"),
				Seasons:     []catalog.MediaSeason{{SeasonNumber: 1, EpisodeCount: 2}},
			},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {
				{EpisodeNumber: 1, Title: "Pilot", AirDate: new("2026-04-01")},
				{EpisodeNumber: 2, Title: "Second", AirDate: new("2026-04-08")},
			},
		},
	})
	startSeasonOneRewatch(t, service)
	if first, err := service.SetRewatchEpisodeWatched(context.Background(), "user-id", "tv", 202, 1, 1, "main", EpisodeProgressRequest{Watched: true}); err != nil || first.PassCompleted {
		t.Fatalf("first rewatch = %#v err=%v, want incomplete pass", first, err)
	}

	second, err := service.SetRewatchEpisodeWatched(context.Background(), "user-id", "tv", 202, 1, 2, "main", EpisodeProgressRequest{Watched: true})
	if err != nil {
		t.Fatalf("second SetRewatchEpisodeWatched returned error: %v", err)
	}
	if !second.PassCompleted || second.SeasonRewatches != 1 {
		t.Fatalf("second rewatch = %#v, want completed pass with count", second)
	}
}

func TestDeleteItemRemovesExistingEntryOnly(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"movie:101": {
				ID:          101,
				MediaType:   "movie",
				Title:       "The Quiet Hour",
				ReleaseDate: new("2024-03-01"),
			},
		},
	})

	if _, err := service.UpsertItem(context.Background(), "user-id", "movie", 101, "main", UpsertItemRequest{Status: new("planning")}); err != nil {
		t.Fatalf("UpsertItem returned error: %v", err)
	}
	if err := service.DeleteItem(context.Background(), "user-id", "movie", 101, "main"); err != nil {
		t.Fatalf("DeleteItem returned error: %v", err)
	}
	item, err := service.GetItem(context.Background(), "user-id", "movie", 101, "main")
	if err != nil {
		t.Fatalf("GetItem returned error: %v", err)
	}
	if item.Status != nil || item.Favorite {
		t.Fatalf("item after delete = %#v, want empty response", item)
	}

	if err := service.DeleteItem(context.Background(), "user-id", "movie", 999, "main"); err != nil {
		t.Fatalf("DeleteItem unknown media returned error: %v", err)
	}
}

func TestUpsertItemCreatesStatusActivityOnlyWhenStatusChanges(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"movie:101": {
				ID:          101,
				MediaType:   "movie",
				Title:       "The Quiet Hour",
				ReleaseDate: new("2024-03-01"),
			},
		},
	})

	if _, err := service.UpsertItem(context.Background(), "user-id", "movie", 101, "main", UpsertItemRequest{Status: new("planning")}); err != nil {
		t.Fatalf("UpsertItem planning returned error: %v", err)
	}
	activities := store.LibraryActivities()
	if len(activities) != 1 || activities[0].Body != "Plans to watch The Quiet Hour" || activities[0].Metadata != `{"status":"planning","previousStatus":null}` {
		t.Fatalf("activities after planning = %#v", activities)
	}

	movie, err := service.UpsertItem(context.Background(), "user-id", "movie", 101, "main", UpsertItemRequest{Score: new(8.0)})
	if err != nil {
		t.Fatalf("UpsertItem score-only returned error: %v", err)
	}
	if movie.Status == nil || *movie.Status != "completed" || movie.Score == nil || *movie.Score != 8.0 {
		t.Fatalf("movie after score-only update = %#v, want completed with score", movie)
	}
	activities = store.LibraryActivities()
	if len(activities) != 2 || activities[1].Body != "Watched The Quiet Hour" || activities[1].Metadata != `{"status":"completed","previousStatus":"planning"}` {
		t.Fatalf("activities after score-only update = %#v", activities)
	}

	if _, err := service.UpsertItem(context.Background(), "user-id", "movie", 101, "main", UpsertItemRequest{Status: new("completed")}); err != nil {
		t.Fatalf("UpsertItem completed returned error: %v", err)
	}
	if len(store.LibraryActivities()) != 2 {
		t.Fatalf("activities after explicit completed = %#v, want no duplicate", store.LibraryActivities())
	}
}

func TestEpisodeProgressCreatesWatchingEntryAndCanBeReadBack(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:          202,
				MediaType:   "tv",
				Title:       "Northwind",
				ReleaseDate: new("2025-01-10"),
				Status:      new("Returning Series"),
			},
		},
	})

	entry, err := service.SetEpisodeWatched(context.Background(), "user-id", "tv", 202, 1, 2, "main", EpisodeProgressRequest{Watched: true})
	if err != nil {
		t.Fatalf("SetEpisodeWatched returned error: %v", err)
	}
	if entry.SeasonNumber != 1 || entry.EpisodeNumber != 2 || !entry.Watched {
		t.Fatalf("entry = %#v, want watched S1E2", entry)
	}

	item, err := service.GetItem(context.Background(), "user-id", "tv", 202, "main")
	if err != nil {
		t.Fatalf("GetItem returned error: %v", err)
	}
	if item.Status == nil || *item.Status != "watching" || item.StartedAt == nil {
		t.Fatalf("library item = %#v, want watching with start date", item)
	}

	progress, err := service.GetEpisodeProgress(context.Background(), "user-id", "tv", 202, 1, "main")
	if err != nil {
		t.Fatalf("GetEpisodeProgress returned error: %v", err)
	}
	if len(progress.Episodes) != 1 || progress.Episodes[0].EpisodeNumber != 2 || !progress.Episodes[0].Watched {
		t.Fatalf("progress = %#v, want watched episode 2", progress)
	}
}

func TestEpisodeProgressRejectsKnownUnairedEpisode(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {ID: 202, MediaType: "tv", Title: "Northwind"},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {
				{EpisodeNumber: 1, Title: "Future", AirDate: new("2999-01-01")},
			},
		},
	})

	_, err := service.SetEpisodeWatched(context.Background(), "user-id", "tv", 202, 1, 1, "main", EpisodeProgressRequest{Watched: true})
	testutil.AssertHTTPError(t, err, 400, "This episode has not aired yet")
}

func TestEpisodeProgressBatchAcceptsValidChangesAndRejectsInvalidEpisodeNumbers(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:          202,
				MediaType:   "tv",
				Title:       "Northwind",
				ReleaseDate: new("2025-01-10"),
				Seasons:     []catalog.MediaSeason{{SeasonNumber: 1, AirDate: new("2025-01-10")}},
			},
		},
	})

	response, err := service.SetEpisodeWatchedBatch(context.Background(), "user-id", "tv", 202, 1, "main", EpisodeProgressBatchRequest{
		Changes: []EpisodeProgressChange{
			{EpisodeNumber: 1, Watched: true},
			{EpisodeNumber: 0, Watched: true},
			{EpisodeNumber: 3, Watched: false},
		},
	})
	if err != nil {
		t.Fatalf("SetEpisodeWatchedBatch returned error: %v", err)
	}
	if len(response.Accepted) != 2 || response.Accepted[0].EpisodeNumber != 1 || response.Accepted[1].EpisodeNumber != 3 {
		t.Fatalf("accepted = %#v, want episodes 1 and 3", response.Accepted)
	}
	if len(response.RejectedEpisodeNumbers) != 1 || response.RejectedEpisodeNumbers[0] != 0 {
		t.Fatalf("rejected = %#v, want [0]", response.RejectedEpisodeNumbers)
	}
}

func TestEpisodeProgressBatchCompletesSeasonWhenAllAiredEpisodesAreWatched(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {ID: 202, MediaType: "tv", Title: "Northwind", ReleaseDate: new("2025-01-10")},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {
				{EpisodeNumber: 1, Title: "Pilot", AirDate: new("2026-04-01")},
				{EpisodeNumber: 2, Title: "Second", AirDate: new("2026-04-08")},
			},
		},
	})

	if _, err := service.SetEpisodeWatchedBatch(context.Background(), "user-id", "tv", 202, 1, "main", EpisodeProgressBatchRequest{
		Changes: []EpisodeProgressChange{
			{EpisodeNumber: 1, Watched: true},
			{EpisodeNumber: 2, Watched: true},
		},
	}); err != nil {
		t.Fatalf("SetEpisodeWatchedBatch returned error: %v", err)
	}

	season, err := service.GetSeasonEntry(context.Background(), "user-id", "tv", 202, 1, "main")
	if err != nil {
		t.Fatalf("GetSeasonEntry returned error: %v", err)
	}
	if season.Status == nil || *season.Status != "completed" || !season.IsCompleted || season.WatchedEpisodeCount != 2 || season.TotalEpisodeCount == nil || *season.TotalEpisodeCount != 2 {
		t.Fatalf("season = %#v, want completed with two watched episodes", season)
	}
}

func TestEpisodeProgressBatchPostsOneEpisodeRangeActivity(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {ID: 202, MediaType: "tv", Title: "Northwind", ReleaseDate: new("2025-01-10")},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {
				{EpisodeNumber: 1, Title: "Pilot", AirDate: new("2026-04-01")},
				{EpisodeNumber: 2, Title: "Second", AirDate: new("2026-04-08")},
				{EpisodeNumber: 3, Title: "Third", AirDate: new("2026-04-15")},
			},
		},
	})

	if _, err := service.SetEpisodeWatchedBatch(context.Background(), "user-id", "tv", 202, 1, "main", EpisodeProgressBatchRequest{
		Changes: []EpisodeProgressChange{
			{EpisodeNumber: 2, Watched: true},
			{EpisodeNumber: 1, Watched: true},
		},
	}); err != nil {
		t.Fatalf("SetEpisodeWatchedBatch returned error: %v", err)
	}
	wantSummary := "Watched Season 1 Episodes 1-2 of Northwind"
	activities := store.LibraryActivities()
	if len(activities) != 2 {
		t.Fatalf("activities = %#v, want status and episode activity", activities)
	}
	activity := activities[1]
	if activity.ActivityType != "episode_watched" || activity.Body != wantSummary || activity.SeasonNumber == nil || *activity.SeasonNumber != 1 || activity.EpisodeNumber == nil || *activity.EpisodeNumber != 1 {
		t.Fatalf("episode activity = %#v, want watched episode range activity", activity)
	}
	if activity.Metadata != `{"scope":"episode_range","seasonNumber":1,"episodeNumbers":[1,2]}` {
		t.Fatalf("metadata = %q, want episode range metadata", activity.Metadata)
	}
}

func TestEpisodeProgressMergesRecentEpisodeActivity(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {ID: 202, MediaType: "tv", Title: "Northwind", ReleaseDate: new("2025-01-10")},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {
				{EpisodeNumber: 1, Title: "Pilot", AirDate: new("2026-04-01")},
				{EpisodeNumber: 2, Title: "Second", AirDate: new("2026-04-08")},
				{EpisodeNumber: 3, Title: "Third", AirDate: new("2026-04-15")},
			},
		},
	})

	if _, err := service.SetEpisodeWatched(context.Background(), "user-id", "tv", 202, 1, 1, "main", EpisodeProgressRequest{Watched: true}); err != nil {
		t.Fatalf("SetEpisodeWatched episode 1 returned error: %v", err)
	}
	if _, err := service.SetEpisodeWatched(context.Background(), "user-id", "tv", 202, 1, 2, "main", EpisodeProgressRequest{Watched: true}); err != nil {
		t.Fatalf("SetEpisodeWatched episode 2 returned error: %v", err)
	}

	activities := store.LibraryActivities()
	if len(activities) != 2 {
		t.Fatalf("activities = %#v, want status plus merged episode activity", activities)
	}
	activity := activities[1]
	if activity.ActivityType != "episode_watched" || activity.Body != "Watched Season 1 Episodes 1-2 of Northwind" {
		t.Fatalf("activity = %#v, want merged episode activity", activity)
	}
	if activity.Metadata != `{"scope":"episode_range","seasonNumber":1,"episodeNumbers":[1,2]}` {
		t.Fatalf("metadata = %q, want merged episode metadata", activity.Metadata)
	}
}

func TestEpisodeProgressConcurrentTogglesMergeIntoOneActivity(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {ID: 202, MediaType: "tv", Title: "Northwind", ReleaseDate: new("2025-01-10")},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {
				{EpisodeNumber: 1, Title: "Pilot", AirDate: new("2026-04-01")},
				{EpisodeNumber: 2, Title: "Second", AirDate: new("2026-04-08")},
				{EpisodeNumber: 3, Title: "Third", AirDate: new("2026-04-15")},
				{EpisodeNumber: 4, Title: "Fourth", AirDate: new("2026-04-22")},
				{EpisodeNumber: 5, Title: "Fifth", AirDate: new("2026-04-29")},
				{EpisodeNumber: 6, Title: "Sixth", AirDate: new("2026-05-06")},
			},
		},
	})

	if _, err := service.SetEpisodeWatched(context.Background(), "user-id", "tv", 202, 1, 1, "main", EpisodeProgressRequest{Watched: true}); err != nil {
		t.Fatalf("SetEpisodeWatched episode 1 returned error: %v", err)
	}

	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i, episode := range []int{2, 3, 4, 5} {
		wg.Go(func() {
			_, errs[i] = service.SetEpisodeWatched(context.Background(), "user-id", "tv", 202, 1, episode, "main", EpisodeProgressRequest{Watched: true})
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent SetEpisodeWatched %d returned error: %v", i, err)
		}
	}

	activities := store.LibraryActivities()
	episodeActivities := []LibraryActivity{}
	for _, activity := range activities {
		if activity.ActivityType == "episode_watched" {
			episodeActivities = append(episodeActivities, activity)
		}
	}
	if len(episodeActivities) != 1 {
		t.Fatalf("episode activities = %#v, want a single merged activity", episodeActivities)
	}
	activity := episodeActivities[0]
	if activity.Body != "Watched Season 1 Episodes 1-5 of Northwind" {
		t.Fatalf("body = %q, want all episodes merged into one range", activity.Body)
	}
	if activity.Metadata != `{"scope":"episode_range","seasonNumber":1,"episodeNumbers":[1,2,3,4,5]}` {
		t.Fatalf("metadata = %q, want merged episode metadata", activity.Metadata)
	}
}

func TestRewatchEpisodeBatchPostsRangeSeasonAndShowActivities(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:          202,
				MediaType:   "tv",
				Title:       "Northwind",
				ReleaseDate: new("2025-01-10"),
				Seasons:     []catalog.MediaSeason{{SeasonNumber: 1, EpisodeCount: 2}},
			},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {
				{EpisodeNumber: 1, Title: "Pilot", AirDate: new("2026-04-01")},
				{EpisodeNumber: 2, Title: "Second", AirDate: new("2026-04-08")},
			},
		},
	})
	startSeasonOneRewatch(t, service)

	if _, err := service.SetRewatchEpisodeWatchedBatch(context.Background(), "user-id", "tv", 202, 1, "main", EpisodeProgressBatchRequest{
		Changes: []EpisodeProgressChange{
			{EpisodeNumber: 2, Watched: true},
			{EpisodeNumber: 1, Watched: true},
		},
	}); err != nil {
		t.Fatalf("SetRewatchEpisodeWatchedBatch returned error: %v", err)
	}
	wantSummary := "Rewatched Season 1 Episodes 1-2 of Northwind"
	activities := store.LibraryActivities()
	if len(activities) < 3 {
		t.Fatalf("activities = %#v, want rewatch activity entries", activities)
	}
	rewatch := activities[len(activities)-3]
	season := activities[len(activities)-2]
	show := activities[len(activities)-1]
	if rewatch.ActivityType != "episode_rewatched" || rewatch.Body != wantSummary {
		t.Fatalf("rewatch activity = %#v, want episode rewatch range", rewatch)
	}
	if season.ActivityType != "season_rewatched" || season.Body != "Rewatched Season 1 of Northwind" {
		t.Fatalf("season activity = %#v, want season rewatched", season)
	}
	if show.ActivityType != "show_rewatched" || show.Body != "Rewatched Northwind" {
		t.Fatalf("show activity = %#v, want show rewatched", show)
	}
}

func TestGetSeasonEntryReturnsEmptyResponseWhenEntryIsUnknown(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{})

	response, err := service.GetSeasonEntry(context.Background(), "user-id", "tv", 202, 1, "main")
	if err != nil {
		t.Fatalf("GetSeasonEntry returned error: %v", err)
	}

	if response.MediaType != "tv" || response.TMDBID != 202 || response.SeasonNumber != 1 || response.Status != nil || response.Score != nil || response.WatchedEpisodeCount != 0 || response.TotalEpisodeCount != nil || response.IsCompleted || response.StartedAt != nil || response.CompletedAt != nil || response.Rewatches != 0 {
		t.Fatalf("response = %#v, want empty season response", response)
	}

	_, err = service.GetSeasonEntry(context.Background(), "user-id", "movie", 101, 1, "main")
	testutil.AssertHTTPError(t, err, 400, "Episodes/seasons are TV-only")
}

func TestUpsertSeasonEntryCreatesWatchingShowAndStoresSeasonFields(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:          202,
				MediaType:   "tv",
				Title:       "Northwind",
				ReleaseDate: new("2025-01-10"),
				Seasons:     []catalog.MediaSeason{{SeasonNumber: 1, AirDate: new("2025-01-10")}},
			},
		},
	})

	startedAt := "2026-05-01T10:00:00Z"
	response, err := service.UpsertSeasonEntry(context.Background(), "user-id", "tv", 202, 1, "main", SeasonEntryRequest{
		Status:    new("watching"),
		Score:     new(8.26),
		Rewatches: new(-2),
		StartedAt: &startedAt,
	})
	if err != nil {
		t.Fatalf("UpsertSeasonEntry returned error: %v", err)
	}
	if response.Status == nil || *response.Status != "watching" {
		t.Fatalf("status = %#v, want watching", response.Status)
	}
	if response.Score == nil || *response.Score != 8.3 {
		t.Fatalf("score = %#v, want rounded 8.3", response.Score)
	}
	if response.Rewatches != 0 {
		t.Fatalf("rewatches = %d, want clamped 0", response.Rewatches)
	}
	if response.StartedAt == nil || *response.StartedAt != startedAt {
		t.Fatalf("startedAt = %#v, want override %q", response.StartedAt, startedAt)
	}

	item, err := service.GetItem(context.Background(), "user-id", "tv", 202, "main")
	if err != nil {
		t.Fatalf("GetItem returned error: %v", err)
	}
	if item.Status == nil || *item.Status != "watching" || item.StartedAt == nil {
		t.Fatalf("show item = %#v, want watching entry", item)
	}

	readBack, err := service.GetSeasonEntry(context.Background(), "user-id", "tv", 202, 1, "main")
	if err != nil {
		t.Fatalf("GetSeasonEntry returned error: %v", err)
	}
	if readBack.Status == nil || *readBack.Status != "watching" || readBack.Score == nil || *readBack.Score != 8.3 {
		t.Fatalf("readBack = %#v, want stored season fields", readBack)
	}
}

func TestUpsertSeasonEntryUsesSavedEntryIDForNewShow(t *testing.T) {
	past := time.Now().UTC().AddDate(0, 0, -2).Format(time.DateOnly)
	store := &storeAssignedEntryIDStore{
		MemoryStore:   NewMemoryStore(),
		knownEntryIDs: map[string]bool{},
	}
	service := NewService(store, &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:          202,
				MediaType:   "tv",
				Title:       "Northwind",
				ReleaseDate: new("2025-01-10"),
				Seasons:     []catalog.MediaSeason{{SeasonNumber: 1, AirDate: &past}},
			},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {
				{EpisodeNumber: 1, Title: "Pilot", AirDate: &past},
				{EpisodeNumber: 2, Title: "Finale", AirDate: &past},
			},
		},
	})

	response, err := service.UpsertSeasonEntry(context.Background(), "user-id", "tv", 202, 1, "main", SeasonEntryRequest{Status: new("completed")})
	if err != nil {
		t.Fatalf("UpsertSeasonEntry returned error: %v", err)
	}
	if response.Status == nil || *response.Status != "completed" || !response.IsCompleted {
		t.Fatalf("response = %#v, want completed season", response)
	}
}

func TestUpsertCompletedSeasonReturnsCompletionDatesAndNormalizesSpecials(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {ID: 202, MediaType: "tv", Title: "Northwind", ReleaseDate: new("2025-01-10")},
		},
	})

	startedAt := "2026-05-10T10:00:00Z"
	completedAt := "2026-05-02T10:00:00Z"
	response, err := service.UpsertSeasonEntry(context.Background(), "user-id", "tv", 202, 9, "specials", SeasonEntryRequest{
		Status:      new("completed"),
		StartedAt:   &startedAt,
		CompletedAt: &completedAt,
	})
	if err != nil {
		t.Fatalf("UpsertSeasonEntry returned error: %v", err)
	}
	if response.SeasonNumber != 0 {
		t.Fatalf("seasonNumber = %d, want specials normalized to 0", response.SeasonNumber)
	}
	if response.Status == nil || *response.Status != "completed" || !response.IsCompleted {
		t.Fatalf("response = %#v, want completed season", response)
	}
	if response.StartedAt == nil || *response.StartedAt != completedAt || response.CompletedAt == nil || *response.CompletedAt != completedAt {
		t.Fatalf("dates = started %#v completed %#v, want clamped to completedAt", response.StartedAt, response.CompletedAt)
	}
}

func TestUpsertSeasonEntryRejectsFutureCompletionAndRating(t *testing.T) {
	future := time.Now().UTC().AddDate(0, 0, 30).Format(time.DateOnly)
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:        202,
				MediaType: "tv",
				Title:     "Northwind",
				Seasons: []catalog.MediaSeason{
					{SeasonNumber: 1, AirDate: &future},
				},
			},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {
				{EpisodeNumber: 1, Title: "Future", AirDate: &future},
			},
		},
	})

	_, err := service.UpsertSeasonEntry(context.Background(), "user-id", "tv", 202, 1, "main", SeasonEntryRequest{Status: new("completed")})
	testutil.AssertHTTPError(t, err, 400, "Cannot complete this season until all episodes have aired")

	_, err = service.UpsertSeasonEntry(context.Background(), "user-id", "tv", 202, 1, "main", SeasonEntryRequest{Score: new(7.0)})
	testutil.AssertHTTPError(t, err, 400, "Cannot rate this season before it has premiered")
}

func TestCompletedSeasonsCascadeEndedShowToCompleted(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:        202,
				MediaType: "tv",
				Title:     "Northwind",
				Status:    new("Ended"),
				Seasons: []catalog.MediaSeason{
					{SeasonNumber: 1, EpisodeCount: 1},
					{SeasonNumber: 2, EpisodeCount: 1},
				},
			},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {{EpisodeNumber: 1, Title: "Pilot", AirDate: new("2026-04-01")}},
			"tv:202:2": {{EpisodeNumber: 1, Title: "Finale", AirDate: new("2026-04-08")}},
		},
	})
	if _, err := service.UpsertSeasonEntry(context.Background(), "user-id", "tv", 202, 1, "main", SeasonEntryRequest{Status: new("completed")}); err != nil {
		t.Fatalf("UpsertSeasonEntry season 1 returned error: %v", err)
	}
	if _, err := service.UpsertSeasonEntry(context.Background(), "user-id", "tv", 202, 2, "main", SeasonEntryRequest{Status: new("completed")}); err != nil {
		t.Fatalf("UpsertSeasonEntry season 2 returned error: %v", err)
	}

	item, err := service.GetItem(context.Background(), "user-id", "tv", 202, "main")
	if err != nil {
		t.Fatalf("GetItem returned error: %v", err)
	}
	if item.Status == nil || *item.Status != "completed" || item.CompletedAt == nil {
		t.Fatalf("item = %#v, want ended show completed after all seasons", item)
	}
}

func TestShowRewatchCountRequiresEveryNormalSeason(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:        202,
				MediaType: "tv",
				Title:     "Northwind",
				Status:    new("Ended"),
				Seasons: []catalog.MediaSeason{
					{SeasonNumber: 1, EpisodeCount: 1},
					{SeasonNumber: 2, EpisodeCount: 1},
				},
			},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {{EpisodeNumber: 1, Title: "Pilot", AirDate: new("2026-04-01")}},
			"tv:202:2": {{EpisodeNumber: 1, Title: "Finale", AirDate: new("2026-04-08")}},
		},
	})
	if _, err := service.UpsertSeasonEntry(context.Background(), "user-id", "tv", 202, 1, "main", SeasonEntryRequest{Status: new("completed")}); err != nil {
		t.Fatalf("UpsertSeasonEntry season 1 returned error: %v", err)
	}
	if _, err := service.UpsertSeasonEntry(context.Background(), "user-id", "tv", 202, 2, "main", SeasonEntryRequest{Status: new("completed")}); err != nil {
		t.Fatalf("UpsertSeasonEntry season 2 returned error: %v", err)
	}

	if _, err := service.StartSeasonRewatch(context.Background(), "user-id", "tv", 202, 1, "main"); err != nil {
		t.Fatalf("StartSeasonRewatch season 1 returned error: %v", err)
	}
	first, err := service.SetRewatchEpisodeWatched(context.Background(), "user-id", "tv", 202, 1, 1, "main", EpisodeProgressRequest{Watched: true})
	if err != nil {
		t.Fatalf("SetRewatchEpisodeWatched season 1 returned error: %v", err)
	}
	showRewatched := func(activity LibraryActivity) bool { return activity.ActivityType == "show_rewatched" }
	if first.SeasonRewatches != 1 || slices.ContainsFunc(store.LibraryActivities(), showRewatched) {
		t.Fatalf("first rewatch = %#v, want one season rewatch and no show rewatch activity", first)
	}

	if _, err := service.StartSeasonRewatch(context.Background(), "user-id", "tv", 202, 2, "main"); err != nil {
		t.Fatalf("StartSeasonRewatch season 2 returned error: %v", err)
	}
	second, err := service.SetRewatchEpisodeWatched(context.Background(), "user-id", "tv", 202, 2, 1, "main", EpisodeProgressRequest{Watched: true})
	if err != nil {
		t.Fatalf("SetRewatchEpisodeWatched season 2 returned error: %v", err)
	}
	if second.SeasonRewatches != 1 || !slices.ContainsFunc(store.LibraryActivities(), showRewatched) {
		t.Fatalf("second rewatch = %#v, want first full-show rewatch activity", second)
	}
	items, err := service.ListForUser(context.Background(), "user-id", "tv", "")
	if err != nil || len(items) != 1 || items[0].Rewatches != 2 || items[0].Seasons[0].Rewatches != 1 || items[0].Seasons[1].Rewatches != 1 {
		t.Fatalf("items = %#v err=%v, want one rewatch per season", items, err)
	}
	item, err := service.GetItem(context.Background(), "user-id", "tv", 202, "main")
	if err != nil || item.Rewatches != 2 {
		t.Fatalf("GetItem = %#v err=%v, want 2 rewatches", item, err)
	}
}

func TestPeekNextEpisodeFindsNextAiredEpisodeAndLastWatched(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:        202,
				MediaType: "tv",
				Title:     "Northwind",
				Seasons:   []catalog.MediaSeason{{SeasonNumber: 1, Name: "Season 1"}},
			},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {
				{EpisodeNumber: 1, Title: "Pilot", AirDate: new("2026-04-01")},
				{EpisodeNumber: 2, Title: "Second", AirDate: new("2026-04-08")},
			},
		},
	})
	if _, err := service.SetEpisodeWatched(context.Background(), "user-id", "tv", 202, 1, 1, "main", EpisodeProgressRequest{Watched: true}); err != nil {
		t.Fatalf("SetEpisodeWatched returned error: %v", err)
	}

	response, err := service.PeekNextEpisode(context.Background(), "user-id", "tv", 202, "main")
	if err != nil {
		t.Fatalf("PeekNextEpisode returned error: %v", err)
	}

	if !response.CanAdvance {
		t.Fatalf("CanAdvance = false, want true")
	}
	if response.NextEpisode == nil || response.NextEpisode.SeasonNumber != 1 || response.NextEpisode.EpisodeNumber != 2 {
		t.Fatalf("NextEpisode = %#v, want S1E2", response.NextEpisode)
	}
	if response.LastWatched == nil || response.LastWatched.SeasonNumber != 1 || response.LastWatched.EpisodeNumber != 1 {
		t.Fatalf("LastWatched = %#v, want S1E1", response.LastWatched)
	}
}

func TestPeekNextEpisodeReturnsContinuationSeason(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:        202,
				MediaType: "tv",
				Title:     "Northwind",
				Seasons: []catalog.MediaSeason{
					{SeasonNumber: 1, Name: "Season 1"},
					{SeasonNumber: 2, Name: "Season 2"},
				},
			},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {
				{EpisodeNumber: 1, Title: "Pilot", AirDate: new("2026-04-01")},
			},
			"tv:202:2": {
				{EpisodeNumber: 1, Title: "Return", AirDate: new("2026-04-08")},
			},
		},
	})
	if _, err := service.SetEpisodeWatched(context.Background(), "user-id", "tv", 202, 1, 1, "main", EpisodeProgressRequest{Watched: true}); err != nil {
		t.Fatalf("SetEpisodeWatched returned error: %v", err)
	}

	response, err := service.PeekNextEpisode(context.Background(), "user-id", "tv", 202, "main")
	if err != nil {
		t.Fatalf("PeekNextEpisode returned error: %v", err)
	}

	if response.NextEpisode == nil || response.NextEpisode.SeasonNumber != 2 || response.NextEpisode.EpisodeNumber != 1 {
		t.Fatalf("NextEpisode = %#v, want S2E1", response.NextEpisode)
	}
	if response.LastWatched == nil || response.LastWatched.SeasonNumber != 1 || response.LastWatched.EpisodeNumber != 1 {
		t.Fatalf("LastWatched = %#v, want S1E1", response.LastWatched)
	}
}

func TestMarkNextEpisodeMarksFirstAiredUnwatchedEpisode(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:        202,
				MediaType: "tv",
				Title:     "Northwind",
				Seasons:   []catalog.MediaSeason{{SeasonNumber: 1, Name: "Season 1"}},
			},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {
				{EpisodeNumber: 1, Title: "Pilot", AirDate: new("2026-04-01")},
				{EpisodeNumber: 2, Title: "Future", AirDate: new("2999-01-01")},
			},
		},
	})

	marked, ok, err := service.MarkNextEpisode(context.Background(), "user-id", "tv", 202, "main")
	if err != nil {
		t.Fatalf("MarkNextEpisode returned error: %v", err)
	}
	if !ok || marked.SeasonNumber != 1 || marked.EpisodeNumber != 1 || !marked.Watched {
		t.Fatalf("marked=%#v ok=%v, want watched S1E1", marked, ok)
	}

	progress, err := service.GetEpisodeProgress(context.Background(), "user-id", "tv", 202, 1, "main")
	if err != nil {
		t.Fatalf("GetEpisodeProgress returned error: %v", err)
	}
	if len(progress.Episodes) != 1 || progress.Episodes[0].EpisodeNumber != 1 || !progress.Episodes[0].Watched {
		t.Fatalf("progress = %#v, want watched S1E1", progress)
	}

	marked, ok, err = service.MarkNextEpisode(context.Background(), "user-id", "tv", 202, "main")
	if err != nil {
		t.Fatalf("second MarkNextEpisode returned error: %v", err)
	}
	if ok {
		t.Fatalf("second marked=%#v ok=true, want no aired unwatched episode", marked)
	}
}

func TestAiringSoonUsesUpcomingEpisodePointer(t *testing.T) {
	store := NewMemoryStore()
	media, err := store.SaveMedia(context.Background(), Media{
		ID:         "media-id",
		MediaType:  "tv",
		TMDBID:     202,
		Variant:    "main",
		Title:      "Northwind",
		PosterPath: new("/northwind.jpg"),
	})
	if err != nil {
		t.Fatalf("SaveMedia returned error: %v", err)
	}
	_, err = store.SaveEntry(context.Background(), Entry{
		UserID:  "user-id",
		MediaID: media.ID,
		Status:  "watching",
	})
	if err != nil {
		t.Fatalf("SaveEntry returned error: %v", err)
	}
	future := time.Now().UTC().AddDate(0, 0, 7).Format(time.DateOnly)
	service := NewService(store, &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:        202,
				MediaType: "tv",
				Title:     "Northwind",
				Seasons:   []catalog.MediaSeason{{SeasonNumber: 5}},
				NextEpisodeToAir: &catalog.NextEpisodeToAir{
					SeasonNumber:  5,
					EpisodeNumber: 5,
				},
			},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:5": {
				{EpisodeNumber: 4, Title: "King of Hell", AirDate: new(time.Now().UTC().Format(time.DateOnly))},
				{EpisodeNumber: 5, Title: "One-Shots", AirDate: new(future)},
			},
		},
	})

	if _, err := service.UpsertItem(context.Background(), "user-id", "tv", 202, "specials", UpsertItemRequest{Status: new("watching")}); err != nil {
		t.Fatalf("UpsertItem specials returned error: %v", err)
	}

	items, err := service.AiringSoon(context.Background(), "user-id")
	if err != nil {
		t.Fatalf("AiringSoon returned error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len(items) = %d, want 1", len(items))
	}
	item := items[0]
	if item.MediaType != "tv" || item.TMDBID != 202 || item.Title != "Northwind" || item.PosterPath == nil || *item.PosterPath != "/northwind.jpg" {
		t.Fatalf("item media = %#v, want Northwind TV response", item)
	}
	if item.SeasonNumber != 5 || item.EpisodeNumber != 5 || item.AirDate == nil || *item.AirDate != future {
		t.Fatalf("item episode = %#v, want S5E5 airing %s", item, future)
	}
}

func savePeekMovie(t *testing.T, store *MemoryStore, tmdbID int64, releaseDate *time.Time, status string) {
	t.Helper()
	media, err := store.SaveMedia(context.Background(), Media{
		MediaType:   "movie",
		TMDBID:      tmdbID,
		Variant:     "main",
		Title:       "Moved Up",
		ReleaseDate: releaseDate,
	})
	if err != nil {
		t.Fatalf("SaveMedia returned error: %v", err)
	}
	if _, err := store.SaveEntry(context.Background(), Entry{
		UserID:  "user-id",
		MediaID: media.ID,
		Status:  status,
	}); err != nil {
		t.Fatalf("SaveEntry returned error: %v", err)
	}
}

func TestPeekNextEpisodeRefreshesStaleOrMissingMovieReleaseDate(t *testing.T) {
	for name, storedReleaseDate := range map[string]*time.Time{
		"stale future release date": new(time.Now().UTC().AddDate(0, 2, 0)),
		"missing release date":      nil,
	} {
		t.Run(name, func(t *testing.T) {
			store := NewMemoryStore()
			savePeekMovie(t, store, 301, storedReleaseDate, "planning")
			service := NewService(store, &fakeCatalog{
				details: map[string]catalog.MediaDetail{
					"movie:301": {ID: 301, MediaType: "movie", Title: "Moved Up", ReleaseDate: new("2024-03-01")},
				},
			})

			response, err := service.PeekNextEpisode(context.Background(), "user-id", "movie", 301, "main")
			if err != nil {
				t.Fatalf("PeekNextEpisode returned error: %v", err)
			}
			if !response.CanAdvance {
				t.Fatalf("CanAdvance = false, want true after refreshing release date")
			}
			saved, _, err := store.FindMedia(context.Background(), "movie", 301, "main")
			if err != nil {
				t.Fatalf("FindMedia returned error: %v", err)
			}
			if saved.ReleaseDate == nil || saved.ReleaseDate.Format(time.DateOnly) != "2024-03-01" {
				t.Fatalf("stored ReleaseDate = %v, want 2024-03-01", saved.ReleaseDate)
			}
		})
	}
}

func TestPeekNextEpisodeTrustsPastMovieReleaseDateWithoutCatalogFetch(t *testing.T) {
	store := NewMemoryStore()
	past := time.Now().UTC().AddDate(0, 0, -1)
	savePeekMovie(t, store, 301, &past, "planning")
	catalogFake := &fakeCatalog{}
	service := NewService(store, catalogFake)

	response, err := service.PeekNextEpisode(context.Background(), "user-id", "movie", 301, "main")
	if err != nil {
		t.Fatalf("PeekNextEpisode returned error: %v", err)
	}
	if !response.CanAdvance {
		t.Fatalf("CanAdvance = false, want true for released movie")
	}
	if catalogFake.mediaDetailCalls != 0 {
		t.Fatalf("mediaDetailCalls = %d, want 0 for trusted past release date", catalogFake.mediaDetailCalls)
	}
}

func TestPeekNextEpisodeFallsBackToCachedReleaseDateWhenCatalogFails(t *testing.T) {
	store := NewMemoryStore()
	future := time.Now().UTC().AddDate(0, 2, 0)
	savePeekMovie(t, store, 301, &future, "planning")
	service := NewService(store, &fakeCatalog{detailErr: NewHTTPError(502, "tmdb unavailable")})

	response, err := service.PeekNextEpisode(context.Background(), "user-id", "movie", 301, "main")
	if err != nil {
		t.Fatalf("PeekNextEpisode returned error: %v", err)
	}
	if response.CanAdvance {
		t.Fatalf("CanAdvance = true, want false when catalog fails and cache says unreleased")
	}
}

func TestListFollowingStatusesForMediaFiltersAndOrders(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{})

	media, err := store.SaveMedia(context.Background(), Media{
		MediaType: "tv",
		TMDBID:    555,
		Variant:   "main",
		Title:     "Test Show",
	})
	if err != nil {
		t.Fatalf("SaveMedia() error = %v", err)
	}
	specialsMedia, err := store.SaveMedia(context.Background(), Media{
		MediaType: "tv",
		TMDBID:    555,
		Variant:   "specials",
		Title:     "Test Show: Specials",
	})
	if err != nil {
		t.Fatalf("SaveMedia(specials) error = %v", err)
	}

	avatar := "https://cdn.example.com/gadwall.webp"
	store.SetUser(MemoryUser{ID: "u-1", Username: "gadwall", AvatarURL: &avatar, Active: true})
	store.SetUser(MemoryUser{ID: "u-2", Username: "older", Active: true})
	store.SetUser(MemoryUser{ID: "u-3", Username: "private_user", Active: true, Visibility: "private"})
	store.SetUser(MemoryUser{ID: "u-4", Username: "banned_user", Active: true, Status: "banned"})
	store.SetUser(MemoryUser{ID: "u-5", Username: "unfollowed", Active: true})

	store.SetFollow("viewer", "u-1")
	store.SetFollow("viewer", "u-2")
	store.SetFollow("viewer", "u-3")
	store.SetFollow("viewer", "u-4")

	t1 := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	t2 := t1.Add(-time.Hour)
	score9 := 9.0
	for _, entry := range []Entry{
		{UserID: "u-1", MediaID: media.ID, Status: "watching", LastInteractedAt: t1},
		{UserID: "u-2", MediaID: media.ID, Status: "completed", Score: &score9, LastInteractedAt: t2},
		{UserID: "u-3", MediaID: media.ID, Status: "planning", LastInteractedAt: t1.Add(time.Minute)},
		{UserID: "u-4", MediaID: media.ID, Status: "watching", LastInteractedAt: t1.Add(time.Minute)},
		{UserID: "u-5", MediaID: media.ID, Status: "watching", LastInteractedAt: t1.Add(time.Minute)},
		{UserID: "u-2", MediaID: specialsMedia.ID, Status: "paused", LastInteractedAt: t1},
	} {
		if _, err := store.SaveEntry(context.Background(), entry); err != nil {
			t.Fatalf("SaveEntry() error = %v", err)
		}
	}

	items, err := service.ListFollowingStatusesForMedia(context.Background(), "viewer", "tv", 555, "main")
	if err != nil {
		t.Fatalf("ListFollowingStatusesForMedia() error = %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("len(items) = %d, want 2: %+v", len(items), items)
	}
	if items[0].Username != "gadwall" || items[0].Status != "watching" || items[0].AvatarURL == nil || *items[0].AvatarURL != avatar || items[0].Score != nil {
		t.Fatalf("items[0] = %+v, want gadwall watching with avatar and nil score", items[0])
	}
	if items[1].Username != "older" || items[1].Status != "completed" || items[1].Score == nil || *items[1].Score != 9.0 {
		t.Fatalf("items[1] = %+v, want older completed with score 9.0", items[1])
	}

	specialsItems, err := service.ListFollowingStatusesForMedia(context.Background(), "viewer", "tv", 555, "specials")
	if err != nil {
		t.Fatalf("ListFollowingStatusesForMedia(specials) error = %v", err)
	}
	if len(specialsItems) != 1 || specialsItems[0].Username != "older" || specialsItems[0].Status != "paused" {
		t.Fatalf("specialsItems = %+v, want older paused", specialsItems)
	}

	if _, err := service.ListFollowingStatusesForMedia(context.Background(), "viewer", "book", 555, "main"); err == nil {
		t.Fatalf("expected error for invalid mediaType")
	}
}

type fakeCatalog struct {
	details          map[string]catalog.MediaDetail
	specials         map[int]catalog.MediaDetail
	episodes         map[string][]catalog.SeasonEpisode
	detailErr        error
	mediaDetailCalls int
	callsMutex       sync.Mutex
	imdbMatches      map[string]catalog.ExternalMatch
	imdbErr          error
	titleMatches     map[string]int
}

func (f *fakeCatalog) FindByIMDbID(_ context.Context, imdbID string) (catalog.ExternalMatch, bool, error) {
	match, ok := f.imdbMatches[imdbID]
	return match, ok, f.imdbErr
}

func (f *fakeCatalog) MatchTitle(_ context.Context, _ string, title string, _ *int) (int, bool, error) {
	tmdbID, ok := f.titleMatches[title]
	return tmdbID, ok, nil
}

type storeAssignedRewatchIDStore struct {
	*MemoryStore
	knownRewatchPassIDs map[string]bool
}

type storeAssignedEntryIDStore struct {
	*MemoryStore
	knownEntryIDs map[string]bool
	nextEntryID   int
}

func (s *storeAssignedEntryIDStore) SaveEntry(ctx context.Context, entry Entry) (Entry, error) {
	if entry.ID == "" || !s.knownEntryIDs[entry.ID] {
		s.nextEntryID++
		entry.ID = "saved-entry-" + strconv.Itoa(s.nextEntryID)
	}
	saved, err := s.MemoryStore.SaveEntry(ctx, entry)
	if err == nil {
		s.knownEntryIDs[saved.ID] = true
	}
	return saved, err
}

func (s *storeAssignedEntryIDStore) SaveSeasonProgress(ctx context.Context, progress SeasonProgress) (SeasonProgress, error) {
	if !s.knownEntryIDs[progress.LibraryEntryID] {
		return SeasonProgress{}, NewHTTPError(500, "season progress must reference saved entry id")
	}
	return s.MemoryStore.SaveSeasonProgress(ctx, progress)
}

func (s *storeAssignedEntryIDStore) FindSeasonProgress(ctx context.Context, libraryEntryID string, seasonNumber int) (SeasonProgress, bool, error) {
	if !s.knownEntryIDs[libraryEntryID] {
		return SeasonProgress{}, false, NewHTTPError(500, "season progress lookup must use saved entry id")
	}
	return s.MemoryStore.FindSeasonProgress(ctx, libraryEntryID, seasonNumber)
}

func (s *storeAssignedRewatchIDStore) SaveRewatchPass(ctx context.Context, pass RewatchPass) (RewatchPass, error) {
	if pass.ID != "" && !s.knownRewatchPassIDs[pass.ID] {
		return RewatchPass{}, NewHTTPError(500, "new rewatch passes must let the store assign an id")
	}
	saved, err := s.MemoryStore.SaveRewatchPass(ctx, pass)
	if err == nil {
		s.knownRewatchPassIDs[saved.ID] = true
	}
	return saved, err
}

func (f *fakeCatalog) MediaMetadata(_ context.Context, mediaType string, tmdbID int) (catalog.MediaDetail, error) {
	f.callsMutex.Lock()
	f.mediaDetailCalls++
	f.callsMutex.Unlock()
	if f.detailErr != nil {
		return catalog.MediaDetail{}, f.detailErr
	}
	if detail, ok := f.details[mediaType+":"+strconv.Itoa(tmdbID)]; ok {
		return detail, nil
	}
	return catalog.MediaDetail{
		ID:          tmdbID,
		MediaType:   mediaType,
		Title:       "Untitled",
		ReleaseDate: new(time.Now().AddDate(-1, 0, 0).Format(time.DateOnly)),
	}, nil
}

func (f *fakeCatalog) SpecialsDetail(_ context.Context, tmdbID int) (catalog.MediaDetail, error) {
	if detail, ok := f.specials[tmdbID]; ok {
		return detail, nil
	}
	return catalog.MediaDetail{
		ID:           tmdbID,
		MediaType:    "tv",
		Title:        "Untitled: Specials",
		MediaVariant: "specials",
	}, nil
}

func (f *fakeCatalog) SeasonEpisodes(_ context.Context, mediaType string, tmdbID int, seasonNumber int) ([]catalog.SeasonEpisode, error) {
	return f.episodes[mediaType+":"+strconv.Itoa(tmdbID)+":"+strconv.Itoa(seasonNumber)], nil
}
