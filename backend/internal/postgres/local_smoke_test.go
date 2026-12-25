package postgres

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"quacktrack/backend/internal/admin"
	"quacktrack/backend/internal/app"
	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/collections"
	"quacktrack/backend/internal/feed"
	"quacktrack/backend/internal/library"
	"quacktrack/backend/internal/moderation"
	"quacktrack/backend/internal/recommendations"
	"quacktrack/backend/internal/reviews"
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
	_, _ = store.pool.Exec(ctx, `delete from public.media where tmdb_id in (990001, 990002)`)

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
		MediaType:   "movie",
		Variant:     "main",
		TMDBID:      990002,
		Title:       "Smoke Movie",
		ReleaseYear: &relYear,
		ReleaseDate: &relTime,
		Rating10:    &rating,
		Genres:      []string{"Action", "Drama"},
	})
	if err != nil {
		t.Fatalf("SaveMedia movie: %v", err)
	}
	t.Cleanup(func() {
		_, _ = store.pool.Exec(context.Background(), `delete from public.media where id in ($1::uuid, $2::uuid)`, tvMedia.ID, movieMedia.ID)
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
	enrich, err := store.BatchEnrichEntries(ctx, []string{tvEntry.ID}, []string{movieEntry.ID})
	if err != nil || len(enrich.SeasonsByEntry[tvEntry.ID]) != 1 {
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
	revRows, revTotal, err := store.ListReviewPageByTarget(ctx, &u2.ID, movieMedia, reviews.ReviewTarget{TargetType: "media"}, "top", 20, 0)
	if err != nil || revTotal != 1 || len(revRows) != 1 || revRows[0].DownvoteCount != 1 {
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
	ci1.Position = 1
	ci2.Position = 0
	reordered, err := store.PersistCollectionItems(ctx, []collections.CollectionItem{ci2, ci1})
	if err != nil || len(reordered) != 2 || reordered[0].ID != ci2.ID {
		t.Fatalf("PersistCollectionItems: %+v err=%v", reordered, err)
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

	// 6. ProfileStats, NotificationCounts, ExportUserData
	stats, err := store.ProfileStats(ctx, u1.ID)
	if err != nil || stats.TotalShows != 1 || stats.TotalMovies != 1 || stats.ReviewsWritten != 1 {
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
	if _, err := store.LoadRecommendationCollaborativeCandidates(ctx, []recommendations.MediaKey{{MediaType: "tv", TMDBID: 990001}}, map[string]bool{}, 20); err != nil {
		t.Fatalf("LoadRecommendationCollaborativeCandidates: %v", err)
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
	if err := store.ReplaceRecommendationCache(ctx, u1.ID, now, now.Add(time.Hour), "tf", "ff", []recommendations.CacheItem{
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
	}); err != nil {
		t.Fatalf("ReplaceRecommendationCache: %v", err)
	}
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
	if err := store.UpdateReportGroupStatus(ctx, "review", rev.ID, "dismissed"); err != nil {
		t.Fatalf("UpdateReportGroupStatus: %v", err)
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
			('smoke-social', 'b', '{social}', 'published', null, null, $1::timestamptz, null)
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
	if !slices.Equal(titles, []string{"smoke-newer", "smoke-older"}) {
		t.Fatalf("active announcements = %v, want smoke-newer then smoke-older", titles)
	}
}
