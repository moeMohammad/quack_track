package postgres

import (
	"context"
	"quacktrack/backend/internal/library"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Store) CountEntriesByStatus(ctx context.Context, userID string, mediaType string) (library.LibraryStatusCountsResponse, error) {
	rows, err := s.pool.Query(ctx, `
		select le.status::text, count(*)::bigint
		from public.library_entries le
		join public.media m on m.id = le.media_id
		where le.user_id = $1::uuid
			and m.media_type = $2::public.media_type
		group by le.status
	`, userID, mediaType)
	if err != nil {
		return library.LibraryStatusCountsResponse{}, err
	}
	defer rows.Close()

	var counts library.LibraryStatusCountsResponse
	for rows.Next() {
		var status string
		var count int64
		if err := rows.Scan(&status, &count); err != nil {
			return library.LibraryStatusCountsResponse{}, err
		}
		switch status {
		case "watching":
			counts.Watching = count
		case "completed":
			counts.Completed = count
		case "planning":
			counts.Planning = count
		case "paused":
			counts.Paused = count
		case "dropped":
			counts.Dropped = count
		}
	}
	if err := rows.Err(); err != nil {
		return library.LibraryStatusCountsResponse{}, err
	}
	counts.All = counts.Watching + counts.Completed + counts.Planning + counts.Paused + counts.Dropped
	return counts, nil
}

const entryWithMediaSelectSQL = `
	select
		le.id::text, le.user_id::text, le.media_id::text, le.status::text, le.score::float8,
		le.is_favorite, le.favorited_at, le.started_at, le.completed_at, le.last_interacted_at,
		le.created_at, le.updated_at,
		m.id::text, m.media_type::text, m.tmdb_id, m.media_variant::text,
		m.parent_media_id::text, m.variant_season_number, m.title,
		m.release_date::text, m.release_year, m.poster_path, m.backdrop_path,
		m.rating_10::float8, m.genres
`

func (s *Store) ListEntriesWithMedia(ctx context.Context, userID string, mediaType string, status string, inProgressOnly bool) ([]library.EntryWithMedia, error) {
	query := entryWithMediaSelectSQL + `
		from public.library_entries le
		join public.media m on m.id = le.media_id
		where le.user_id = $1::uuid
	`
	args := []any{userID}
	argIndex := 2
	if mediaType != "" {
		query += ` and m.media_type = $` + strconv.Itoa(argIndex) + `::public.media_type`
		args = append(args, mediaType)
		argIndex++
	}
	if status != "" {
		query += ` and le.status = $` + strconv.Itoa(argIndex) + `::public.library_status`
		args = append(args, status)
		argIndex++
	}
	if inProgressOnly {
		query += ` and (
			le.status = 'watching'::public.library_status
			or exists (
				select 1
				from public.rewatch_passes rp
				where rp.library_entry_id = le.id
					and rp.scope = 'season'::public.rewatch_scope
					and rp.status = 'active'::public.rewatch_status
			)
		)`
	}
	query += ` order by le.last_interacted_at desc nulls last, m.tmdb_id desc`

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []library.EntryWithMedia{}
	for rows.Next() {
		item, err := scanEntryWithMedia(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) PageEntriesWithMedia(ctx context.Context, userID string, mediaType string, status string, sortField string, direction string, limit int, offset int) ([]library.EntryWithMedia, int64, error) {
	dir := "desc"
	if direction == "asc" {
		dir = "asc"
	}
	var orderExpr string
	switch sortField {
	case "release":
		orderExpr = "m.release_date " + dir + " nulls last"
	case "watched":
		orderExpr = "(case when le.status = 'completed'::public.library_status then le.completed_at else le.started_at end) " + dir + " nulls last"
	case "rating":
		orderExpr = "le.score " + dir + " nulls last"
	default:
		orderExpr = "le.last_interacted_at " + dir + " nulls last"
	}

	rows, err := s.pool.Query(ctx, entryWithMediaSelectSQL+`,
			count(*) over()::bigint as total_count
		from public.library_entries le
		join public.media m on m.id = le.media_id
		where le.user_id = $1::uuid
			and m.media_type = $2::public.media_type
			and le.status = $3::public.library_status
		order by `+orderExpr+`, le.last_interacted_at desc nulls last, m.tmdb_id desc
		limit $4 offset $5
	`, userID, mediaType, status, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []library.EntryWithMedia{}
	var total int64
	for rows.Next() {
		item, count, err := scanEntryWithMediaAndCount(rows)
		if err != nil {
			return nil, 0, err
		}
		total = count
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(out) == 0 && offset > 0 {
		if err := s.pool.QueryRow(ctx, `
			select count(*)
			from public.library_entries le
			join public.media m on m.id = le.media_id
			where le.user_id = $1::uuid
				and m.media_type = $2::public.media_type
				and le.status = $3::public.library_status
		`, userID, mediaType, status).Scan(&total); err != nil {
			return nil, 0, err
		}
	}
	return out, total, nil
}

func (s *Store) BatchEnrichEntries(ctx context.Context, tvEntryIDs []string, movieEntryIDs []string) (library.BatchEntryEnrichment, error) {
	result := library.BatchEntryEnrichment{
		SeasonsByEntry:        map[string][]library.SeasonProgress{},
		WatchedCountsByEntry:  map[string]int{},
		MovieRewatchesByEntry: map[string]int{},
		ActiveRewatchByEntry:  map[string]library.RewatchPass{},
		RewatchEpisodesByPass: map[string][]library.RewatchEpisodeProgress{},
	}
	if len(tvEntryIDs) == 0 && len(movieEntryIDs) == 0 {
		return result, nil
	}

	var batch pgx.Batch
	hasTV := len(tvEntryIDs) > 0
	hasMovies := len(movieEntryIDs) > 0
	if hasTV {
		batch.Queue(`
			select id::text, library_entry_id::text, season_number, watched_episode_count,
				total_episode_count, is_completed, last_watched_episode_number,
				first_watched_at, last_watched_at, started_at_override, completed_at_override,
				status::text, score::float8, rewatches, created_at, updated_at
			from public.season_progress
			where library_entry_id = any($1::uuid[])
			order by library_entry_id asc, season_number asc
		`, tvEntryIDs)
		batch.Queue(`
			select library_entry_id::text, count(*)::int
			from public.episode_progress
			where library_entry_id = any($1::uuid[])
				and watched = true
			group by library_entry_id
		`, tvEntryIDs)
		batch.Queue(`
			select distinct on (library_entry_id)
				id::text, library_entry_id::text, media_type::text, scope::text,
				season_number, status::text, started_at, completed_at, created_at, updated_at
			from public.rewatch_passes
			where library_entry_id = any($1::uuid[])
				and scope = 'season'::public.rewatch_scope
				and status = 'active'::public.rewatch_status
			order by library_entry_id, started_at desc
		`, tvEntryIDs)
	}
	if hasMovies {
		batch.Queue(`
			select library_entry_id::text, count(*)::int
			from public.rewatch_passes
			where library_entry_id = any($1::uuid[])
				and scope = 'movie'::public.rewatch_scope
				and status = 'completed'::public.rewatch_status
			group by library_entry_id
		`, movieEntryIDs)
	}

	br := s.pool.SendBatch(ctx, &batch)
	var activePassIDs []string
	if hasTV {
		rows, err := br.Query()
		if err != nil {
			_ = br.Close()
			return library.BatchEntryEnrichment{}, err
		}
		for rows.Next() {
			season, err := scanSeasonProgress(rows)
			if err != nil {
				rows.Close()
				_ = br.Close()
				return library.BatchEntryEnrichment{}, err
			}
			result.SeasonsByEntry[season.LibraryEntryID] = append(result.SeasonsByEntry[season.LibraryEntryID], season)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			_ = br.Close()
			return library.BatchEntryEnrichment{}, err
		}
		rows.Close()

		rows, err = br.Query()
		if err != nil {
			_ = br.Close()
			return library.BatchEntryEnrichment{}, err
		}
		for rows.Next() {
			var entryID string
			var count int
			if err := rows.Scan(&entryID, &count); err != nil {
				rows.Close()
				_ = br.Close()
				return library.BatchEntryEnrichment{}, err
			}
			result.WatchedCountsByEntry[entryID] = count
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			_ = br.Close()
			return library.BatchEntryEnrichment{}, err
		}
		rows.Close()

		rows, err = br.Query()
		if err != nil {
			_ = br.Close()
			return library.BatchEntryEnrichment{}, err
		}
		for rows.Next() {
			pass, err := scanRewatchPass(rows)
			if err != nil {
				rows.Close()
				_ = br.Close()
				return library.BatchEntryEnrichment{}, err
			}
			result.ActiveRewatchByEntry[pass.LibraryEntryID] = pass
			activePassIDs = append(activePassIDs, pass.ID)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			_ = br.Close()
			return library.BatchEntryEnrichment{}, err
		}
		rows.Close()
	}
	if hasMovies {
		rows, err := br.Query()
		if err != nil {
			_ = br.Close()
			return library.BatchEntryEnrichment{}, err
		}
		for rows.Next() {
			var entryID string
			var count int
			if err := rows.Scan(&entryID, &count); err != nil {
				rows.Close()
				_ = br.Close()
				return library.BatchEntryEnrichment{}, err
			}
			result.MovieRewatchesByEntry[entryID] = count
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			_ = br.Close()
			return library.BatchEntryEnrichment{}, err
		}
		rows.Close()
	}
	if err := br.Close(); err != nil {
		return library.BatchEntryEnrichment{}, err
	}

	if len(activePassIDs) > 0 {
		rows, err := s.pool.Query(ctx, `
			select id::text, rewatch_pass_id::text, season_number, episode_number,
				watched, watched_at, created_at, updated_at
			from public.rewatch_episode_progress
			where rewatch_pass_id = any($1::uuid[])
			order by rewatch_pass_id asc, episode_number asc
		`, activePassIDs)
		if err != nil {
			return library.BatchEntryEnrichment{}, err
		}
		defer rows.Close()
		for rows.Next() {
			row, err := scanRewatchEpisodeProgress(rows)
			if err != nil {
				return library.BatchEntryEnrichment{}, err
			}
			result.RewatchEpisodesByPass[row.RewatchPassID] = append(result.RewatchEpisodesByPass[row.RewatchPassID], row)
		}
		if err := rows.Err(); err != nil {
			return library.BatchEntryEnrichment{}, err
		}
	}

	return result, nil
}

func (s *Store) ListWatchingTVMedia(ctx context.Context, userID string) ([]library.Media, error) {
	rows, err := s.pool.Query(ctx, `
		select m.id::text, m.media_type::text, m.tmdb_id, m.media_variant::text,
			m.parent_media_id::text, m.variant_season_number, m.title,
			m.release_date::text, m.release_year, m.poster_path, m.backdrop_path,
			m.rating_10::float8, m.genres
		from public.library_entries le
		join public.media m on m.id = le.media_id
		where le.user_id = $1::uuid
			and le.status = 'watching'::public.library_status
			and m.media_type = 'tv'::public.media_type
		order by le.last_interacted_at desc, le.id desc
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	shows := []library.Media{}
	for rows.Next() {
		media, err := scanLibraryMedia(rows)
		if err != nil {
			return nil, err
		}
		shows = append(shows, media)
	}
	return shows, rows.Err()
}

func (s *Store) CountCompletedSeasonRewatchesByEntry(ctx context.Context, libraryEntryID string) (map[int]int, error) {
	rows, err := s.pool.Query(ctx, `
		select season_number, count(*)::int
		from public.rewatch_passes
		where library_entry_id = $1::uuid
			and scope = 'season'::public.rewatch_scope
			and status = 'completed'::public.rewatch_status
			and season_number is not null
		group by season_number
	`, libraryEntryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := map[int]int{}
	for rows.Next() {
		var seasonNumber int
		var count int
		if err := rows.Scan(&seasonNumber, &count); err != nil {
			return nil, err
		}
		counts[seasonNumber] = count
	}
	return counts, rows.Err()
}

func (s *Store) SaveEpisodeProgressBatch(ctx context.Context, libraryEntryID string, items []library.EpisodeBatchUpsertItem, now time.Time) ([]int, error) {
	if len(items) == 0 {
		return nil, nil
	}
	seasons := make([]int, len(items))
	episodes := make([]int, len(items))
	watched := make([]bool, len(items))
	for i, item := range items {
		seasons[i] = item.SeasonNumber
		episodes[i] = item.EpisodeNumber
		watched[i] = item.Watched
	}
	rows, err := s.pool.Query(ctx, `
		with incoming as (
			select distinct on (season_number, episode_number)
				season_number, episode_number, watched
			from unnest($2::int[], $3::int[], $4::boolean[]) with ordinality as u(season_number, episode_number, watched, ord)
			order by season_number, episode_number, ord desc
		),
		existing as (
			select ep.season_number, ep.episode_number, ep.watched as was_watched
			from public.episode_progress ep
			join incoming i
				on i.season_number = ep.season_number
				and i.episode_number = ep.episode_number
			where ep.library_entry_id = $1::uuid
		),
		upserted as (
			insert into public.episode_progress (
				library_entry_id, season_number, episode_number, watched, watch_count,
				first_watched_at, last_watched_at
			)
			select
				$1::uuid,
				i.season_number,
				i.episode_number,
				i.watched,
				case when i.watched then 1 else 0 end,
				case when i.watched then $5::timestamptz else null end,
				case when i.watched then $5::timestamptz else null end
			from incoming i
			on conflict (library_entry_id, season_number, episode_number)
			do update set
				watched = excluded.watched,
				watch_count = case
					when excluded.watched and not public.episode_progress.watched
					then public.episode_progress.watch_count + 1
					else public.episode_progress.watch_count
				end,
				first_watched_at = case
					when excluded.watched
					then coalesce(public.episode_progress.first_watched_at, excluded.first_watched_at)
					else public.episode_progress.first_watched_at
				end,
				last_watched_at = case
					when excluded.watched
					then excluded.last_watched_at
					else public.episode_progress.last_watched_at
				end,
				updated_at = now()
			returning season_number, episode_number, watched
		)
		select u.episode_number
		from upserted u
		left join existing e
			on e.season_number = u.season_number
			and e.episode_number = u.episode_number
		where u.watched = true
			and coalesce(e.was_watched, false) = false
		order by u.season_number asc, u.episode_number asc
	`, libraryEntryID, seasons, episodes, watched, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var newlyWatched []int
	for rows.Next() {
		var episodeNumber int
		if err := rows.Scan(&episodeNumber); err != nil {
			return nil, err
		}
		newlyWatched = append(newlyWatched, episodeNumber)
	}
	return newlyWatched, rows.Err()
}

func (s *Store) SaveRewatchEpisodeProgressBatch(ctx context.Context, rewatchPassID string, seasonNumber int, items []library.RewatchEpisodeBatchUpsertItem, now time.Time) ([]int, error) {
	if len(items) == 0 {
		return nil, nil
	}
	episodes := make([]int, len(items))
	watched := make([]bool, len(items))
	for i, item := range items {
		episodes[i] = item.EpisodeNumber
		watched[i] = item.Watched
	}
	rows, err := s.pool.Query(ctx, `
		with incoming as (
			select distinct on (episode_number)
				episode_number, watched
			from unnest($3::int[], $4::boolean[]) with ordinality as u(episode_number, watched, ord)
			order by episode_number, ord desc
		),
		existing as (
			select rep.episode_number, rep.watched as was_watched
			from public.rewatch_episode_progress rep
			join incoming i on i.episode_number = rep.episode_number
			where rep.rewatch_pass_id = $1::uuid
				and rep.season_number = $2
		),
		upserted as (
			insert into public.rewatch_episode_progress (
				rewatch_pass_id, season_number, episode_number, watched, watched_at
			)
			select
				$1::uuid,
				$2,
				i.episode_number,
				i.watched,
				case when i.watched then $5::timestamptz else null end
			from incoming i
			on conflict (rewatch_pass_id, season_number, episode_number)
			do update set
				watched = excluded.watched,
				watched_at = excluded.watched_at,
				updated_at = now()
			returning episode_number, watched
		)
		select u.episode_number
		from upserted u
		left join existing e on e.episode_number = u.episode_number
		where u.watched = true
			and coalesce(e.was_watched, false) = false
		order by u.episode_number asc
	`, rewatchPassID, seasonNumber, episodes, watched, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var newlyWatched []int
	for rows.Next() {
		var episodeNumber int
		if err := rows.Scan(&episodeNumber); err != nil {
			return nil, err
		}
		newlyWatched = append(newlyWatched, episodeNumber)
	}
	return newlyWatched, rows.Err()
}

func scanEntryWithMedia(row rowScanner) (library.EntryWithMedia, error) {
	var item library.EntryWithMedia
	var favoritedAt pgtype.Timestamptz
	var startedAt pgtype.Timestamptz
	var completedAt pgtype.Timestamptz
	var lastInteractedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	var updatedAt pgtype.Timestamptz
	var releaseDate *string
	err := row.Scan(
		&item.Entry.ID,
		&item.Entry.UserID,
		&item.Entry.MediaID,
		&item.Entry.Status,
		&item.Entry.Score,
		&item.Entry.Favorite,
		&favoritedAt,
		&startedAt,
		&completedAt,
		&lastInteractedAt,
		&createdAt,
		&updatedAt,
		&item.Media.ID,
		&item.Media.MediaType,
		&item.Media.TMDBID,
		&item.Media.Variant,
		&item.Media.ParentMediaID,
		&item.Media.VariantSeasonNumber,
		&item.Media.Title,
		&releaseDate,
		&item.Media.ReleaseYear,
		&item.Media.PosterPath,
		&item.Media.BackdropPath,
		&item.Media.Rating10,
		&item.Media.Genres,
	)
	if err != nil {
		return library.EntryWithMedia{}, err
	}
	populateEntryMediaTimestamps(&item, favoritedAt, startedAt, completedAt, lastInteractedAt, createdAt, updatedAt, releaseDate)
	return item, nil
}

func scanEntryWithMediaAndCount(row rowScanner) (library.EntryWithMedia, int64, error) {
	var item library.EntryWithMedia
	var favoritedAt pgtype.Timestamptz
	var startedAt pgtype.Timestamptz
	var completedAt pgtype.Timestamptz
	var lastInteractedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	var updatedAt pgtype.Timestamptz
	var releaseDate *string
	var total int64
	err := row.Scan(
		&item.Entry.ID,
		&item.Entry.UserID,
		&item.Entry.MediaID,
		&item.Entry.Status,
		&item.Entry.Score,
		&item.Entry.Favorite,
		&favoritedAt,
		&startedAt,
		&completedAt,
		&lastInteractedAt,
		&createdAt,
		&updatedAt,
		&item.Media.ID,
		&item.Media.MediaType,
		&item.Media.TMDBID,
		&item.Media.Variant,
		&item.Media.ParentMediaID,
		&item.Media.VariantSeasonNumber,
		&item.Media.Title,
		&releaseDate,
		&item.Media.ReleaseYear,
		&item.Media.PosterPath,
		&item.Media.BackdropPath,
		&item.Media.Rating10,
		&item.Media.Genres,
		&total,
	)
	if err != nil {
		return library.EntryWithMedia{}, 0, err
	}
	populateEntryMediaTimestamps(&item, favoritedAt, startedAt, completedAt, lastInteractedAt, createdAt, updatedAt, releaseDate)
	return item, total, nil
}

func populateEntryMediaTimestamps(
	item *library.EntryWithMedia,
	favoritedAt pgtype.Timestamptz,
	startedAt pgtype.Timestamptz,
	completedAt pgtype.Timestamptz,
	lastInteractedAt pgtype.Timestamptz,
	createdAt pgtype.Timestamptz,
	updatedAt pgtype.Timestamptz,
	releaseDate *string,
) {
	item.Entry.FavoritedAt = timePointer(favoritedAt)
	item.Entry.StartedAt = timePointer(startedAt)
	item.Entry.CompletedAt = timePointer(completedAt)
	if lastInteractedAt.Valid {
		item.Entry.LastInteractedAt = lastInteractedAt.Time
	}
	if createdAt.Valid {
		item.Entry.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		item.Entry.UpdatedAt = updatedAt.Time
	}
	if releaseDate != nil && *releaseDate != "" {
		if parsed, err := time.Parse(time.DateOnly, *releaseDate); err == nil {
			item.Media.ReleaseDate = &parsed
		}
	}
	if item.Media.Genres == nil {
		item.Media.Genres = []string{}
	}
}
