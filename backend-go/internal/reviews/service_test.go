package reviews

import (
	"context"
	"strconv"
	"testing"
	"time"

	"quacktrack/backend-go/internal/catalog"
)

func TestUpsertListGetAndVoteReview(t *testing.T) {
	store := NewMemoryStore()
	store.SaveUser(User{ID: "author-id", Username: "author", Role: "user", IsActive: true})
	store.SaveUser(User{ID: "voter-id", Username: "voter", Role: "user", IsActive: true})
	service := NewService(store, &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"movie:101": {
				ID:          101,
				MediaType:   "movie",
				Title:       "The Quiet Hour",
				ReleaseDate: pointer("2024-03-01"),
				PosterPath:  pointer("/poster.jpg"),
			},
		},
	})

	created, err := service.UpsertReview(context.Background(), "author-id", "movie", 101, "main", "media", nil, nil, CreateReviewRequest{
		Body:      "  Great pacing.  ",
		Sentiment: pointer("good"),
	})
	if err != nil {
		t.Fatalf("UpsertReview returned error: %v", err)
	}
	if created.ID == "" || created.Body != "Great pacing." || created.Sentiment == nil || *created.Sentiment != "good" || !created.OwnedByViewer {
		t.Fatalf("created = %#v, want trimmed owned good review", created)
	}
	if created.Author.Username != "author" || created.Media.Title != "The Quiet Hour" {
		t.Fatalf("created author/media = %#v/%#v, want mapped author and media", created.Author, created.Media)
	}
	if got := store.ReviewActivities(); len(got) != 1 || got[0].ReviewID != created.ID || got[0].ActivityType != "review_published" || got[0].Metadata != `{"scope":"media"}` {
		t.Fatalf("review activities after create = %#v", got)
	}

	updated, err := service.UpsertReview(context.Background(), "author-id", "movie", 101, "main", "media", nil, nil, CreateReviewRequest{
		Body:      "Updated take",
		Sentiment: pointer("meh"),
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

	read, err := service.GetReview(context.Background(), pointer("voter-id"), created.ID)
	if err != nil {
		t.Fatalf("GetReview returned error: %v", err)
	}
	if read.ID != created.ID || read.ViewerVote == nil || *read.ViewerVote != "upvote" {
		t.Fatalf("read = %#v, want review with viewer vote", read)
	}

	if err := service.ClearVote(context.Background(), "voter-id", created.ID); err != nil {
		t.Fatalf("ClearVote returned error: %v", err)
	}
	cleared, err := service.GetReview(context.Background(), pointer("voter-id"), created.ID)
	if err != nil {
		t.Fatalf("GetReview after ClearVote returned error: %v", err)
	}
	if cleared.UpvoteCount != 0 || cleared.ViewerVote != nil {
		t.Fatalf("cleared = %#v, want no vote", cleared)
	}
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
				ReleaseDate: pointer("2025-01-10"),
				Seasons:     []catalog.MediaSeason{{SeasonNumber: 1, Name: "Season 1", AirDate: pointer("2025-01-10")}},
			},
		},
		episodes: map[string][]catalog.SeasonEpisode{
			"tv:202:1": {{EpisodeNumber: 2, Title: "Second", AirDate: pointer("2025-01-17")}},
		},
	})

	_, err := service.UpsertReview(context.Background(), "author-id", "movie", 101, "main", "season", pointer(1), nil, CreateReviewRequest{Body: "Nope"})
	assertHTTPError(t, err, 400, "Season and episode reviews are TV-only")

	season, err := service.UpsertReview(context.Background(), "author-id", "tv", 202, "main", "season", pointer(1), nil, CreateReviewRequest{
		Body:      "Strong season.",
		Sentiment: pointer("good"),
	})
	if err != nil {
		t.Fatalf("season UpsertReview returned error: %v", err)
	}
	if season.TargetType != "season" || season.SeasonNumber == nil || *season.SeasonNumber != 1 || season.EpisodeNumber != nil {
		t.Fatalf("season = %#v, want season target", season)
	}

	episode, err := service.UpsertReview(context.Background(), "author-id", "tv", 202, "main", "episode", pointer(1), pointer(2), CreateReviewRequest{Body: "Good episode."})
	if err != nil {
		t.Fatalf("episode UpsertReview returned error: %v", err)
	}
	if episode.TargetType != "episode" || episode.EpisodeNumber == nil || *episode.EpisodeNumber != 2 {
		t.Fatalf("episode = %#v, want episode target", episode)
	}

	page, err := service.ListUserReviews(context.Background(), nil, "author", 0, 20)
	if err != nil {
		t.Fatalf("ListUserReviews returned error: %v", err)
	}
	if page.TotalElements != 2 || len(page.Content) != 2 {
		t.Fatalf("page = %#v, want two author reviews", page)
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

type fakeCatalog struct {
	details  map[string]catalog.MediaDetail
	episodes map[string][]catalog.SeasonEpisode
}

func (f *fakeCatalog) MediaDetail(_ context.Context, mediaType string, tmdbID int) (catalog.MediaDetail, error) {
	if detail, ok := f.details[mediaType+":"+strconv.Itoa(tmdbID)]; ok {
		return detail, nil
	}
	return catalog.MediaDetail{
		ID:          tmdbID,
		MediaType:   mediaType,
		Title:       "Untitled",
		ReleaseDate: pointer(time.Now().AddDate(-1, 0, 0).Format(time.DateOnly)),
	}, nil
}

func (f *fakeCatalog) SpecialsDetail(_ context.Context, tmdbID int) (catalog.MediaDetail, error) {
	return catalog.MediaDetail{ID: tmdbID, MediaType: "tv", Title: "Untitled: Specials", ReleaseDate: pointer(time.Now().AddDate(-1, 0, 0).Format(time.DateOnly)), MediaVariant: "specials"}, nil
}

func (f *fakeCatalog) SeasonEpisodes(_ context.Context, mediaType string, tmdbID int, seasonNumber int) ([]catalog.SeasonEpisode, error) {
	if episodes, ok := f.episodes[mediaType+":"+strconv.Itoa(tmdbID)+":"+strconv.Itoa(seasonNumber)]; ok {
		return episodes, nil
	}
	return nil, nil
}

func assertHTTPError(t *testing.T, err error, status int, message string) {
	t.Helper()
	httpErr, ok := err.(HTTPError)
	if !ok {
		t.Fatalf("error = %T %[1]v, want reviews.HTTPError", err)
	}
	if httpErr.Status != status || httpErr.Message != message {
		t.Fatalf("HTTPError = (%d, %q), want (%d, %q)", httpErr.Status, httpErr.Message, status, message)
	}
}

func pointer[T any](value T) *T {
	return &value
}
