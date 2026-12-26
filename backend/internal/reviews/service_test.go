package reviews

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/testutil"
)

func TestUpsertListGetAndVoteReview(t *testing.T) {
	store := NewMemoryStore()
	store.SaveUser(User{ID: "author-id", Username: "author", Role: "user", IsCritic: true, IsActive: true})
	store.SaveUser(User{ID: "voter-id", Username: "voter", Role: "user", IsActive: true})
	service := NewService(store, &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"movie:101": {
				ID:          101,
				MediaType:   "movie",
				Title:       "The Quiet Hour",
				ReleaseDate: new("2024-03-01"),
				PosterPath:  new("/poster.jpg"),
			},
		},
	})

	created, err := service.UpsertReview(context.Background(), "author-id", "movie", 101, "main", "media", nil, nil, CreateReviewRequest{
		Body:      "  Great pacing.  ",
		Sentiment: new("good"),
	})
	if err != nil {
		t.Fatalf("UpsertReview returned error: %v", err)
	}
	if created.ID == "" || created.Body != "Great pacing." || created.Sentiment == nil || *created.Sentiment != "good" || !created.OwnedByViewer {
		t.Fatalf("created = %#v, want trimmed owned good review", created)
	}
	if created.Author.Username != "author" || !created.Author.IsCritic || created.Media.Title != "The Quiet Hour" {
		t.Fatalf("created author/media = %#v/%#v, want mapped author and media", created.Author, created.Media)
	}
	if got := store.ReviewActivities(); len(got) != 1 || got[0].ReviewID != created.ID || got[0].ActivityType != "review_published" || got[0].Metadata != `{"scope":"media"}` {
		t.Fatalf("review activities after create = %#v", got)
	}

	updated, err := service.UpsertReview(context.Background(), "author-id", "movie", 101, "main", "media", nil, nil, CreateReviewRequest{
		Body:      "Updated take",
		Sentiment: new("meh"),
	})
	if err != nil {
		t.Fatalf("second UpsertReview returned error: %v", err)
	}
	if updated.ID != created.ID || updated.Body != "Updated take" || updated.Sentiment == nil || *updated.Sentiment != "meh" {
		t.Fatalf("updated = %#v, want same review updated", updated)
	}
	if got := store.ReviewActivities(); len(got) != 1 {
		t.Fatalf("review activities after update = %#v, want no duplicate", got)
	}

	page, err := service.ListReviews(context.Background(), nil, "movie", 101, "main", "media", nil, nil, "top", 0, 20)
	if err != nil {
		t.Fatalf("ListReviews returned error: %v", err)
	}
	if page.TotalElements != 1 || len(page.Content) != 1 || page.Content[0].OwnedByViewer {
		t.Fatalf("page = %#v, want one public review not owned by anonymous viewer", page)
	}

	selfVote, err := service.VoteReview(context.Background(), "author-id", created.ID, "upvote")
	if err == nil || selfVote.ID != "" {
		t.Fatalf("self vote response=%#v err=%v, want error", selfVote, err)
	}

	voted, err := service.VoteReview(context.Background(), "voter-id", created.ID, "upvote")
	if err != nil {
		t.Fatalf("VoteReview returned error: %v", err)
	}
	if voted.UpvoteCount != 1 || voted.DownvoteCount != 0 || voted.ViewerVote == nil || *voted.ViewerVote != "upvote" || voted.OwnedByViewer {
		t.Fatalf("voted = %#v, want voter upvote state", voted)
	}

	read, err := service.GetReview(context.Background(), new("voter-id"), created.ID)
	if err != nil {
		t.Fatalf("GetReview returned error: %v", err)
	}
	if read.ID != created.ID || read.ViewerVote == nil || *read.ViewerVote != "upvote" {
		t.Fatalf("read = %#v, want review with viewer vote", read)
	}

	if err := service.ClearVote(context.Background(), "voter-id", created.ID); err != nil {
		t.Fatalf("ClearVote returned error: %v", err)
	}
	cleared, err := service.GetReview(context.Background(), new("voter-id"), created.ID)
	if err != nil {
		t.Fatalf("GetReview after ClearVote returned error: %v", err)
	}
	if cleared.UpvoteCount != 0 || cleared.ViewerVote != nil {
		t.Fatalf("cleared = %#v, want no vote", cleared)
	}
}

func TestReviewLengthIsCountedInCharacters(t *testing.T) {
	if _, err := normalizeBody(strings.Repeat("ب", 5000)); err != nil {
		t.Fatalf("normalizeBody() with 5000 characters error = %v", err)
	}
	_, err := normalizeBody(strings.Repeat("ب", 5001))
	testutil.AssertHTTPError(t, err, 400, "body must be 5000 characters or fewer")
}

func TestReviewTargetsAndUserReviewListing(t *testing.T) {
	store := NewMemoryStore()
	store.SaveUser(User{ID: "author-id", Username: "author", Role: "user", IsActive: true})
	service := NewService(store, &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"tv:202": {
				ID:          202,
				MediaType:   "tv",
				Title:       "Northwind",
				ReleaseDate: new("2025-01-10"),
				Seasons:     []catalog.MediaSeason{{SeasonNumber: 1, Name: "Season 1", AirDate: new("2025-01-10")}},
			},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {{EpisodeNumber: 2, Title: "Second", AirDate: new("2025-01-17")}},
		},
	})

	_, err := service.UpsertReview(context.Background(), "author-id", "movie", 101, "main", "season", new(1), nil, CreateReviewRequest{Body: "Nope"})
	testutil.AssertHTTPError(t, err, 400, "Season and episode reviews are TV-only")

	season, err := service.UpsertReview(context.Background(), "author-id", "tv", 202, "main", "season", new(1), nil, CreateReviewRequest{
		Body:      "Strong season.",
		Sentiment: new("good"),
	})
	if err != nil {
		t.Fatalf("season UpsertReview returned error: %v", err)
	}
	if season.TargetType != "season" || season.SeasonNumber == nil || *season.SeasonNumber != 1 || season.EpisodeNumber != nil {
		t.Fatalf("season = %#v, want season target", season)
	}

	episode, err := service.UpsertReview(context.Background(), "author-id", "tv", 202, "main", "episode", new(1), new(2), CreateReviewRequest{Body: "Good episode."})
	if err != nil {
		t.Fatalf("episode UpsertReview returned error: %v", err)
	}
	if episode.TargetType != "episode" || episode.EpisodeNumber == nil || *episode.EpisodeNumber != 2 {
		t.Fatalf("episode = %#v, want episode target", episode)
	}

	for userID, want := range map[string]int{"author-id": 1, "reader-id": 0} {
		own, err := service.ListOwnReview(context.Background(), userID, "tv", 202, "main", "season", new(1), nil)
		if err != nil || len(own.Content) != want || own.TotalElements != int64(want) {
			t.Fatalf("own review for %s = %#v err=%v, want %d", userID, own, err, want)
		}
		if want == 1 && (own.Content[0].ID != season.ID || !own.Content[0].OwnedByViewer) {
			t.Fatalf("own review = %#v, want %s owned by viewer", own.Content[0], season.ID)
		}
	}

	page, err := service.ListUserReviews(context.Background(), nil, "author", 0, 20)
	if err != nil {
		t.Fatalf("ListUserReviews returned error: %v", err)
	}
	if page.TotalElements != 2 || len(page.Content) != 2 {
		t.Fatalf("page = %#v, want two author reviews", page)
	}
}

func TestListReviewsRanksAndPagesActiveAuthors(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	service := NewService(store, &fakeCatalog{})
	ids := map[string]string{}
	for i, name := range []string{"first", "second", "third", "inactive"} {
		store.SaveUser(User{ID: name, Username: name, IsActive: true})
		review, err := service.UpsertReview(ctx, name, "movie", 101, "main", "media", nil, nil, CreateReviewRequest{Body: name})
		if err != nil {
			t.Fatalf("UpsertReview returned error: %v", err)
		}
		ids[name] = review.ID
		stored := store.reviews[review.ID]
		stored.UpdatedAt = stored.UpdatedAt.Add(time.Duration(i) * time.Minute)
		store.reviews[review.ID] = stored
	}
	store.SaveUser(User{ID: "inactive", Username: "inactive"})
	if _, err := service.VoteReview(ctx, "second", ids["first"], "upvote"); err != nil {
		t.Fatalf("VoteReview returned error: %v", err)
	}

	for page, want := range [][]string{{"first", "third"}, {"second"}} {
		got, err := service.ListReviews(ctx, nil, "movie", 101, "main", "media", nil, nil, "top", page, 2)
		if err != nil {
			t.Fatalf("ListReviews returned error: %v", err)
		}
		if got.TotalElements != 3 || got.TotalPages != 2 || got.Last != (page == 1) || len(got.Content) != len(want) {
			t.Fatalf("page %d = %#v, want %v", page, got, want)
		}
		for i, body := range want {
			if got.Content[i].Body != body {
				t.Fatalf("page %d item %d = %q, want %q", page, i, got.Content[i].Body, body)
			}
		}
	}
}

func TestListReviewsEmptyPageReturnsEmptyContentSlice(t *testing.T) {
	service := NewService(NewMemoryStore(), &fakeCatalog{})

	page, err := service.ListReviews(context.Background(), nil, "movie", 404, "main", "media", nil, nil, "top", 0, 20)
	if err != nil {
		t.Fatalf("ListReviews returned error: %v", err)
	}
	if page.TotalElements != 0 || page.TotalPages != 0 || !page.Last {
		t.Fatalf("page metadata = %#v, want empty last page", page)
	}
	if page.Content == nil {
		t.Fatalf("Content is nil, want empty slice so JSON encodes as []")
	}
	if len(page.Content) != 0 {
		t.Fatalf("len(Content) = %d, want 0", len(page.Content))
	}
}

func TestUpsertReviewSavesNoSpecialsItCannotDescribe(t *testing.T) {
	store := NewMemoryStore()
	store.SaveUser(User{ID: "author-id", Username: "author", IsActive: true})

	_, err := NewService(store, &fakeCatalog{}).UpsertReview(context.Background(), "author-id", "movie", 101, "specials", "media", nil, nil, CreateReviewRequest{Body: "Nope"})
	testutil.AssertHTTPError(t, err, 400, "Specials are TV-only")
	if len(store.media) != 0 {
		t.Fatalf("media = %#v, want none for a movie special", store.media)
	}

	lookupErr := errors.New("tmdb unavailable")
	service := NewService(store, &fakeCatalog{
		episodes:    map[string][]catalog.SeasonEpisode{"tv:202:0": {{EpisodeNumber: 1}}},
		specialsErr: lookupErr,
	})
	_, err = service.UpsertReview(context.Background(), "author-id", "tv", 202, "specials", "episode", new(0), new(1), CreateReviewRequest{Body: "Nope"})
	if _, saved := store.media[mediaKey("tv", 202, "specials")]; !errors.Is(err, lookupErr) || saved {
		t.Fatalf("err = %v saved = %v, want the lookup error and no specials row", err, saved)
	}
}

type fakeCatalog struct {
	specialsErr error
	details     map[string]catalog.MediaDetail
	episodes    map[string][]catalog.SeasonEpisode
}

func (f *fakeCatalog) MediaMetadata(_ context.Context, mediaType string, tmdbID int) (catalog.MediaDetail, error) {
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
	return catalog.MediaDetail{ID: tmdbID, MediaType: "tv", Title: "Untitled: Specials", ReleaseDate: new(time.Now().AddDate(-1, 0, 0).Format(time.DateOnly)), MediaVariant: "specials"}, f.specialsErr
}

func (f *fakeCatalog) SeasonEpisodes(_ context.Context, mediaType string, tmdbID int, seasonNumber int) ([]catalog.SeasonEpisode, error) {
	if episodes, ok := f.episodes[mediaType+":"+strconv.Itoa(tmdbID)+":"+strconv.Itoa(seasonNumber)]; ok {
		return episodes, nil
	}
	return nil, nil
}
