package library

import (
	"context"
	"errors"
	"testing"
	"time"

	"quacktrack/backend/internal/catalog"
)

func importByID(mediaType string, tmdbID int64, status string) ImportItem {
	return ImportItem{MediaType: &mediaType, TMDBID: &tmdbID, Status: status}
}

func runImport(t *testing.T, service *Service, userID string, items ...ImportItem) []ImportResult {
	t.Helper()
	response, err := service.ImportBatch(context.Background(), userID, ImportRequest{Items: items})
	if err != nil {
		t.Fatalf("ImportBatch() error = %v", err)
	}
	if len(response.Results) != len(items) {
		t.Fatalf("results = %d, want %d", len(response.Results), len(items))
	}
	return response.Results
}

func importedEntry(t *testing.T, store *MemoryStore, userID string, mediaType string, tmdbID int64) Entry {
	t.Helper()
	media, ok, err := store.FindMedia(context.Background(), mediaType, tmdbID, "main")
	if err != nil || !ok {
		t.Fatalf("FindMedia() = %v, %v, want the imported media", ok, err)
	}
	entry, ok, err := store.FindEntry(context.Background(), userID, media.ID)
	if err != nil || !ok {
		t.Fatalf("FindEntry() = %v, %v, want an entry", ok, err)
	}
	return entry
}

func TestImportAddsMovieWithRatingAndDate(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{})
	item := importByID("movie", 550, "completed")
	score := 8.5
	item.Score = &score
	item.WatchedAt = new("2021-03-04")

	results := runImport(t, service, "user-1", item)

	if results[0].Outcome != ImportOutcomeImported {
		t.Fatalf("outcome = %q, want imported", results[0].Outcome)
	}
	entry := importedEntry(t, store, "user-1", "movie", 550)
	if entry.Status != "completed" || entry.Score == nil || *entry.Score != 8.5 {
		t.Fatalf("entry = %+v, want completed with score 8.5", entry)
	}
	want := time.Date(2021, 3, 4, 0, 0, 0, 0, time.UTC)
	if entry.CompletedAt == nil || !entry.CompletedAt.Equal(want) {
		t.Fatalf("CompletedAt = %v, want %v", entry.CompletedAt, want)
	}
}

func TestImportDoesNotPostToFeeds(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{})

	runImport(t, service, "user-1", importByID("movie", 550, "completed"), importByID("movie", 551, "planning"))

	if got := len(store.activities); got != 0 {
		t.Fatalf("activities = %d, want none", got)
	}
}

func TestImportNeverChangesExistingEntries(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{})
	score := 9.0
	if _, err := service.UpsertItem(context.Background(), "user-1", "movie", 550, "main", UpsertItemRequest{Status: new("completed"), Score: &score}); err != nil {
		t.Fatalf("UpsertItem() error = %v", err)
	}
	item := importByID("movie", 550, "planning")
	lower := 2.0
	item.Score = &lower

	results := runImport(t, service, "user-1", item)

	if results[0].Outcome != ImportOutcomeExists {
		t.Fatalf("outcome = %q, want exists", results[0].Outcome)
	}
	entry := importedEntry(t, store, "user-1", "movie", 550)
	if entry.Status != "completed" || *entry.Score != 9.0 {
		t.Fatalf("entry = %+v, want the original status and score", entry)
	}
}

func TestImportingTheSameFileTwiceChangesNothing(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{})
	item := importByID("movie", 550, "completed")

	runImport(t, service, "user-1", item)
	first := importedEntry(t, store, "user-1", "movie", 550)
	results := runImport(t, service, "user-1", item)

	if results[0].Outcome != ImportOutcomeExists {
		t.Fatalf("outcome = %q, want exists", results[0].Outcome)
	}
	if second := importedEntry(t, store, "user-1", "movie", 550); second.ID != first.ID {
		t.Fatalf("entry ID changed from %s to %s", first.ID, second.ID)
	}
}

func TestImportResolvesIMDbIDs(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{imdbMatches: map[string]catalog.ExternalMatch{
		"tt0137523": {MediaType: "movie", TMDBID: 550},
	}})

	results := runImport(t, service, "user-1", ImportItem{IMDbID: new("tt0137523"), Status: "completed"})

	if results[0].Outcome != ImportOutcomeImported || *results[0].TMDBID != 550 || *results[0].MediaType != "movie" {
		t.Fatalf("result = %+v, want movie 550 imported", results[0])
	}
}

func TestImportResolvesTitles(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{titleMatches: map[string]int{"Fight Club": 550}})
	mediaType := "movie"
	year := 1999

	results := runImport(t, service, "user-1", ImportItem{MediaType: &mediaType, Title: new("Fight Club"), Year: &year, Status: "completed"})

	if results[0].Outcome != ImportOutcomeImported || *results[0].TMDBID != 550 {
		t.Fatalf("result = %+v, want 550 imported", results[0])
	}
}

func TestImportReportsTitlesItCannotMatch(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{})
	mediaType := "movie"
	title := "A Film Nobody Has Heard Of"

	results := runImport(t, service, "user-1",
		ImportItem{MediaType: &mediaType, Title: &title, Status: "completed"},
		ImportItem{IMDbID: new("tt0000000"), Title: &title, Status: "completed"},
		ImportItem{Status: "completed"},
	)

	for index, result := range results {
		if result.Outcome != ImportOutcomeUnmatched {
			t.Fatalf("results[%d].Outcome = %q, want unmatched", index, result.Outcome)
		}
	}
	if results[0].Title == nil || *results[0].Title != title {
		t.Fatalf("Title = %v, want the original title for the report", results[0].Title)
	}
}

func TestImportKeepsGoingAfterOneFailure(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{imdbErr: errors.New("tmdb unavailable")})

	results := runImport(t, service, "user-1",
		ImportItem{IMDbID: new("tt0137523"), Status: "completed"},
		importByID("movie", 551, "completed"),
	)

	if results[0].Outcome != ImportOutcomeFailed || results[1].Outcome != ImportOutcomeImported {
		t.Fatalf("outcomes = %q, %q, want failed then imported", results[0].Outcome, results[1].Outcome)
	}
}

func TestImportStatusRules(t *testing.T) {
	future := time.Now().AddDate(1, 0, 0).Format(time.DateOnly)
	cases := []struct {
		name      string
		mediaType string
		status    string
		catalog   *fakeCatalog
		want      string
	}{
		{"watched movie", "movie", "completed", &fakeCatalog{}, "completed"},
		{"watchlisted movie", "movie", "planning", &fakeCatalog{}, "planning"},
		{"movies can't be in progress", "movie", "watching", &fakeCatalog{}, "completed"},
		{"a rating doesn't prove a show was finished", "tv", "completed", &fakeCatalog{}, "watching"},
		{"unreleased titles stay planned", "movie", "completed", &fakeCatalog{details: map[string]catalog.MediaDetail{
			"movie:900": {ID: 900, MediaType: "movie", Title: "Soon", ReleaseDate: &future},
		}}, "planning"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := NewMemoryStore()
			service := NewService(store, tc.catalog)

			runImport(t, service, "user-1", importByID(tc.mediaType, 900, tc.status))

			if got := importedEntry(t, store, "user-1", tc.mediaType, 900).Status; got != tc.want {
				t.Fatalf("status = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestImportDropsInvalidScoresAndFutureDates(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{})
	item := importByID("movie", 550, "completed")
	score := 11.0
	item.Score = &score
	item.WatchedAt = new(time.Now().AddDate(1, 0, 0).Format(time.DateOnly))

	before := time.Now().UTC()
	runImport(t, service, "user-1", item)

	entry := importedEntry(t, store, "user-1", "movie", 550)
	if entry.Score != nil {
		t.Fatalf("Score = %v, want none", *entry.Score)
	}
	if entry.CompletedAt == nil || entry.CompletedAt.Before(before) || entry.CompletedAt.After(time.Now().UTC()) {
		t.Fatalf("CompletedAt = %v, want the import time", entry.CompletedAt)
	}
}

func TestImportRecordsEpisodesWithoutCompletingAnUnfinishedShow(t *testing.T) {
	store := NewMemoryStore()
	ended := "Ended"
	service := NewService(store, &fakeCatalog{details: map[string]catalog.MediaDetail{
		"tv:100": {ID: 100, MediaType: "tv", Title: "Duck Show", Status: &ended, Seasons: []catalog.MediaSeason{
			{SeasonNumber: 1, EpisodeCount: 2},
			{SeasonNumber: 2, EpisodeCount: 2},
		}},
	}})
	item := importByID("tv", 100, "watching")
	item.Episodes = []ImportEpisode{{Season: 1, Episode: 1}, {Season: 1, Episode: 2}, {Season: 2, Episode: 1}}

	runImport(t, service, "user-1", item)

	entry := importedEntry(t, store, "user-1", "tv", 100)
	if entry.Status != "watching" {
		t.Fatalf("status = %q, want watching", entry.Status)
	}
	first, _, _ := store.FindSeasonProgress(context.Background(), entry.ID, 1)
	second, _, _ := store.FindSeasonProgress(context.Background(), entry.ID, 2)
	if !first.Completed || first.WatchedEpisodeCount != 2 {
		t.Fatalf("season 1 = %+v, want complete", first)
	}
	if second.Completed || second.WatchedEpisodeCount != 1 {
		t.Fatalf("season 2 = %+v, want in progress", second)
	}
	if got := len(store.activities); got != 0 {
		t.Fatalf("activities = %d, want none", got)
	}
}

func TestImportCompletesAnEndedShowOnlyWhenFullyWatched(t *testing.T) {
	store := NewMemoryStore()
	ended := "Ended"
	running := "Returning Series"
	seasons := []catalog.MediaSeason{{SeasonNumber: 0, EpisodeCount: 5}, {SeasonNumber: 1, EpisodeCount: 2}}
	service := NewService(store, &fakeCatalog{details: map[string]catalog.MediaDetail{
		"tv:100": {ID: 100, MediaType: "tv", Title: "Finished", Status: &ended, Seasons: seasons},
		"tv:101": {ID: 101, MediaType: "tv", Title: "Still Running", Status: &running, Seasons: seasons},
	}})
	finished := importByID("tv", 100, "watching")
	finished.Episodes = []ImportEpisode{{Season: 1, Episode: 1}, {Season: 1, Episode: 2}}
	finished.WatchedAt = new("2021-05-05")
	caughtUp := importByID("tv", 101, "watching")
	caughtUp.Episodes = finished.Episodes

	runImport(t, service, "user-1", finished, caughtUp)

	finishedEntry := importedEntry(t, store, "user-1", "tv", 100)
	if finishedEntry.Status != "completed" {
		t.Fatalf("ended show status = %q, want completed", finishedEntry.Status)
	}
	if want := time.Date(2021, 5, 5, 0, 0, 0, 0, time.UTC); finishedEntry.CompletedAt == nil || !finishedEntry.CompletedAt.Equal(want) {
		t.Fatalf("CompletedAt = %v, want the imported date %v", finishedEntry.CompletedAt, want)
	}
	season, _, _ := store.FindSeasonProgress(context.Background(), finishedEntry.ID, 1)
	for _, date := range []*time.Time{effectiveSeasonStartedAt(season), effectiveSeasonCompletedAt(season)} {
		if date == nil || !date.Equal(*finishedEntry.CompletedAt) {
			t.Fatalf("season = %+v, want started and completed on the imported date", season)
		}
	}
	if got := importedEntry(t, store, "user-1", "tv", 101).Status; got != "watching" {
		t.Fatalf("running show status = %q, want watching", got)
	}
}

func TestImportAddsEpisodesToAnExistingShowWithoutOtherChanges(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{})
	if _, err := service.UpsertItem(context.Background(), "user-1", "tv", 100, "main", UpsertItemRequest{Status: new("paused")}); err != nil {
		t.Fatalf("UpsertItem() error = %v", err)
	}
	item := importByID("tv", 100, "watching")
	item.Episodes = []ImportEpisode{{Season: 1, Episode: 1}}

	results := runImport(t, service, "user-1", item)

	if results[0].Outcome != ImportOutcomeExists {
		t.Fatalf("outcome = %q, want exists", results[0].Outcome)
	}
	entry := importedEntry(t, store, "user-1", "tv", 100)
	if entry.Status != "paused" {
		t.Fatalf("status = %q, want paused", entry.Status)
	}
	enriched, _ := store.BatchEnrichEntries(context.Background(), []string{entry.ID}, nil)
	if count := enriched.WatchedCountsByEntry[entry.ID]; count != 1 {
		t.Fatalf("watched episodes = %d, want 1", count)
	}
}

func TestImportCompletesAnExistingShowOnlyWhenWatching(t *testing.T) {
	for status, want := range map[string]string{"watching": "completed", "paused": "paused", "dropped": "dropped", "planning": "planning"} {
		t.Run(status, func(t *testing.T) {
			store := NewMemoryStore()
			service := NewService(store, &fakeCatalog{details: map[string]catalog.MediaDetail{
				"tv:100": {ID: 100, MediaType: "tv", Title: "Finished", Status: new("Ended"), Seasons: []catalog.MediaSeason{{SeasonNumber: 1, EpisodeCount: 1}}},
			}})
			if _, err := service.UpsertItem(context.Background(), "user-1", "tv", 100, "main", UpsertItemRequest{Status: &status}); err != nil {
				t.Fatalf("UpsertItem() error = %v", err)
			}
			item := importByID("tv", 100, "watching")
			item.Episodes = []ImportEpisode{{Season: 1, Episode: 1}}
			item.WatchedAt = new("2021-05-05")

			runImport(t, service, "user-1", item)

			entry := importedEntry(t, store, "user-1", "tv", 100)
			if entry.Status != want {
				t.Fatalf("status = %q, want %q", entry.Status, want)
			}
			if want == "completed" && entry.CompletedAt.Format(time.DateOnly) != "2021-05-05" {
				t.Fatalf("CompletedAt = %v, want the imported date", entry.CompletedAt)
			}
		})
	}
}

func TestImportIgnoresSpecialsEpisodes(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{})
	item := importByID("tv", 100, "watching")
	item.Episodes = []ImportEpisode{{Season: 0, Episode: 1}}

	runImport(t, service, "user-1", item)

	entry := importedEntry(t, store, "user-1", "tv", 100)
	enriched, _ := store.BatchEnrichEntries(context.Background(), []string{entry.ID}, nil)
	if count := enriched.WatchedCountsByEntry[entry.ID]; count != 0 {
		t.Fatalf("watched episodes = %d, want 0", count)
	}
}

func TestImportRejectsOversizedBatches(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{})
	tooMany := make([]ImportItem, maxImportBatchItems+1)
	tooManyEpisodes := importByID("tv", 100, "watching")
	tooManyEpisodes.Episodes = make([]ImportEpisode, maxImportBatchEpisodes+1)

	for name, items := range map[string][]ImportItem{"empty": {}, "too many items": tooMany, "too many episodes": {tooManyEpisodes}} {
		t.Run(name, func(t *testing.T) {
			if _, err := service.ImportBatch(context.Background(), "user-1", ImportRequest{Items: items}); err == nil {
				t.Fatal("ImportBatch() error = nil, want a rejection")
			}
		})
	}
}

func TestImportStopsWhenTheRequestIsCanceled(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := service.ImportBatch(ctx, "user-1", ImportRequest{Items: []ImportItem{importByID("movie", 550, "completed")}})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ImportBatch() error = %v, want context.Canceled", err)
	}
}

func TestUpcomingEpisodesListsFutureDatedEpisodesForEachShow(t *testing.T) {
	store := NewMemoryStore()
	past := time.Now().AddDate(0, 0, -7).Format(time.DateOnly)
	nextWeek := time.Now().AddDate(0, 0, 7).Format(time.DateOnly)
	twoWeeks := time.Now().AddDate(0, 0, 14).Format(time.DateOnly)
	service := NewService(store, &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:100": {ID: 100, MediaType: "tv", Title: "Duck Show", Seasons: []catalog.MediaSeason{{SeasonNumber: 1, EpisodeCount: 3}}},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:100:1": {
				{EpisodeNumber: 1, AirDate: &past},
				{EpisodeNumber: 2, AirDate: &nextWeek},
				{EpisodeNumber: 3, AirDate: &twoWeeks},
			},
		},
	})
	if _, err := service.UpsertItem(context.Background(), "user-1", "tv", 100, "main", UpsertItemRequest{Status: new("watching")}); err != nil {
		t.Fatalf("UpsertItem() error = %v", err)
	}

	upcoming, err := service.UpcomingEpisodes(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("UpcomingEpisodes() error = %v", err)
	}
	if len(upcoming) != 2 || upcoming[0].EpisodeNumber != 2 || upcoming[1].EpisodeNumber != 3 {
		t.Fatalf("upcoming = %+v, want episodes 2 and 3", upcoming)
	}

	airing, err := service.AiringSoon(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("AiringSoon() error = %v", err)
	}
	if len(airing) != 1 || airing[0].EpisodeNumber != 2 {
		t.Fatalf("airing = %+v, want only the next episode", airing)
	}
}
