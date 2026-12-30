package postgres

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"quacktrack/backend/internal/admin"
	"quacktrack/backend/internal/announcements"
	"quacktrack/backend/internal/app"
	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/collections"
	"quacktrack/backend/internal/feed"
	"quacktrack/backend/internal/library"
	"quacktrack/backend/internal/moderation"
	"quacktrack/backend/internal/recommendations"
	"quacktrack/backend/internal/reviews"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestLocalPostgresSmoke(t *testing.T) {
	url := os.Getenv("QUACKTRACK_LOCAL_PG_URL")
	if url == "" {
		t.Skip("QUACKTRACK_LOCAL_PG_URL not set")
	}

	ctx := context.Background()
	pool, err := Connect(ctx, url, 4)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	store := New(pool)
	_, _ = store.pool.Exec(ctx, `delete from public.users where email in ('smoke1@example.com', 'smoke2@example.com')`)
	_, _ = store.pool.Exec(ctx, `delete from public.media where tmdb_id between 990001 and 990004`)

	now := time.Now().UTC().Truncate(time.Second)

	// 1. CreateUser (1-trip CTE) + Session + FindUserBySessionHash + TouchSession
	u1, err := store.CreateUser(ctx, app.User{
		Email:             "smoke1@example.com",
		Username:          "smoke_one",
		IsActive:          true,
		Role:              "user",
		AccountStatus:     "active",
		ProfileVisibility: "public",
	}, "{qt-sha256-bcrypt}$2a$10$dummyhash")
	if err != nil {
		t.Fatalf("CreateUser u1: %v", err)
	}
	u2, err := store.CreateUser(ctx, app.User{
		Email:             "smoke2@example.com",
		Username:          "smoke_two",
		IsActive:          true,
		Role:              "admin",
		AccountStatus:     "active",
		ProfileVisibility: "public",
	}, "{qt-sha256-bcrypt}$2a$10$dummyhash")
	if err != nil {
		t.Fatalf("CreateUser u2: %v", err)
	}
	t.Cleanup(func() {
		_, _ = store.pool.Exec(context.Background(), `delete from public.users where id in ($1::uuid, $2::uuid)`, u1.ID, u2.ID)
	})

	sessHash := "smoke_session_hash_12345"
	if err := store.CreateSession(ctx, app.Session{
		ID:         "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1",
		UserID:     u1.ID,
		TokenHash:  sessHash,
		ExpiresAt:  now.Add(24 * time.Hour),
		LastSeenAt: now,
		CreatedAt:  now,
	}); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	foundUser, lastSeen, err := store.FindUserBySessionHash(ctx, sessHash, now)
	if err != nil || foundUser.ID != u1.ID || lastSeen.IsZero() {
		t.Fatalf("FindUserBySessionHash: user=%+v lastSeen=%v err=%v", foundUser, lastSeen, err)
	}
	if err := store.TouchSession(ctx, sessHash, now.Add(2*time.Hour), now.Add(26*time.Hour)); err != nil {
		t.Fatalf("TouchSession: %v", err)
	}

	if err := store.SaveFollow(ctx, u1.ID, u2.ID); err != nil {
		t.Fatalf("SaveFollow: %v", err)
	}

	// 2. Media + SyncMedia + Library entries + Batch enrichment + Episode batch triggers
	relTime := time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC)
	relDate := "2024-05-01"
	relYear := 2024
	rating := 8.5
	votes := 1200
	oldPoster := "/smoke-old.jpg"
	oldBackdrop := "/smoke-bg-old.jpg"
	tvMedia, err := store.SaveMedia(ctx, library.Media{
		MediaType:    "tv",
		Variant:      "main",
		TMDBID:       990001,
		Title:        "Smoke TV Show",
		ReleaseYear:  &relYear,
		ReleaseDate:  &relTime,
		PosterPath:   &oldPoster,
		BackdropPath: &oldBackdrop,
		Rating10:     &rating,
		Genres:       []string{"Drama", "Sci-Fi"},
	})
	if err != nil {
		t.Fatalf("SaveMedia tv: %v", err)
	}
	movieMedia, err := store.SaveMedia(ctx, library.Media{
		MediaType:      "movie",
		Variant:        "main",
		TMDBID:         990002,
		Title:          "Smoke Movie",
		ReleaseYear:    &relYear,
		ReleaseDate:    &relTime,
		Rating10:       &rating,
		VoteCount:      &votes,
		RuntimeMinutes: new(144),
		Genres:         []string{"Action", "Drama"},
	})
	if err != nil {
		t.Fatalf("SaveMedia movie: %v", err)
	}
	t.Cleanup(func() {
		_, _ = store.pool.Exec(context.Background(), `delete from public.media where tmdb_id between 990001 and 990004`)
	})

	newPoster := "/smoke-new.jpg"
	detail := catalog.MediaDetail{
		Title:        "Smoke TV Show",
		ReleaseYear:  &relYear,
		ReleaseDate:  &relDate,
		PosterPath:   &newPoster,
		BackdropPath: &oldBackdrop,
		Rating10:     &rating,
		VoteCount:    &votes,
		Genres:       []string{"Drama", "Sci-Fi"},
	}
	if err := store.SyncMedia(ctx, "tv", 990001, "main", detail); err != nil {
		t.Fatalf("SyncMedia: %v", err)
	}
	syncedTV, ok, err := store.FindMedia(ctx, "tv", 990001, "main")
	if err != nil || !ok || syncedTV.PosterPath == nil || *syncedTV.PosterPath != newPoster {
		t.Fatalf("after SyncMedia poster = %#v (ok=%v, err=%v), want %q", syncedTV.PosterPath, ok, err, newPoster)
	}

	var updatedBefore time.Time
	if err := store.pool.QueryRow(ctx, `select updated_at from public.media where id = $1::uuid`, tvMedia.ID).Scan(&updatedBefore); err != nil {
		t.Fatalf("read updated_at before SyncMediaAndMarkChecked: %v", err)
	}
	if _, err := store.pool.Exec(ctx, `update public.media set metadata_synced_at = null where id = $1::uuid`, tvMedia.ID); err != nil {
		t.Fatalf("clear metadata_synced_at: %v", err)
	}
	staleRefs, err := store.ListStaleMedia(ctx, time.Now().UTC().Add(-time.Hour), 20)
	if err != nil {
		t.Fatalf("ListStaleMedia: %v", err)
	}
	foundStale := false
	for _, ref := range staleRefs {
		if ref.MediaType == "tv" && ref.TMDBID == 990001 && ref.Variant == "main" {
			foundStale = true
			break
		}
	}
	if !foundStale {
		t.Fatalf("ListStaleMedia did not include cleared smoke tv media: %#v", staleRefs)
	}
	if err := store.SyncMediaAndMarkChecked(ctx, "tv", 990001, "main", detail); err != nil {
		t.Fatalf("SyncMediaAndMarkChecked: %v", err)
	}
	var updatedAfter time.Time
	var syncedAt *time.Time
	if err := store.pool.QueryRow(ctx, `select updated_at, metadata_synced_at from public.media where id = $1::uuid`, tvMedia.ID).Scan(&updatedAfter, &syncedAt); err != nil {
		t.Fatalf("read updated_at after SyncMediaAndMarkChecked: %v", err)
	}
	if !updatedAfter.Equal(updatedBefore) {
		t.Fatalf("SyncMediaAndMarkChecked bumped updated_at on unchanged content: before=%v after=%v", updatedBefore, updatedAfter)
	}
	if syncedAt == nil {
		t.Fatalf("SyncMediaAndMarkChecked left metadata_synced_at null")
	}

	// Votes, runtime, and the adult flag: rows without them are stale once, and
	// small vote changes neither rewrite the row nor bump updated_at.
	storedMetadata := func() (votes *int, runtime *int, adult bool, updatedAt time.Time) {
		t.Helper()
		if err := store.pool.QueryRow(ctx, `select vote_count, runtime_minutes, is_adult, updated_at from public.media where id = $1::uuid`, tvMedia.ID).Scan(&votes, &runtime, &adult, &updatedAt); err != nil {
			t.Fatalf("read stored metadata: %v", err)
		}
		return votes, runtime, adult, updatedAt
	}
	isStale := func() bool {
		t.Helper()
		refs, err := store.ListStaleMedia(ctx, now.Add(-time.Hour), 1000)
		if err != nil {
			t.Fatalf("ListStaleMedia: %v", err)
		}
		return slices.ContainsFunc(refs, func(ref catalog.StaleMediaRef) bool { return ref.TMDBID == 990001 })
	}
	clearVotes := func() {
		t.Helper()
		if _, err := store.pool.Exec(ctx, `update public.media set vote_count = null where id = $1::uuid`, tvMedia.ID); err != nil {
			t.Fatalf("clear vote_count: %v", err)
		}
	}
	clearVotes()
	if !isStale() {
		t.Fatalf("a row without vote_count is not listed as stale")
	}
	if err := store.MarkMediaMetadataSynced(ctx, "tv", 990001, "main"); err != nil || isStale() {
		t.Fatalf("a title missing from TMDB is still stale after its check, err=%v", err)
	}
	clearVotes()
	unknown := detail
	unknown.Runtime = new(0)
	unknown.VoteCount = nil
	if err := store.SyncMediaAndMarkChecked(ctx, "tv", 990001, "main", unknown); err != nil {
		t.Fatalf("SyncMediaAndMarkChecked without runtime: %v", err)
	}
	if votes, runtime, _, _ := storedMetadata(); isStale() || votes == nil || runtime != nil {
		t.Fatalf("a title without runtime is still stale or stored wrongly: votes=%v runtime=%v", votes, runtime)
	}
	full := detail
	full.Runtime = new(47)
	full.Adult = true
	if err := store.SyncMedia(ctx, "tv", 990001, "main", full); err != nil {
		t.Fatalf("SyncMedia with runtime: %v", err)
	}
	_, runtime47, adult, bumped := storedMetadata()
	if runtime47 == nil || *runtime47 != 47 || !adult {
		t.Fatalf("SyncMedia stored runtime=%v adult=%v, want 47 and true", runtime47, adult)
	}
	full.VoteCount = new(votes + 50)
	if err := store.SyncMediaAndMarkChecked(ctx, "tv", 990001, "main", full); err != nil {
		t.Fatalf("SyncMediaAndMarkChecked with a few more votes: %v", err)
	}
	if got, _, _, updatedAt := storedMetadata(); *got != votes || !updatedAt.Equal(bumped) {
		t.Fatalf("a few new votes changed the row: votes=%d updated_at %v -> %v", *got, bumped, updatedAt)
	}
	full.VoteCount = new(votes * 2)
	full.Adult = false
	if err := store.SyncMediaAndMarkChecked(ctx, "tv", 990001, "main", full); err != nil {
		t.Fatalf("SyncMediaAndMarkChecked with many more votes: %v", err)
	}
	if got, _, adult, _ := storedMetadata(); *got != votes*2 || adult {
		t.Fatalf("stored votes=%d adult=%v, want %d and false", *got, adult, votes*2)
	}

	batchPoster := "/smoke-batch.jpg"
	if err := store.SyncMediaArtworkBatch(ctx, []catalog.MediaArtworkSync{{
		MediaType:  "tv",
		TMDBID:     990001,
		PosterPath: &batchPoster,
	}}); err != nil {
		t.Fatalf("SyncMediaArtworkBatch: %v", err)
	}
	batchedTV, ok, err := store.FindMedia(ctx, "tv", 990001, "main")
	if err != nil || !ok {
		t.Fatalf("FindMedia after SyncMediaArtworkBatch: ok=%v err=%v", ok, err)
	}
	if batchedTV.PosterPath == nil || *batchedTV.PosterPath != batchPoster {
		t.Fatalf("after SyncMediaArtworkBatch poster = %#v, want %q", batchedTV.PosterPath, batchPoster)
	}
	if batchedTV.BackdropPath == nil || *batchedTV.BackdropPath != oldBackdrop {
		t.Fatalf("SyncMediaArtworkBatch overwrote backdrop = %#v, want %q", batchedTV.BackdropPath, oldBackdrop)
	}

	score9 := 9.0
	tvEntry, err := store.SaveEntry(ctx, library.Entry{
		UserID:           u1.ID,
		MediaID:          tvMedia.ID,
		Status:           "watching",
		Score:            &score9,
		Favorite:         true,
		StartedAt:        &now,
		LastInteractedAt: now,
	})
	if err != nil {
		t.Fatalf("SaveEntry tv: %v", err)
	}
	movieEntry, err := store.SaveEntry(ctx, library.Entry{
		UserID:           u1.ID,
		MediaID:          movieMedia.ID,
		Status:           "completed",
		Score:            &score9,
		Favorite:         true,
		StartedAt:        &now,
		CompletedAt:      &now,
		LastInteractedAt: now,
	})
	if err != nil {
		t.Fatalf("SaveEntry movie: %v", err)
	}
	if _, err := store.SaveEntry(ctx, library.Entry{UserID: u2.ID, MediaID: tvMedia.ID, Status: "completed", Score: &score9, LastInteractedAt: now}); err != nil {
		t.Fatalf("SaveEntry u2 tv: %v", err)
	}
	if _, err := store.SaveEntry(ctx, library.Entry{UserID: u2.ID, MediaID: movieMedia.ID, Status: "completed", Score: &score9, LastInteractedAt: now}); err != nil {
		t.Fatalf("SaveEntry u2 movie: %v", err)
	}
	followingStatuses, err := store.ListFollowingStatuses(ctx, u1.ID, "tv", 990001, "main", 50)
	if err != nil || len(followingStatuses) != 1 || followingStatuses[0].UserID != u2.ID || followingStatuses[0].Status != "completed" || followingStatuses[0].Score == nil || *followingStatuses[0].Score != score9 {
		t.Fatalf("ListFollowingStatuses = %+v err=%v", followingStatuses, err)
	}

	// Test SaveEpisodeProgressBatch + statement-level INSERT/UPDATE/DELETE triggers!
	epNums, err := store.SaveEpisodeProgressBatch(ctx, tvEntry.ID, []library.EpisodeBatchUpsertItem{
		{SeasonNumber: 1, EpisodeNumber: 1, Watched: true},
		{SeasonNumber: 1, EpisodeNumber: 2, Watched: true},
		{SeasonNumber: 1, EpisodeNumber: 3, Watched: true},
	}, now)
	if err != nil || len(epNums) != 3 {
		t.Fatalf("SaveEpisodeProgressBatch insert: eps=%v err=%v", epNums, err)
	}
	var watchedCount int
	if err := store.pool.QueryRow(ctx, `select watched_episode_count from public.season_progress where library_entry_id = $1::uuid and season_number = 1`, tvEntry.ID).Scan(&watchedCount); err != nil {
		t.Fatalf("season_progress after insert trigger: %v", err)
	}
	if watchedCount != 3 {
		t.Fatalf("expected watched_episode_count=3 after insert trigger, got %d", watchedCount)
	}
	if _, err := store.SaveEpisodeProgressBatch(ctx, tvEntry.ID, []library.EpisodeBatchUpsertItem{
		{SeasonNumber: 1, EpisodeNumber: 1, Watched: true},
	}, now.Add(time.Hour)); err != nil {
		t.Fatalf("SaveEpisodeProgressBatch repeat: %v", err)
	}
	repeated, _, err := store.FindEpisodeProgressEntry(ctx, tvEntry.ID, 1, 1)
	if err != nil || repeated.LastWatchedAt == nil || !repeated.LastWatchedAt.Equal(now) || repeated.WatchCount != 1 {
		t.Fatalf("already watched episode = %+v err=%v, want its original date and count", repeated, err)
	}
	if _, err := store.SaveEpisodeProgressBatch(ctx, tvEntry.ID, []library.EpisodeBatchUpsertItem{
		{SeasonNumber: 1, EpisodeNumber: 3, Watched: false},
	}, now.Add(time.Minute)); err != nil {
		t.Fatalf("SaveEpisodeProgressBatch update: %v", err)
	}
	if err := store.pool.QueryRow(ctx, `select watched_episode_count from public.season_progress where library_entry_id = $1::uuid and season_number = 1`, tvEntry.ID).Scan(&watchedCount); err != nil {
		t.Fatalf("season_progress after update trigger: %v", err)
	}
	if watchedCount != 2 {
		t.Fatalf("expected watched_episode_count=2 after update trigger, got %d", watchedCount)
	}
	if _, err := store.pool.Exec(ctx, `delete from public.episode_progress where library_entry_id = $1::uuid and season_number = 1 and episode_number = 2`, tvEntry.ID); err != nil {
		t.Fatalf("delete episode_progress: %v", err)
	}
	if err := store.pool.QueryRow(ctx, `select watched_episode_count from public.season_progress where library_entry_id = $1::uuid and season_number = 1`, tvEntry.ID).Scan(&watchedCount); err != nil {
		t.Fatalf("season_progress after delete trigger: %v", err)
	}
	if watchedCount != 1 {
		t.Fatalf("expected watched_episode_count=1 after delete trigger, got %d", watchedCount)
	}

	// Rewatch pass + SaveRewatchEpisodeProgressBatch
	s1 := 1
	pass, err := store.SaveRewatchPass(ctx, library.RewatchPass{
		LibraryEntryID: tvEntry.ID,
		MediaType:      "tv",
		Scope:          "season",
		SeasonNumber:   &s1,
		Status:         "active",
		StartedAt:      now,
	})
	if err != nil {
		t.Fatalf("SaveRewatchPass: %v", err)
	}
	if _, err := store.SaveRewatchEpisodeProgressBatch(ctx, pass.ID, 1, []library.RewatchEpisodeBatchUpsertItem{
		{EpisodeNumber: 1, Watched: true},
		{EpisodeNumber: 2, Watched: true},
	}, now); err != nil {
		t.Fatalf("SaveRewatchEpisodeProgressBatch: %v", err)
	}

	// Batch library queries
	counts, err := store.CountEntriesByStatus(ctx, u1.ID, "tv")
	if err != nil || counts.Watching != 1 || counts.All != 1 {
		t.Fatalf("CountEntriesByStatus: %+v err=%v", counts, err)
	}
	inProg, err := store.ListEntriesWithMedia(ctx, u1.ID, "", "", true)
	if err != nil || len(inProg) != 1 {
		t.Fatalf("ListEntriesWithMedia(inProgress): len=%d err=%v", len(inProg), err)
	}
	for _, sf := range []string{"default", "release", "watched", "rating"} {
		for _, dir := range []string{"desc", "asc"} {
			pageRows, total, err := store.PageEntriesWithMedia(ctx, u1.ID, "tv", "watching", sf, dir, 50, 0)
			if err != nil || total != 1 || len(pageRows) != 1 {
				t.Fatalf("PageEntriesWithMedia(%s,%s): len=%d total=%d err=%v", sf, dir, len(pageRows), total, err)
			}
		}
	}
	pass.Status = "completed"
	pass.CompletedAt = &now
	if _, err := store.SaveRewatchPass(ctx, pass); err != nil {
		t.Fatalf("SaveRewatchPass complete: %v", err)
	}
	enrich, err := store.BatchEnrichEntries(ctx, []string{tvEntry.ID}, []string{movieEntry.ID})
	if err != nil || len(enrich.SeasonsByEntry[tvEntry.ID]) != 1 || enrich.SeasonRewatchesByEntry[tvEntry.ID][1] != 1 {
		t.Fatalf("BatchEnrichEntries: %+v err=%v", enrich, err)
	}
	if _, err := store.ListWatchingTVMedia(ctx, u1.ID); err != nil {
		t.Fatalf("ListWatchingTVMedia: %v", err)
	}
	if _, err := store.CountCompletedSeasonRewatchesByEntry(ctx, tvEntry.ID); err != nil {
		t.Fatalf("CountCompletedSeasonRewatchesByEntry: %v", err)
	}
	if err := store.CreateLibraryActivity(ctx, library.LibraryActivity{
		ActorID:        u1.ID,
		ActivityType:   "status_changed",
		MediaID:        tvMedia.ID,
		LibraryEntryID: tvEntry.ID,
		Body:           "Started watching Smoke TV Show",
		Metadata:       "{}",
		CreatedAt:      now,
	}); err != nil {
		t.Fatalf("CreateLibraryActivity: %v", err)
	}

	earlier := now.AddDate(-1, 0, 0)
	if err := store.CompleteEntry(ctx, tvEntry.ID, earlier); err != nil {
		t.Fatalf("CompleteEntry: %v", err)
	}
	completedTV, _, err := store.FindEntry(ctx, u1.ID, tvMedia.ID)
	if err != nil || completedTV.Status != "completed" || !completedTV.Favorite || completedTV.Score == nil ||
		completedTV.CompletedAt == nil || !completedTV.CompletedAt.Equal(earlier) || !completedTV.StartedAt.Equal(earlier) || !completedTV.LastInteractedAt.Equal(now) {
		t.Fatalf("entry after CompleteEntry = %+v err=%v", completedTV, err)
	}

	// 3. Reviews + SQL Wilson pagination + atomic SetReviewVote
	sentiment := "good"
	rev, err := store.SaveReview(ctx, reviews.Review{
		UserID:     u1.ID,
		MediaID:    movieMedia.ID,
		TargetType: "media",
		Sentiment:  &sentiment,
		Body:       "A thoroughly verified smoke test review with more than enough characters to satisfy every SEO length threshold cleanly.",
		Visibility: "public",
		CreatedAt:  now,
		UpdatedAt:  now,
	})
	if err != nil {
		t.Fatalf("SaveReview: %v", err)
	}
	if err := store.SetReviewVote(ctx, u2.ID, rev.ID, "upvote"); err != nil {
		t.Fatalf("SetReviewVote upvote: %v", err)
	}
	if err := store.SetReviewVote(ctx, u2.ID, rev.ID, "downvote"); err != nil {
		t.Fatalf("SetReviewVote flip to downvote: %v", err)
	}
	vVote, err := store.ViewerVote(ctx, u2.ID, rev.ID)
	if err != nil || vVote == nil || *vVote != "downvote" {
		t.Fatalf("ViewerVote: %v err=%v", vVote, err)
	}
	if _, err := store.pool.Exec(ctx, `update public.users set is_critic = true where id = $1::uuid`, u1.ID); err != nil {
		t.Fatalf("grant critic badge: %v", err)
	}
	if critic, err := store.FindUserByID(ctx, u1.ID); err != nil || !critic.IsCritic {
		t.Fatalf("FindUserByID critic = %v, %v, want true", critic.IsCritic, err)
	}
	revRows, revTotal, err := store.ListReviewPageByTarget(ctx, &u2.ID, movieMedia, reviews.ReviewTarget{TargetType: "media"}, "top", 20, 0)
	if err != nil || revTotal != 1 || len(revRows) != 1 || revRows[0].DownvoteCount != 1 || !revRows[0].Author.IsCritic {
		t.Fatalf("ListReviewPageByTarget(top): rows=%+v total=%d err=%v", revRows, revTotal, err)
	}
	if _, _, err := store.ListReviewPageByTarget(ctx, &u2.ID, movieMedia, reviews.ReviewTarget{TargetType: "media"}, "recent", 20, 0); err != nil {
		t.Fatalf("ListReviewPageByTarget(recent): %v", err)
	}
	userRevRows, userRevTotal, err := store.ListReviewPageByUser(ctx, &u2.ID, reviews.User{ID: u1.ID, Username: u1.Username, Role: u1.Role, IsActive: true}, 20, 0)
	if err != nil || userRevTotal != 1 || len(userRevRows) != 1 {
		t.Fatalf("ListReviewPageByUser: rows=%+v total=%d err=%v", userRevRows, userRevTotal, err)
	}
	if err := store.ClearReviewVote(ctx, u2.ID, rev.ID); err != nil {
		t.Fatalf("ClearReviewVote: %v", err)
	}

	// 4. Collections (sargable uuid[] + unnest PersistCollectionItems + 1-trip CTE activity)
	col, err := store.PersistCollection(ctx, collections.Collection{
		ID:         "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1",
		UserID:     u1.ID,
		Name:       "Smoke Collection",
		Slug:       "smoke-collection",
		Visibility: "public",
		CreatedAt:  now,
		UpdatedAt:  now,
	})
	if err != nil {
		t.Fatalf("PersistCollection: %v", err)
	}
	ci1, err := store.PersistCollectionItem(ctx, collections.CollectionItem{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb2", CollectionID: col.ID, MediaID: tvMedia.ID, Position: 0, AddedAt: now})
	if err != nil {
		t.Fatalf("PersistCollectionItem 1: %v", err)
	}
	ci2, err := store.PersistCollectionItem(ctx, collections.CollectionItem{ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb3", CollectionID: col.ID, MediaID: movieMedia.ID, Position: 1, AddedAt: now})
	if err != nil {
		t.Fatalf("PersistCollectionItem 2: %v", err)
	}
	colItems, err := store.ListCollectionItemsByCollectionIDs(ctx, []string{col.ID})
	if err != nil || len(colItems) != 2 {
		t.Fatalf("ListCollectionItemsByCollectionIDs: len=%d err=%v", len(colItems), err)
	}
	colMedia, err := store.ListCollectionMediaByIDs(ctx, []string{tvMedia.ID, movieMedia.ID})
	if err != nil || len(colMedia) != 2 {
		t.Fatalf("ListCollectionMediaByIDs: len=%d err=%v", len(colMedia), err)
	}
	addedMedia, err := store.PersistCollectionMedia(ctx, collections.Media{
		ID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb4", MediaType: "movie", TMDBID: 990003, Variant: "main", Title: "Smoke Added",
		ReleaseDate: &relDate, Rating10: &rating, VoteCount: &votes, RuntimeMinutes: new(0), IsAdult: true, Genres: []string{"Drama"},
	})
	if err != nil {
		t.Fatalf("PersistCollectionMedia: %v", err)
	}
	var addedComplete bool
	if err := store.pool.QueryRow(ctx, `
		select release_date = $2::date and rating_10 = 8.5 and vote_count = $3 and runtime_minutes is null and is_adult and genres = '{Drama}'
		from public.media where id = $1::uuid
	`, addedMedia.ID, relDate, votes).Scan(&addedComplete); err != nil || !addedComplete {
		t.Fatalf("PersistCollectionMedia metadata complete=%v err=%v", addedComplete, err)
	}
	ci1.Position = 1
	ci2.Position = 0
	if err := store.PersistCollectionItems(ctx, []collections.CollectionItem{ci2, ci1}); err != nil {
		t.Fatalf("PersistCollectionItems: %v", err)
	}
	reordered, err := store.ListCollectionItemsByCollectionIDs(ctx, []string{col.ID})
	if err != nil || len(reordered) != 2 || reordered[0].ID != ci2.ID {
		t.Fatalf("items after PersistCollectionItems: %+v err=%v", reordered, err)
	}
	if err := store.CreateCollectionActivity(ctx, collections.CollectionActivity{
		ActorID:        u1.ID,
		ActivityType:   "status_changed",
		MediaID:        movieMedia.ID,
		LibraryEntryID: movieEntry.ID,
		Body:           "Added Smoke Movie to Smoke Collection",
		Metadata:       "{}",
	}); err != nil {
		t.Fatalf("CreateCollectionActivity: %v", err)
	}

	// 5. Feed (global + following, allTypes + filtered)
	allTypes := feed.FeedTypeSet{Post: true, Review: true, Status: true}
	if _, err := store.ListFeed(ctx, &u1.ID, false, allTypes, 20, 0); err != nil {
		t.Fatalf("ListFeed global all: %v", err)
	}
	if _, err := store.ListFeed(ctx, &u1.ID, true, allTypes, 20, 0); err != nil {
		t.Fatalf("ListFeed following all: %v", err)
	}
	if _, err := store.ListFeed(ctx, &u1.ID, true, feed.FeedTypeSet{Post: true}, 20, 0); err != nil {
		t.Fatalf("ListFeed following filtered: %v", err)
	}

	post, err := store.PersistPost(ctx, feed.Post{ID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaab1", UserID: u1.ID, Body: "smoke post", CreatedAt: now})
	if err != nil {
		t.Fatalf("PersistPost: %v", err)
	}
	comment, err := store.PersistComment(ctx, feed.Comment{ID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaab2", PostID: post.ID, Author: feed.Actor{ID: u2.ID}, Body: "smoke comment", CreatedAt: now})
	if err != nil {
		t.Fatalf("PersistComment: %v", err)
	}
	if item, ok, err := store.GetPost(ctx, &u2.ID, post.ID); !ok || err != nil || !item.Actor.IsCritic {
		t.Fatalf("GetPost: item=%+v ok=%v err=%v, want a critic actor", item, ok, err)
	}
	if comments, err := store.ListPostComments(ctx, post.ID, 20, 0, false); err != nil || len(comments) != 1 || comments[0].Author.IsCritic {
		t.Fatalf("ListPostComments: %+v err=%v, want one comment by a non-critic", comments, err)
	}
	for range 2 {
		for _, notification := range []feed.Notification{
			{NotificationType: "post_liked", PostID: &post.ID},
			{NotificationType: "post_commented", PostID: &post.ID, CommentID: &comment.ID, Preview: &comment.Body},
		} {
			notification.RecipientID, notification.ActorID = u1.ID, u2.ID
			if err := store.CreateNotification(ctx, notification); err != nil {
				t.Fatalf("CreateNotification %s: %v", notification.NotificationType, err)
			}
		}
	}
	if total, _, err := store.NotificationCounts(ctx, u1.ID); err != nil || total != 2 {
		t.Fatalf("notifications = %d, %v, want one like and one comment", total, err)
	}

	for query, want := range map[string]int{"smoke_": 2, "SMOKE_ONE": 1, "smoke%": 0, "e__n": 0, `\`: 0, "\x00\x00": 0} {
		if found, err := store.SearchActiveUsers(ctx, query, 12); err != nil || len(found) != want {
			t.Fatalf("SearchActiveUsers(%q) = %d users, %v, want %d", query, len(found), err, want)
		}
	}
	if _, ok, err := store.FindCollectionUserByUsername(ctx, "\x00"); ok || err != nil {
		t.Fatalf("FindCollectionUserByUsername with a NUL byte = %v, %v, want no user", ok, err)
	}
	// httpapi answers 404 for a malformed ID by recognizing this error.
	var invalidID *pgconn.PgError
	if _, _, err := store.GetPost(ctx, nil, "abc"); !errors.As(err, &invalidID) || invalidID.Routine != "string_to_uuid" {
		t.Fatalf("GetPost with a malformed ID error = %v, want one from string_to_uuid", err)
	}

	// 6. ProfileStats, NotificationCounts, ExportUserData
	stats, err := store.ProfileStats(ctx, u1.ID)
	if err != nil || stats.TotalShows != 1 || stats.TotalMovies != 1 || stats.ReviewsWritten != 1 || stats.DaysWatched != float64(144+47)/1440 {
		t.Fatalf("ProfileStats: %+v err=%v", stats, err)
	}
	if _, _, err := store.NotificationCounts(ctx, u1.ID); err != nil {
		t.Fatalf("NotificationCounts: %v", err)
	}
	exp, err := store.ExportUserData(ctx, u1.ID)
	if err != nil || len(exp) == 0 {
		t.Fatalf("ExportUserData: len=%d err=%v", len(exp), err)
	}

	// 7. Recommendations
	if _, _, err := store.LoadRecommendationTasteAndLibrary(ctx, u1.ID); err != nil {
		t.Fatalf("LoadRecommendationTasteAndLibrary: %v", err)
	}
	if _, err := store.LoadRecommendationCatalogCandidates(ctx, 20); err != nil {
		t.Fatalf("LoadRecommendationCatalogCandidates: %v", err)
	}
	if _, err := store.LoadRecommendationGenreCandidates(ctx, []string{"Drama"}, 20); err != nil {
		t.Fatalf("LoadRecommendationGenreCandidates: %v", err)
	}
	nCount, err := store.RefreshRecommendationItemNeighbors(ctx)
	if err != nil || nCount < 2 {
		t.Fatalf("RefreshRecommendationItemNeighbors: count=%d err=%v", nCount, err)
	}
	for _, tc := range []struct {
		excluded map[string]bool
		want     int
	}{{map[string]bool{}, 1}, {map[string]bool{"tv:990002": true}, 1}, {map[string]bool{"movie:990002": true}, 0}} {
		neighbors, err := store.LoadRecommendationCollaborativeCandidates(ctx, []recommendations.MediaKey{{MediaType: "tv", TMDBID: 990001}}, tc.excluded, 20)
		if err != nil || len(neighbors) != tc.want {
			t.Fatalf("LoadRecommendationCollaborativeCandidates without %v: %+v err=%v, want %d", tc.excluded, neighbors, err, tc.want)
		}
	}
	specialsMedia, err := store.SaveMedia(ctx, library.Media{MediaType: "tv", Variant: "specials", TMDBID: 990001, ParentMediaID: &tvMedia.ID, VariantSeasonNumber: new(0), Title: "Smoke TV Show: Specials"})
	if err != nil {
		t.Fatalf("SaveMedia specials: %v", err)
	}
	if _, err := store.SaveEntry(ctx, library.Entry{UserID: u2.ID, MediaID: specialsMedia.ID, Status: "completed", LastInteractedAt: now}); err != nil {
		t.Fatalf("SaveEntry u2 specials: %v", err)
	}
	socialCandidates, err := store.LoadRecommendationSocialCandidates(ctx, u1.ID)
	if err != nil || len(socialCandidates) != 2 {
		t.Fatalf("LoadRecommendationSocialCandidates: %+v err=%v, want the main show and the movie", socialCandidates, err)
	}
	if _, err := store.pool.Exec(ctx, `
		insert into public.recommendation_events (user_id, event_type, media_type, tmdb_id, created_at)
		select $1::uuid, 'not_interested', 'movie'::public.media_type, 990004, $2::timestamptz - interval '1 day'
		union all
		select $1::uuid, 'impression', 'movie'::public.media_type, 990002, $2::timestamptz from generate_series(1, 600)
	`, u1.ID, now); err != nil {
		t.Fatalf("insert recommendation events: %v", err)
	}
	signals, err := store.LoadRecentRecommendationEvents(ctx, u1.ID, now.Add(-48*time.Hour))
	if err != nil || len(signals) != 501 || !slices.ContainsFunc(signals, func(signal recommendations.RecommendationEventSignal) bool {
		return signal.EventType == "not_interested"
	}) {
		t.Fatalf("LoadRecentRecommendationEvents: %d events err=%v, want the rejection and 500 impressions", len(signals), err)
	}
	if _, err := store.RecommendationFollowFingerprint(ctx, u1.ID); err != nil {
		t.Fatalf("RecommendationFollowFingerprint: %v", err)
	}
	section := "personal"
	rank1 := 1
	reqID := "11111111-1111-4111-8111-111111111111"
	if err := store.SaveRecommendationEventsBatch(ctx, u1.ID, []recommendations.RecommendationEvent{
		{EventType: "impression", MediaType: "movie", MediaVariant: "main", TMDBID: 990002, Section: &section, Rank: &rank1, RequestID: &reqID, Metadata: map[string]any{}},
	}); err != nil {
		t.Fatalf("SaveRecommendationEventsBatch: %v", err)
	}
	cacheItems := []recommendations.CacheItem{
		{
			Section:     "personal",
			Rank:        1,
			Score:       0.95,
			SourceCount: 2,
			Response: recommendations.RecommendationItem{
				ID:         990002,
				MediaType:  "movie",
				Title:      "Smoke Movie",
				GenreNames: []string{"Action", "Drama"},
				Reason:     "Matches your taste",
			},
		},
	}
	var rebuilds sync.WaitGroup
	for range 4 {
		rebuilds.Go(func() {
			for range 10 {
				if err := store.ReplaceRecommendationCache(ctx, u1.ID, now, now.Add(time.Hour), "tf", "ff", cacheItems); err != nil {
					t.Errorf("concurrent ReplaceRecommendationCache: %v", err)
				}
			}
		})
	}
	rebuilds.Wait()
	pItems, fItems, err := store.FindAllRecommendationItems(ctx, u1.ID)
	if err != nil || len(pItems) != 1 || len(fItems) != 0 {
		t.Fatalf("FindAllRecommendationItems: p=%d f=%d err=%v", len(pItems), len(fItems), err)
	}

	// 8. SEO sitemap batch & list queries
	if _, _, _, _, _, err := store.CountSitemapIndexCtx(ctx); err != nil {
		t.Fatalf("CountSitemapIndexCtx: %v", err)
	}
	if _, err := store.ListSitemapMediaCtx(ctx, "movie", 50, 0); err != nil {
		t.Fatalf("ListSitemapMediaCtx: %v", err)
	}
	if _, err := store.ListSitemapUsersCtx(ctx, 50, 0); err != nil {
		t.Fatalf("ListSitemapUsersCtx: %v", err)
	}
	if _, err := store.ListSitemapReviewsCtx(ctx, 50, 0); err != nil {
		t.Fatalf("ListSitemapReviewsCtx: %v", err)
	}
	if _, err := store.ListSitemapCollectionsCtx(ctx, 50, 0); err != nil {
		t.Fatalf("ListSitemapCollectionsCtx: %v", err)
	}
	if _, err := store.ListPopularMedia(ctx, "movie", 10); err != nil {
		t.Fatalf("ListPopularMedia: %v", err)
	}
	if _, err := store.ListRecentSitemapReviews(ctx, 10); err != nil {
		t.Fatalf("ListRecentSitemapReviews: %v", err)
	}

	// 9. Admin stats + reports + moderation warning CTE
	if _, err := store.AdminStats(ctx, admin.StatsWindow{Period: "7d", Interval: "7 days"}); err != nil {
		t.Fatalf("AdminStats: %v", err)
	}
	if groups, _, err := store.ListReportGroupsWithCount(ctx, nil, nil, 20, 0); err != nil {
		t.Fatalf("ListReportGroupsWithCount: %v", err)
	} else if _, err := store.BatchListReportEntries(ctx, groups); err != nil {
		t.Fatalf("BatchListReportEntries: %v", err)
	}
	if _, err := store.BatchListReportEntries(ctx, []admin.ReportGroup{{TargetType: "review", TargetID: rev.ID}}); err != nil {
		t.Fatalf("BatchListReportEntries for a review: %v", err)
	}
	if _, err := store.pool.Exec(ctx, `
		insert into private.reports (reporter_id, target_type, review_id, reason, status)
		values ($1::uuid, 'review', $3::uuid, 'smoke', 'actioned'), ($2::uuid, 'review', $3::uuid, 'smoke', 'open')
	`, u1.ID, u2.ID, rev.ID); err != nil {
		t.Fatalf("insert reports: %v", err)
	}
	for _, step := range []struct{ groupStatus, newStatus, reports string }{
		{"open", "reviewed", "actioned,reviewed"},
		{"actioned", "dismissed", "dismissed,dismissed"},
	} {
		groups, _, err := store.ListReportGroupsWithCount(ctx, nil, new("review"), 20, 0)
		index := slices.IndexFunc(groups, func(group admin.ReportGroup) bool { return group.TargetID == rev.ID })
		if err != nil || index < 0 || groups[index].Status != step.groupStatus {
			t.Fatalf("ListReportGroupsWithCount: %+v err=%v, want the review group %q", groups, err, step.groupStatus)
		}
		if err := store.UpdateReportGroupStatus(ctx, "review", rev.ID, step.newStatus); err != nil {
			t.Fatalf("UpdateReportGroupStatus: %v", err)
		}
		var statuses string
		if err := store.pool.QueryRow(ctx, `select string_agg(status, ',' order by status) from private.reports where review_id = $1::uuid`, rev.ID).Scan(&statuses); err != nil || statuses != step.reports {
			t.Fatalf("report statuses = %q err=%v, want %q", statuses, err, step.reports)
		}
	}
	if err := store.RecordAdminAudit(ctx, admin.AuditEvent{ActorID: u2.ID, ActorRole: "admin", ActionType: "smoke", TargetType: "system", Reason: "smoke", Metadata: map[string]string{}}); err != nil {
		t.Fatalf("RecordAdminAudit without a target: %v", err)
	}
	t.Cleanup(func() {
		_, _ = store.pool.Exec(context.Background(), `delete from private.admin_audit_log where action_type = 'smoke'`)
	})
	if target, err := store.ResolveReportTarget(ctx, "review", rev.ID); err != nil || target.Media.MediaVariant != "main" {
		t.Fatalf("ResolveReportTarget: %+v err=%v", target, err)
	}
	wCount, err := store.CreateModerationWarning(ctx, moderation.Warning{
		UserID:         u1.ID,
		IssuedBy:       u2.ID,
		SourceType:     "review",
		SourceReviewID: &rev.ID,
		Reason:         "Smoke test warning",
	})
	if err != nil || wCount != 1 {
		t.Fatalf("CreateModerationWarning: count=%d err=%v", wCount, err)
	}

	// 10. Verify private.calendar_feeds grants + quacktrack_app RLS policy exist.
	var hasPolicy, hasPriv bool
	if err := store.pool.QueryRow(ctx, `
		select
			exists (
				select 1 from pg_policies
				where schemaname = 'private'
					and tablename = 'calendar_feeds'
					and policyname = 'calendar_feeds_quacktrack_app_all'
			),
			has_table_privilege('quacktrack_app', 'private.calendar_feeds', 'SELECT,INSERT,UPDATE,DELETE')
	`).Scan(&hasPolicy, &hasPriv); err != nil || !hasPolicy || !hasPriv {
		t.Fatalf("calendar_feeds RLS/grants check: hasPolicy=%v hasPriv=%v err=%v", hasPolicy, hasPriv, err)
	}

	// 11. Suspensions end, and staff previews fit the notifications column.
	if _, err := store.SuspendAdminUser(ctx, admin.UserRestriction{UserID: u1.ID, ActorID: u2.ID, Reason: "smoke", Until: now.Add(time.Hour)}); err != nil {
		t.Fatalf("SuspendAdminUser: %v", err)
	}
	for _, step := range []struct {
		now  time.Time
		want string
	}{{now, "suspended"}, {now.Add(time.Hour), "active"}} {
		if _, err := store.LiftExpiredSuspensions(ctx, step.now); err != nil {
			t.Fatalf("LiftExpiredSuspensions: %v", err)
		}
		if user, err := store.FindUserByID(ctx, u1.ID); err != nil || user.AccountStatus != step.want {
			t.Fatalf("account status = %q err=%v, want %q", user.AccountStatus, err, step.want)
		}
	}
	if err := store.CreateAdminAccountNotification(ctx, u1.ID, "account_warning", moderation.Preview(strings.Repeat("ب", 500))); err != nil {
		t.Fatalf("CreateAdminAccountNotification with a long reason: %v", err)
	}
	if target, ok, err := store.FindReviewModerationTarget(ctx, rev.ID); err != nil || !ok || target.Role != "user" {
		t.Fatalf("FindReviewModerationTarget: target=%+v ok=%v err=%v", target, ok, err)
	}

	// A staff deletion is saved whole or not at all, and an automatic suspension
	// never softens a stricter restriction.
	smokeErr := errors.New("smoke")
	staffDelete := func(fail error) error {
		return store.ModerationTx(ctx, func(tx moderation.Tx) error {
			if deleted, err := tx.DeleteReview(ctx, u2.ID, rev.ID, new("smoke")); err != nil || !deleted {
				t.Fatalf("DeleteReview: deleted=%v err=%v", deleted, err)
			}
			if err := tx.CreateDeletionNotification(ctx, moderation.Notification{RecipientID: u1.ID, NotificationType: "review_deleted", ReviewID: &rev.ID, Preview: "smoke"}); err != nil {
				t.Fatalf("CreateDeletionNotification: %v", err)
			}
			if count, err := tx.CreateModerationWarning(ctx, moderation.Warning{UserID: u1.ID, IssuedBy: u2.ID, SourceType: "review", SourceReviewID: &rev.ID, Reason: "smoke"}); err != nil || count != 2 {
				t.Fatalf("CreateModerationWarning: count=%d err=%v", count, err)
			}
			return fail
		})
	}
	if err := staffDelete(smokeErr); !errors.Is(err, smokeErr) {
		t.Fatalf("ModerationTx error = %v, want the callback's", err)
	}
	if err := staffDelete(nil); err != nil {
		t.Fatalf("ModerationTx after a rollback: %v", err)
	}
	restriction := admin.UserRestriction{UserID: u1.ID, ActorID: u2.ID, Reason: "smoke", Until: now.Add(48 * time.Hour)}
	autoSuspend := func(until time.Time, want bool) {
		t.Helper()
		if err := store.ModerationTx(ctx, func(tx moderation.Tx) error {
			suspended, err := tx.SuspendUserForModeration(ctx, moderation.Restriction{UserID: u1.ID, ActorID: u2.ID, Reason: "auto", Until: until})
			if err == nil && suspended != want {
				t.Fatalf("SuspendUserForModeration(%v) = %v, want %v", until, suspended, want)
			}
			return err
		}); err != nil {
			t.Fatalf("SuspendUserForModeration: %v", err)
		}
	}
	autoSuspend(now.Add(24*time.Hour), true)
	if _, err := store.SuspendAdminUser(ctx, restriction); err != nil {
		t.Fatalf("SuspendAdminUser: %v", err)
	}
	autoSuspend(now.Add(24*time.Hour), false)
	autoSuspend(now.Add(72*time.Hour), true)
	if _, err := store.BanAdminUser(ctx, restriction); err != nil {
		t.Fatalf("BanAdminUser: %v", err)
	}
	autoSuspend(now.Add(72*time.Hour), false)
	for deadline, want := range map[time.Time]bool{now: false, restriction.Until: true} {
		if expired, err := store.IsPastBanDeadline(ctx, u1.ID, deadline); err != nil || expired != want {
			t.Fatalf("IsPastBanDeadline(%v) = %v, %v, want %v", deadline, expired, err, want)
		}
	}
	if target, ok, err := store.FindAdminTargetUser(ctx, u1.ID); err != nil || !ok || target.AccountStatus != "banned" {
		t.Fatalf("FindAdminTargetUser: %+v ok=%v err=%v", target, ok, err)
	}

	var passwordDated bool
	if _, err := store.pool.Exec(ctx, `update private.user_credentials set password_updated_at = now() - interval '1 day' where user_id = $1::uuid`, u1.ID); err != nil {
		t.Fatalf("backdate password: %v", err)
	}
	if err := store.UpsertCredential(ctx, app.Credential{UserID: u1.ID, PasswordHash: "{qt-sha256-bcrypt}$2a$10$dummyhash2"}); err != nil {
		t.Fatalf("UpsertCredential: %v", err)
	}
	if err := store.pool.QueryRow(ctx, `select password_updated_at > now() - interval '1 hour' from private.user_credentials where user_id = $1::uuid`, u1.ID).Scan(&passwordDated); err != nil || !passwordDated {
		t.Fatalf("password_updated_at moved = %v err=%v, want true", passwordDated, err)
	}

	// 12. A user can be deleted after someone else replied to their comment.
	var postID, parentID, replyID string
	if err := store.pool.QueryRow(ctx, `insert into public.posts (user_id, body) values ($1::uuid, 'smoke') returning id::text`, u2.ID).Scan(&postID); err != nil {
		t.Fatalf("insert post: %v", err)
	}
	insertComment := `insert into public.comments (author_id, target_type, post_id, parent_comment_id, body) values ($1::uuid, 'post', $2::uuid, $3::uuid, 'smoke') returning id::text`
	if err := store.pool.QueryRow(ctx, insertComment, u1.ID, postID, nil).Scan(&parentID); err != nil {
		t.Fatalf("insert comment: %v", err)
	}
	if err := store.pool.QueryRow(ctx, insertComment, u2.ID, postID, parentID).Scan(&replyID); err != nil {
		t.Fatalf("insert reply: %v", err)
	}
	if _, err := store.pool.Exec(ctx, `update public.posts set media_id = $2::uuid where id = $1::uuid`, postID, specialsMedia.ID); err != nil {
		t.Fatalf("attach specials to post: %v", err)
	}
	for targetType, targetID := range map[string]string{"post": postID, "comment": replyID} {
		if target, err := store.ResolveReportTarget(ctx, targetType, targetID); err != nil || target.Media == nil || target.Media.MediaVariant != "specials" {
			t.Fatalf("ResolveReportTarget(%s): %+v err=%v, want specials media", targetType, target, err)
		}
	}
	if err := store.DeleteUser(ctx, u1.ID); err != nil {
		t.Fatalf("DeleteUser with a reply from someone else: %v", err)
	}

	// 13. Only published announcements inside their window are active, newest first.
	t.Cleanup(func() {
		_, _ = store.pool.Exec(context.Background(), `delete from public.announcements where title like 'smoke-%'`)
	})
	if _, err := store.pool.Exec(ctx, `
		insert into public.announcements (title, body, placements, status, starts_at, expires_at, published_at, unpublished_at)
		values
			('smoke-older', 'b', '{home}', 'published', $1::timestamptz - interval '2 hours', null, $1::timestamptz - interval '2 hours', null),
			('smoke-newer', 'b', '{home,social}', 'published', null, $1::timestamptz + interval '1 second', $1::timestamptz - interval '1 hour', null),
			('smoke-draft', 'b', '{home}', 'draft', null, null, null, null),
			('smoke-future', 'b', '{home}', 'published', $1::timestamptz + interval '1 hour', null, $1::timestamptz, null),
			('smoke-expired', 'b', '{home}', 'published', null, $1::timestamptz, $1::timestamptz, null),
			('smoke-unpublished', 'b', '{home}', 'published', null, null, $1::timestamptz, $1::timestamptz),
			('smoke-social', 'b', '{social}', 'published', null, null, $1::timestamptz, null),
			('smoke-scheduled-due', 'b', '{home}', 'scheduled', $1::timestamptz - interval '90 minutes', null, null, null),
			('smoke-scheduled-later', 'b', '{home}', 'scheduled', $1::timestamptz + interval '1 hour', null, null, null),
			('smoke-scheduled-undated', 'b', '{home}', 'scheduled', null, null, null, null)
	`, now); err != nil {
		t.Fatalf("insert announcements: %v", err)
	}
	active, err := store.ListActiveAnnouncements(ctx, "home", now)
	if err != nil {
		t.Fatalf("ListActiveAnnouncements: %v", err)
	}
	titles := []string{}
	for _, item := range active {
		if strings.HasPrefix(item.Title, "smoke-") {
			titles = append(titles, item.Title)
		}
	}
	if want := []string{"smoke-newer", "smoke-scheduled-due", "smoke-older"}; !slices.Equal(titles, want) {
		t.Fatalf("active announcements = %v, want %v", titles, want)
	}

	// 14. Choosing a status while creating or editing sets the same dates as the buttons.
	created, err := store.CreateAnnouncement(ctx, u2.ID, announcements.Input{Title: new("smoke-created"), Body: new("b"), Placements: []string{"home"}, Status: new("published")})
	if err != nil || created.PublishedAt == nil {
		t.Fatalf("CreateAnnouncement: %+v err=%v, want a publish date", created, err)
	}
	for _, status := range []string{"published", "scheduled"} {
		if _, _, err := store.UpdateAnnouncementStatus(ctx, u2.ID, created.ID, "unpublished", now); err != nil {
			t.Fatalf("UpdateAnnouncementStatus: %v", err)
		}
		edited, _, err := store.UpdateAnnouncement(ctx, u2.ID, created.ID, announcements.Input{Status: &status, StartsAt: &now})
		if err != nil || edited.Status != status || edited.PublishedAt == nil || edited.UnpublishedAt != nil {
			t.Fatalf("UpdateAnnouncement(%s): %+v err=%v", status, edited, err)
		}
	}
	if edited, _, err := store.UpdateAnnouncement(ctx, u2.ID, created.ID, announcements.Input{Title: new("smoke-renamed")}); err != nil || edited.StartsAt == nil {
		t.Fatalf("UpdateAnnouncement of a scheduled one: %+v err=%v, want its start time kept", edited, err)
	}
}
