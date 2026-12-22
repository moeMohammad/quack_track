package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"quacktrack/backend/internal/library"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Store) FindEntry(ctx context.Context, userID string, mediaID string) (library.Entry, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, user_id::text, media_id::text, status::text, score::float8,
			is_favorite, favorited_at, started_at, completed_at, last_interacted_at, created_at, updated_at
		from public.library_entries
		where user_id = $1::uuid
			and media_id = $2::uuid
		limit 1
	`, userID, mediaID)
	entry, err := scanLibraryEntry(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return library.Entry{}, false, nil
	}
	if err != nil {
		return library.Entry{}, false, err
	}
	return entry, true, nil
}

func (s *Store) ListEntries(ctx context.Context, userID string, status string) ([]library.Entry, error) {
	var rows pgx.Rows
	var err error
	if status == "" {
		rows, err = s.pool.Query(ctx, `
			select id::text, user_id::text, media_id::text, status::text, score::float8,
				is_favorite, favorited_at, started_at, completed_at, last_interacted_at, created_at, updated_at
			from public.library_entries
			where user_id = $1::uuid
			order by last_interacted_at desc, id desc
		`, userID)
	} else {
		rows, err = s.pool.Query(ctx, `
			select id::text, user_id::text, media_id::text, status::text, score::float8,
				is_favorite, favorited_at, started_at, completed_at, last_interacted_at, created_at, updated_at
			from public.library_entries
			where user_id = $1::uuid
				and status = $2::public.library_status
			order by last_interacted_at desc, id desc
		`, userID, status)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := []library.Entry{}
	for rows.Next() {
		entry, err := scanLibraryEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *Store) SaveEntry(ctx context.Context, entry library.Entry) (library.Entry, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.library_entries (
			user_id, media_id, status, score, is_favorite, favorited_at,
			started_at, completed_at, last_interacted_at
		)
		values (
			$1::uuid, $2::uuid, $3::public.library_status, $4, $5, $6, $7, $8, $9
		)
		on conflict (user_id, media_id)
		do update set
			status = excluded.status,
			score = excluded.score,
			is_favorite = excluded.is_favorite,
			favorited_at = excluded.favorited_at,
			started_at = excluded.started_at,
			completed_at = excluded.completed_at,
			last_interacted_at = excluded.last_interacted_at,
			updated_at = now()
		returning id::text, user_id::text, media_id::text, status::text, score::float8,
			is_favorite, favorited_at, started_at, completed_at, last_interacted_at, created_at, updated_at
	`, entry.UserID, entry.MediaID, entry.Status, entry.Score, entry.Favorite, entry.FavoritedAt, entry.StartedAt, entry.CompletedAt, entry.LastInteractedAt)
	return scanLibraryEntry(row)
}

func (s *Store) DeleteEntry(ctx context.Context, userID string, mediaID string) error {
	_, err := s.pool.Exec(ctx, `
		delete from public.library_entries
		where user_id = $1::uuid
			and media_id = $2::uuid
	`, userID, mediaID)
	return err
}

func (s *Store) ListFollowingStatuses(ctx context.Context, viewerID string, mediaType string, tmdbID int64, variant string, limit int) ([]library.FollowingStatusResponse, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		select u.id::text, u.username, u.avatar_url, le.status::text
		from public.follows f
		join public.users u on u.id = f.followee_id
		join public.library_entries le on le.user_id = f.followee_id
		join public.media m on m.id = le.media_id
		where f.follower_id = $1::uuid
			and u.is_active = true
			and u.account_status = 'active'::public.account_status
			and u.profile_visibility = 'public'::public.content_visibility
			and m.media_type = $2::public.media_type
			and m.tmdb_id = $3
			and m.media_variant = $4::public.media_variant
		order by le.last_interacted_at desc, lower(u.username) asc
		limit $5
	`, viewerID, mediaType, tmdbID, variant, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []library.FollowingStatusResponse{}
	for rows.Next() {
		var item library.FollowingStatusResponse
		if err := rows.Scan(&item.UserID, &item.Username, &item.AvatarURL, &item.Status); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) FindEpisodeProgress(ctx context.Context, libraryEntryID string, seasonNumber int) ([]library.EpisodeProgress, error) {
	rows, err := s.pool.Query(ctx, `
		select id::text, library_entry_id::text, season_number, episode_number,
			watched, watch_count, first_watched_at, last_watched_at, created_at, updated_at
		from public.episode_progress
		where library_entry_id = $1::uuid
			and season_number = $2
		order by episode_number asc
	`, libraryEntryID, seasonNumber)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	progress := []library.EpisodeProgress{}
	for rows.Next() {
		row, err := scanEpisodeProgress(rows)
		if err != nil {
			return nil, err
		}
		progress = append(progress, row)
	}
	return progress, rows.Err()
}

func (s *Store) FindEpisodeProgressEntry(ctx context.Context, libraryEntryID string, seasonNumber int, episodeNumber int) (library.EpisodeProgress, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, library_entry_id::text, season_number, episode_number,
			watched, watch_count, first_watched_at, last_watched_at, created_at, updated_at
		from public.episode_progress
		where library_entry_id = $1::uuid
			and season_number = $2
			and episode_number = $3
		limit 1
	`, libraryEntryID, seasonNumber, episodeNumber)
	progress, err := scanEpisodeProgress(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return library.EpisodeProgress{}, false, nil
	}
	if err != nil {
		return library.EpisodeProgress{}, false, err
	}
	return progress, true, nil
}

func (s *Store) FindLastWatchedEpisode(ctx context.Context, libraryEntryID string) (library.EpisodeProgress, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, library_entry_id::text, season_number, episode_number,
			watched, watch_count, first_watched_at, last_watched_at, created_at, updated_at
		from public.episode_progress
		where library_entry_id = $1::uuid
			and watched = true
		order by season_number desc, episode_number desc
		limit 1
	`, libraryEntryID)
	progress, err := scanEpisodeProgress(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return library.EpisodeProgress{}, false, nil
	}
	if err != nil {
		return library.EpisodeProgress{}, false, err
	}
	return progress, true, nil
}

func (s *Store) CountWatchedEpisodes(ctx context.Context, libraryEntryID string) (int, error) {
	row := s.pool.QueryRow(ctx, `
		select count(*)::int
		from public.episode_progress
		where library_entry_id = $1::uuid
			and watched = true
	`, libraryEntryID)
	var count int
	if err := row.Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) SaveEpisodeProgress(ctx context.Context, progress library.EpisodeProgress) (library.EpisodeProgress, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.episode_progress (
			library_entry_id, season_number, episode_number, watched, watch_count,
			first_watched_at, last_watched_at
		)
		values ($1::uuid, $2, $3, $4, $5, $6, $7)
		on conflict (library_entry_id, season_number, episode_number)
		do update set
			watched = excluded.watched,
			watch_count = excluded.watch_count,
			first_watched_at = excluded.first_watched_at,
			last_watched_at = excluded.last_watched_at,
			updated_at = now()
		returning id::text, library_entry_id::text, season_number, episode_number,
			watched, watch_count, first_watched_at, last_watched_at, created_at, updated_at
	`, progress.LibraryEntryID, progress.SeasonNumber, progress.EpisodeNumber, progress.Watched, progress.WatchCount, progress.FirstWatchedAt, progress.LastWatchedAt)
	return scanEpisodeProgress(row)
}

func (s *Store) FindSeasonProgressForEntry(ctx context.Context, libraryEntryID string) ([]library.SeasonProgress, error) {
	rows, err := s.pool.Query(ctx, `
		select id::text, library_entry_id::text, season_number, watched_episode_count,
			total_episode_count, is_completed, last_watched_episode_number,
			first_watched_at, last_watched_at, started_at_override, completed_at_override,
			status::text, score::float8, rewatches, created_at, updated_at
		from public.season_progress
		where library_entry_id = $1::uuid
		order by season_number asc
	`, libraryEntryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	seasons := []library.SeasonProgress{}
	for rows.Next() {
		season, err := scanSeasonProgress(rows)
		if err != nil {
			return nil, err
		}
		seasons = append(seasons, season)
	}
	return seasons, rows.Err()
}

func (s *Store) FindSeasonProgress(ctx context.Context, libraryEntryID string, seasonNumber int) (library.SeasonProgress, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, library_entry_id::text, season_number, watched_episode_count,
			total_episode_count, is_completed, last_watched_episode_number,
			first_watched_at, last_watched_at, started_at_override, completed_at_override,
			status::text, score::float8, rewatches, created_at, updated_at
		from public.season_progress
		where library_entry_id = $1::uuid
			and season_number = $2
		limit 1
	`, libraryEntryID, seasonNumber)
	season, err := scanSeasonProgress(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return library.SeasonProgress{}, false, nil
	}
	if err != nil {
		return library.SeasonProgress{}, false, err
	}
	return season, true, nil
}

func (s *Store) SaveSeasonProgress(ctx context.Context, progress library.SeasonProgress) (library.SeasonProgress, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.season_progress (
			library_entry_id, season_number, watched_episode_count, total_episode_count,
			is_completed, last_watched_episode_number, first_watched_at, last_watched_at,
			started_at_override, completed_at_override, status, score, rewatches
		)
		values (
			$1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11::public.library_status, $12, $13
		)
		on conflict (library_entry_id, season_number)
		do update set
			watched_episode_count = excluded.watched_episode_count,
			total_episode_count = excluded.total_episode_count,
			is_completed = excluded.is_completed,
			last_watched_episode_number = excluded.last_watched_episode_number,
			first_watched_at = excluded.first_watched_at,
			last_watched_at = excluded.last_watched_at,
			started_at_override = excluded.started_at_override,
			completed_at_override = excluded.completed_at_override,
			status = excluded.status,
			score = excluded.score,
			rewatches = excluded.rewatches,
			updated_at = now()
		returning id::text, library_entry_id::text, season_number, watched_episode_count,
			total_episode_count, is_completed, last_watched_episode_number,
			first_watched_at, last_watched_at, started_at_override, completed_at_override,
			status::text, score::float8, rewatches, created_at, updated_at
	`, progress.LibraryEntryID, progress.SeasonNumber, progress.WatchedEpisodeCount, progress.TotalEpisodeCount, progress.Completed, progress.LastWatchedEpisodeNumber, progress.FirstWatchedAt, progress.LastWatchedAt, progress.StartedAtOverride, progress.CompletedAtOverride, nullableString(progress.Status), progress.Score, progress.Rewatches)
	return scanSeasonProgress(row)
}

func (s *Store) SaveRewatchPass(ctx context.Context, pass library.RewatchPass) (library.RewatchPass, error) {
	if strings.TrimSpace(pass.ID) != "" {
		row := s.pool.QueryRow(ctx, `
			update public.rewatch_passes
			set status = $2::public.rewatch_status,
				completed_at = $3,
				updated_at = now()
			where id = $1::uuid
			returning id::text, library_entry_id::text, media_type::text, scope::text,
				season_number, status::text, started_at, completed_at, created_at, updated_at
		`, pass.ID, pass.Status, pass.CompletedAt)
		return scanRewatchPass(row)
	}
	row := s.pool.QueryRow(ctx, `
		insert into public.rewatch_passes (
			library_entry_id, media_type, scope, season_number, status, started_at, completed_at
		)
		values (
			$1::uuid, $2::public.media_type, $3::public.rewatch_scope, $4, $5::public.rewatch_status, $6, $7
		)
		returning id::text, library_entry_id::text, media_type::text, scope::text,
			season_number, status::text, started_at, completed_at, created_at, updated_at
	`, pass.LibraryEntryID, pass.MediaType, pass.Scope, pass.SeasonNumber, pass.Status, pass.StartedAt, pass.CompletedAt)
	return scanRewatchPass(row)
}

func (s *Store) CountMovieRewatches(ctx context.Context, libraryEntryID string) (int, error) {
	row := s.pool.QueryRow(ctx, `
		select count(*)::int
		from public.rewatch_passes
		where library_entry_id = $1::uuid
			and scope = 'movie'::public.rewatch_scope
			and status = 'completed'::public.rewatch_status
	`, libraryEntryID)
	var count int
	if err := row.Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) FindActiveSeasonRewatch(ctx context.Context, libraryEntryID string, seasonNumber int) (library.RewatchPass, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, library_entry_id::text, media_type::text, scope::text,
			season_number, status::text, started_at, completed_at, created_at, updated_at
		from public.rewatch_passes
		where library_entry_id = $1::uuid
			and scope = 'season'::public.rewatch_scope
			and status = 'active'::public.rewatch_status
			and season_number = $2
		order by started_at desc
		limit 1
	`, libraryEntryID, seasonNumber)
	pass, err := scanRewatchPass(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return library.RewatchPass{}, false, nil
	}
	if err != nil {
		return library.RewatchPass{}, false, err
	}
	return pass, true, nil
}

func (s *Store) CountSeasonRewatches(ctx context.Context, libraryEntryID string, seasonNumber int) (int, error) {
	row := s.pool.QueryRow(ctx, `
		select count(*)::int
		from public.rewatch_passes
		where library_entry_id = $1::uuid
			and scope = 'season'::public.rewatch_scope
			and status = 'completed'::public.rewatch_status
			and season_number = $2
	`, libraryEntryID, seasonNumber)
	var count int
	if err := row.Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) CountShowRewatches(ctx context.Context, libraryEntryID string) (int, error) {
	row := s.pool.QueryRow(ctx, `
		select count(*)::int
		from public.rewatch_passes
		where library_entry_id = $1::uuid
			and scope = 'season'::public.rewatch_scope
			and status = 'completed'::public.rewatch_status
	`, libraryEntryID)
	var count int
	if err := row.Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) FindRewatchEpisodeProgress(ctx context.Context, rewatchPassID string, seasonNumber int) ([]library.RewatchEpisodeProgress, error) {
	rows, err := s.pool.Query(ctx, `
		select id::text, rewatch_pass_id::text, season_number, episode_number,
			watched, watched_at, created_at, updated_at
		from public.rewatch_episode_progress
		where rewatch_pass_id = $1::uuid
			and season_number = $2
		order by episode_number asc
	`, rewatchPassID, seasonNumber)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	progress := []library.RewatchEpisodeProgress{}
	for rows.Next() {
		row, err := scanRewatchEpisodeProgress(rows)
		if err != nil {
			return nil, err
		}
		progress = append(progress, row)
	}
	return progress, rows.Err()
}

func (s *Store) FindRewatchEpisodeProgressEntry(ctx context.Context, rewatchPassID string, seasonNumber int, episodeNumber int) (library.RewatchEpisodeProgress, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, rewatch_pass_id::text, season_number, episode_number,
			watched, watched_at, created_at, updated_at
		from public.rewatch_episode_progress
		where rewatch_pass_id = $1::uuid
			and season_number = $2
			and episode_number = $3
		limit 1
	`, rewatchPassID, seasonNumber, episodeNumber)
	progress, err := scanRewatchEpisodeProgress(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return library.RewatchEpisodeProgress{}, false, nil
	}
	if err != nil {
		return library.RewatchEpisodeProgress{}, false, err
	}
	return progress, true, nil
}

func (s *Store) SaveRewatchEpisodeProgress(ctx context.Context, progress library.RewatchEpisodeProgress) (library.RewatchEpisodeProgress, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.rewatch_episode_progress (
			rewatch_pass_id, season_number, episode_number, watched, watched_at
		)
		values ($1::uuid, $2, $3, $4, $5)
		on conflict (rewatch_pass_id, season_number, episode_number)
		do update set
			watched = excluded.watched,
			watched_at = excluded.watched_at,
			updated_at = now()
		returning id::text, rewatch_pass_id::text, season_number, episode_number,
			watched, watched_at, created_at, updated_at
	`, progress.RewatchPassID, progress.SeasonNumber, progress.EpisodeNumber, progress.Watched, progress.WatchedAt)
	return scanRewatchEpisodeProgress(row)
}

func (s *Store) CreateLibraryActivity(ctx context.Context, activity library.LibraryActivity) error {
	_, err := s.pool.Exec(ctx, `
		with created_post as (
			insert into public.posts (user_id, media_id, body)
			values ($1::uuid, $2::uuid, $3)
			returning id
		)
		insert into public.activity_events (
			actor_id, activity_type, media_id, library_entry_id, post_id, metadata,
			season_number, episode_number
		)
		select $1::uuid, $4::public.activity_type, $2::uuid, $5::uuid, created_post.id, $6::jsonb, $7, $8
		from created_post
	`, activity.ActorID, activity.MediaID, activity.Body, activity.ActivityType, activity.LibraryEntryID, activity.Metadata, activity.SeasonNumber, activity.EpisodeNumber)
	return err
}

func (s *Store) UpsertEpisodeRangeActivity(ctx context.Context, activity library.LibraryActivity, since time.Time, merge func(existingEpisodes []int) (body string, metadata string, firstEpisode int)) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	// Concurrent episode toggles for the same entry/season must not race the
	// find-or-create below, or they create duplicate posts / drop episodes.
	lockKey := activity.ActorID + ":" + activity.LibraryEntryID + ":" + activity.ActivityType + ":" + strconv.Itoa(*activity.SeasonNumber)
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended($1, 0))`, lockKey); err != nil {
		return "", err
	}
	row := tx.QueryRow(ctx, `
		select id::text, post_id::text, metadata::text, episode_number
		from public.activity_events
		where actor_id = $1::uuid
			and activity_type = $2::public.activity_type
			and media_id = $3::uuid
			and library_entry_id = $4::uuid
			and season_number = $5
			and created_at >= $6
			and post_id is not null
		order by created_at desc
		limit 1
	`, activity.ActorID, activity.ActivityType, activity.MediaID, activity.LibraryEntryID, activity.SeasonNumber, since)
	var activityID, postID, metadata string
	var episodeNumber pgtype.Int4
	err = row.Scan(&activityID, &postID, &metadata, &episodeNumber)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if errors.Is(err, pgx.ErrNoRows) {
		if err := tx.QueryRow(ctx, `
			insert into public.posts (user_id, media_id, body)
			values ($1::uuid, $2::uuid, $3)
			returning id::text
		`, activity.ActorID, activity.MediaID, activity.Body).Scan(&postID); err != nil {
			return "", err
		}
		if _, err := tx.Exec(ctx, `
			insert into public.activity_events (
				actor_id, activity_type, media_id, library_entry_id, post_id, metadata,
				season_number, episode_number
			)
			values ($1::uuid, $2::public.activity_type, $3::uuid, $4::uuid, $5::uuid, $6::jsonb, $7, $8)
		`, activity.ActorID, activity.ActivityType, activity.MediaID, activity.LibraryEntryID, postID, activity.Metadata, activity.SeasonNumber, activity.EpisodeNumber); err != nil {
			return "", err
		}
		return activity.Body, tx.Commit(ctx)
	}
	var fallback *int
	if episodeNumber.Valid {
		value := int(episodeNumber.Int32)
		fallback = &value
	}
	body, mergedMetadata, firstEpisode := merge(postgresEpisodeNumbersFromMetadata(metadata, fallback))
	if _, err := tx.Exec(ctx, `
		update public.posts
		set body = $2,
			updated_at = now()
		where id = $1::uuid
			and deleted_at is null
	`, postID, body); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `
		update public.activity_events
		set episode_number = $2,
			metadata = $3::jsonb
		where id = $1::uuid
	`, activityID, firstEpisode, mergedMetadata); err != nil {
		return "", err
	}
	return body, tx.Commit(ctx)
}

func postgresEpisodeNumbersFromMetadata(metadata string, fallback *int) []int {
	var parsed struct {
		EpisodeNumbers []int `json:"episodeNumbers"`
	}
	if strings.TrimSpace(metadata) != "" {
		if err := json.Unmarshal([]byte(metadata), &parsed); err == nil && len(parsed.EpisodeNumbers) > 0 {
			values := append([]int(nil), parsed.EpisodeNumbers...)
			sort.Ints(values)
			out := values[:0]
			last := 0
			for _, value := range values {
				if value <= 0 || (len(out) > 0 && value == last) {
					continue
				}
				out = append(out, value)
				last = value
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	if fallback == nil {
		return nil
	}
	return []int{*fallback}
}

func scanLibraryEntry(row rowScanner) (library.Entry, error) {
	var entry library.Entry
	var favoritedAt pgtype.Timestamptz
	var startedAt pgtype.Timestamptz
	var completedAt pgtype.Timestamptz
	var lastInteractedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	var updatedAt pgtype.Timestamptz
	err := row.Scan(
		&entry.ID,
		&entry.UserID,
		&entry.MediaID,
		&entry.Status,
		&entry.Score,
		&entry.Favorite,
		&favoritedAt,
		&startedAt,
		&completedAt,
		&lastInteractedAt,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return library.Entry{}, err
	}
	entry.FavoritedAt = timePointer(favoritedAt)
	entry.StartedAt = timePointer(startedAt)
	entry.CompletedAt = timePointer(completedAt)
	if lastInteractedAt.Valid {
		entry.LastInteractedAt = lastInteractedAt.Time
	}
	if createdAt.Valid {
		entry.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		entry.UpdatedAt = updatedAt.Time
	}
	return entry, nil
}

func scanEpisodeProgress(row rowScanner) (library.EpisodeProgress, error) {
	var progress library.EpisodeProgress
	var firstWatchedAt pgtype.Timestamptz
	var lastWatchedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	var updatedAt pgtype.Timestamptz
	err := row.Scan(
		&progress.ID,
		&progress.LibraryEntryID,
		&progress.SeasonNumber,
		&progress.EpisodeNumber,
		&progress.Watched,
		&progress.WatchCount,
		&firstWatchedAt,
		&lastWatchedAt,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return library.EpisodeProgress{}, err
	}
	progress.FirstWatchedAt = timePointer(firstWatchedAt)
	progress.LastWatchedAt = timePointer(lastWatchedAt)
	if createdAt.Valid {
		progress.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		progress.UpdatedAt = updatedAt.Time
	}
	return progress, nil
}

func scanSeasonProgress(row rowScanner) (library.SeasonProgress, error) {
	var season library.SeasonProgress
	var firstWatchedAt pgtype.Timestamptz
	var lastWatchedAt pgtype.Timestamptz
	var startedAtOverride pgtype.Timestamptz
	var completedAtOverride pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	var updatedAt pgtype.Timestamptz
	var status *string
	err := row.Scan(
		&season.ID,
		&season.LibraryEntryID,
		&season.SeasonNumber,
		&season.WatchedEpisodeCount,
		&season.TotalEpisodeCount,
		&season.Completed,
		&season.LastWatchedEpisodeNumber,
		&firstWatchedAt,
		&lastWatchedAt,
		&startedAtOverride,
		&completedAtOverride,
		&status,
		&season.Score,
		&season.Rewatches,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return library.SeasonProgress{}, err
	}
	season.FirstWatchedAt = timePointer(firstWatchedAt)
	season.LastWatchedAt = timePointer(lastWatchedAt)
	season.StartedAtOverride = timePointer(startedAtOverride)
	season.CompletedAtOverride = timePointer(completedAtOverride)
	if status != nil {
		season.Status = *status
	}
	if createdAt.Valid {
		season.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		season.UpdatedAt = updatedAt.Time
	}
	return season, nil
}

func scanRewatchPass(row rowScanner) (library.RewatchPass, error) {
	var pass library.RewatchPass
	var startedAt pgtype.Timestamptz
	var completedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	var updatedAt pgtype.Timestamptz
	err := row.Scan(
		&pass.ID,
		&pass.LibraryEntryID,
		&pass.MediaType,
		&pass.Scope,
		&pass.SeasonNumber,
		&pass.Status,
		&startedAt,
		&completedAt,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return library.RewatchPass{}, err
	}
	if startedAt.Valid {
		pass.StartedAt = startedAt.Time
	}
	pass.CompletedAt = timePointer(completedAt)
	if createdAt.Valid {
		pass.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		pass.UpdatedAt = updatedAt.Time
	}
	return pass, nil
}

func scanRewatchEpisodeProgress(row rowScanner) (library.RewatchEpisodeProgress, error) {
	var progress library.RewatchEpisodeProgress
	var watchedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	var updatedAt pgtype.Timestamptz
	err := row.Scan(
		&progress.ID,
		&progress.RewatchPassID,
		&progress.SeasonNumber,
		&progress.EpisodeNumber,
		&progress.Watched,
		&watchedAt,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return library.RewatchEpisodeProgress{}, err
	}
	progress.WatchedAt = timePointer(watchedAt)
	if createdAt.Valid {
		progress.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		progress.UpdatedAt = updatedAt.Time
	}
	return progress, nil
}
