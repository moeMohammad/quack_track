package postgres

import (
	"context"
	"quacktrack/backend/internal/app"
	"quacktrack/backend/internal/httpapi"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Store) SearchActiveUsers(ctx context.Context, query string, limit int) ([]app.User, error) {
	if limit <= 0 {
		limit = 12
	}
	rows, err := s.pool.Query(ctx, `
		select id::text, email, username, role::text, bio, avatar_url, banner_url,
			email_verified_at, is_active, account_status::text, created_at, profile_visibility::text
		from public.users
		where is_active = true
			and lower(username) like lower($1)
		order by lower(username) asc
		limit $2
	`, "%"+strings.TrimSpace(query)+"%", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanUsers(rows)
}

func (s *Store) ListFollowingUsers(ctx context.Context, userID string, limit int) ([]app.User, error) {
	if limit <= 0 {
		limit = 12
	}
	rows, err := s.pool.Query(ctx, `
		select u.id::text, u.email, u.username, u.role::text, u.bio, u.avatar_url, u.banner_url,
			u.email_verified_at, u.is_active, u.account_status::text, u.created_at, u.profile_visibility::text
		from public.users u
		join public.follows f on f.followee_id = u.id
		where f.follower_id = $1::uuid
			and u.is_active = true
		order by f.created_at desc
		limit $2
	`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanUsers(rows)
}

func (s *Store) ListFollowerUsers(ctx context.Context, userID string, limit int) ([]app.User, error) {
	if limit <= 0 {
		limit = 12
	}
	rows, err := s.pool.Query(ctx, `
		select u.id::text, u.email, u.username, u.role::text, u.bio, u.avatar_url, u.banner_url,
			u.email_verified_at, u.is_active, u.account_status::text, u.created_at, u.profile_visibility::text
		from public.users u
		join public.follows f on f.follower_id = u.id
		where f.followee_id = $1::uuid
			and u.is_active = true
		order by f.created_at desc
		limit $2
	`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanUsers(rows)
}

func (s *Store) CountFollowers(ctx context.Context, userID string) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `
		select count(u.id)
		from public.users u
		join public.follows f on f.follower_id = u.id
		where f.followee_id = $1::uuid
			and u.is_active = true
	`, userID).Scan(&count)
	return count, err
}

func (s *Store) CountFollowing(ctx context.Context, userID string) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `
		select count(u.id)
		from public.users u
		join public.follows f on f.followee_id = u.id
		where f.follower_id = $1::uuid
			and u.is_active = true
	`, userID).Scan(&count)
	return count, err
}

func (s *Store) IsFollowing(ctx context.Context, followerID string, followeeID string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `
		select exists (
			select 1
			from public.follows
			where follower_id = $1::uuid
				and followee_id = $2::uuid
		)
	`, followerID, followeeID).Scan(&exists)
	return exists, err
}

func (s *Store) SaveFollow(ctx context.Context, followerID string, followeeID string) error {
	_, err := s.pool.Exec(ctx, `
		insert into public.follows (follower_id, followee_id)
		values ($1::uuid, $2::uuid)
		on conflict (follower_id, followee_id) do nothing
	`, followerID, followeeID)
	return err
}

func (s *Store) DeleteFollow(ctx context.Context, followerID string, followeeID string) error {
	_, err := s.pool.Exec(ctx, `
		delete from public.follows
		where follower_id = $1::uuid
			and followee_id = $2::uuid
	`, followerID, followeeID)
	return err
}

func (s *Store) ProfileStats(ctx context.Context, userID string) (httpapi.ProfileStatsResponse, error) {
	var batch pgx.Batch
	batch.Queue(`
		select
			coalesce(sum(case when m.media_type = 'tv' then 1 else 0 end), 0)::bigint as total_shows,
			coalesce(sum(case when m.media_type = 'movie' then 1 else 0 end), 0)::bigint as total_movies,
			coalesce(sum(case when le.status = 'watching' then 1 else 0 end), 0)::bigint as watching_count,
			coalesce(sum(case when le.status = 'completed' then 1 else 0 end), 0)::bigint as completed_count,
			coalesce(sum(case when le.status = 'planning' then 1 else 0 end), 0)::bigint as planning_count,
			coalesce(sum(case when le.status = 'paused' then 1 else 0 end), 0)::bigint as paused_count,
			coalesce(sum(case when le.status = 'dropped' then 1 else 0 end), 0)::bigint as dropped_count,
			avg(le.score)::float8 as mean_score,
			coalesce(sum(case when m.media_type = 'movie' and le.status = 'completed' then coalesce(m.runtime_minutes, 0) else 0 end), 0)::bigint as movie_minutes
		from public.library_entries le
		join public.media m on m.id = le.media_id
		where le.user_id = $1::uuid
	`, userID)
	batch.Queue(`
		select
			count(*)::bigint as episodes_watched,
			coalesce(sum(case when m.media_type = 'tv' then coalesce(m.runtime_minutes, 0) else 0 end), 0)::bigint as tv_minutes
		from public.episode_progress ep
		join public.library_entries le on le.id = ep.library_entry_id
		join public.media m on m.id = le.media_id
		where le.user_id = $1::uuid
			and ep.watched = true
	`, userID)
	batch.Queue(`
		select count(*)::bigint
		from public.reviews
		where user_id = $1::uuid
			and deleted_at is null
	`, userID)

	results := s.pool.SendBatch(ctx, &batch)
	defer results.Close()

	var stats httpapi.ProfileStatsResponse
	var mean pgtype.Float8
	var movieMinutes int64
	if err := results.QueryRow().Scan(
		&stats.TotalShows,
		&stats.TotalMovies,
		&stats.WatchingCount,
		&stats.CompletedCount,
		&stats.PlanningCount,
		&stats.PausedCount,
		&stats.DroppedCount,
		&mean,
		&movieMinutes,
	); err != nil {
		return httpapi.ProfileStatsResponse{}, err
	}
	if mean.Valid {
		stats.MeanScore = &mean.Float64
	}
	var tvMinutes int64
	if err := results.QueryRow().Scan(&stats.EpisodesWatched, &tvMinutes); err != nil {
		return httpapi.ProfileStatsResponse{}, err
	}
	stats.DaysWatched = float64(tvMinutes+movieMinutes) / 1440.0
	if err := results.QueryRow().Scan(&stats.ReviewsWritten); err != nil {
		return httpapi.ProfileStatsResponse{}, err
	}
	return stats, results.Close()
}
