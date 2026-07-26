package postgres

import (
	"context"
	"quacktrack/backend/internal/admin"
	"strings"

	"github.com/jackc/pgx/v5"
)

func (s *Store) AdminStats(ctx context.Context, window admin.StatsWindow) (admin.StatsData, error) {
	counts, err := s.adminMetricCounts(ctx, window)
	if err != nil {
		return admin.StatsData{}, err
	}
	moderation, err := s.adminModerationSummary(ctx, window)
	if err != nil {
		return admin.StatsData{}, err
	}
	mostReviewedShows, err := s.adminTopReviewed(ctx, "tv", window)
	if err != nil {
		return admin.StatsData{}, err
	}
	mostReviewedMovies, err := s.adminTopReviewed(ctx, "movie", window)
	if err != nil {
		return admin.StatsData{}, err
	}
	mostFavoritedShows, err := s.adminTopFavorited(ctx, "tv", window)
	if err != nil {
		return admin.StatsData{}, err
	}
	mostFavoritedMovies, err := s.adminTopFavorited(ctx, "movie", window)
	if err != nil {
		return admin.StatsData{}, err
	}
	mostPostedMedia, err := s.adminTopPostedMedia(ctx, window)
	if err != nil {
		return admin.StatsData{}, err
	}
	mostActiveUsers, err := s.adminTopActiveUsers(ctx, window)
	if err != nil {
		return admin.StatsData{}, err
	}
	highestReportTargets, err := s.adminHighestReportTargets(ctx, window)
	if err != nil {
		return admin.StatsData{}, err
	}
	return admin.StatsData{
		Counts:               counts,
		MostReviewedShows:    mostReviewedShows,
		MostReviewedMovies:   mostReviewedMovies,
		MostFavoritedShows:   mostFavoritedShows,
		MostFavoritedMovies:  mostFavoritedMovies,
		MostPostedMedia:      mostPostedMedia,
		MostActiveUsers:      mostActiveUsers,
		HighestReportTargets: highestReportTargets,
		Moderation:           moderation,
	}, nil
}

func (s *Store) adminMetricCounts(ctx context.Context, window admin.StatsWindow) (admin.MetricCounts, error) {
	counts := admin.MetricCounts{}
	var err error
	if counts.Users, err = s.adminStatsCount(ctx, "public.users", "created_at", window, ""); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.ActiveUsers, err = s.adminStatsCount(ctx, "public.users", "created_at", window, "account_status = 'active'::public.account_status and is_active = true"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.SuspendedUsers, err = s.adminStatsCount(ctx, "public.users", "created_at", window, "account_status = 'suspended'::public.account_status"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.BannedUsers, err = s.adminStatsCount(ctx, "public.users", "created_at", window, "account_status = 'banned'::public.account_status"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.VerifiedUsers, err = s.adminStatsCount(ctx, "public.users", "created_at", window, "email_verified_at is not null"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.Posts, err = s.adminStatsCount(ctx, "public.posts", "created_at", window, "deleted_at is null"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.Reviews, err = s.adminStatsCount(ctx, "public.reviews", "created_at", window, "deleted_at is null"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.Comments, err = s.adminStatsCount(ctx, "public.comments", "created_at", window, "deleted_at is null"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.Reports, err = s.adminStatsCount(ctx, "private.reports", "created_at", window, ""); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.LibraryEntries, err = s.adminStatsCount(ctx, "public.library_entries", "created_at", window, ""); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.Favorites, err = s.adminStatsCount(ctx, "public.library_entries", "favorited_at", window, "favorited_at is not null"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.Collections, err = s.adminStatsCount(ctx, "public.collections", "created_at", window, ""); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.ActiveSessions, err = s.adminStatsCount(ctx, "private.user_sessions", "created_at", window, "revoked_at is null and expires_at > now()"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.Announcements, err = s.adminStatsCount(ctx, "public.announcements", "created_at", window, ""); err != nil {
		return admin.MetricCounts{}, err
	}
	return counts, nil
}

func (s *Store) adminModerationSummary(ctx context.Context, window admin.StatsWindow) (admin.ModerationSummary, error) {
	summary := admin.ModerationSummary{}
	var err error
	if summary.OpenReports, err = s.adminStatsCount(ctx, "private.reports", "created_at", window, "status = 'open'"); err != nil {
		return admin.ModerationSummary{}, err
	}
	if summary.ActionedReports, err = s.adminStatsCount(ctx, "private.reports", "created_at", window, "status = 'actioned'"); err != nil {
		return admin.ModerationSummary{}, err
	}
	if summary.DismissedReports, err = s.adminStatsCount(ctx, "private.reports", "created_at", window, "status = 'dismissed'"); err != nil {
		return admin.ModerationSummary{}, err
	}
	if summary.Warnings, err = s.adminStatsCount(ctx, "private.moderation_warnings", "created_at", window, ""); err != nil {
		return admin.ModerationSummary{}, err
	}
	if summary.Suspensions, err = s.adminStatsCount(ctx, "private.admin_audit_log", "created_at", window, "action_type = 'suspend_user'"); err != nil {
		return admin.ModerationSummary{}, err
	}
	if summary.Bans, err = s.adminStatsCount(ctx, "private.admin_audit_log", "created_at", window, "action_type = 'ban_user'"); err != nil {
		return admin.ModerationSummary{}, err
	}
	if summary.Unbans, err = s.adminStatsCount(ctx, "private.admin_audit_log", "created_at", window, "action_type = 'clear_restriction'"); err != nil {
		return admin.ModerationSummary{}, err
	}
	if summary.BannedAccountsPastAppeal, err = s.adminStatsCount(ctx, "public.users", "ban_delete_after", admin.StatsWindow{Period: "lifetime"}, "account_status = 'banned'::public.account_status and ban_delete_after <= now()"); err != nil {
		return admin.ModerationSummary{}, err
	}
	return summary, nil
}

func (s *Store) adminStatsCount(ctx context.Context, table string, column string, window admin.StatsWindow, extraWhere string) (int64, error) {
	where := "where 1 = 1" + adminStatsWindowClause(column, window)
	if strings.TrimSpace(extraWhere) != "" {
		where += " and " + extraWhere
	}
	var count int64
	err := s.pool.QueryRow(ctx, "select count(*) from "+table+" "+where).Scan(&count)
	return count, err
}

func (s *Store) adminTopReviewed(ctx context.Context, mediaType string, window admin.StatsWindow) ([]admin.TopMedia, error) {
	rows, err := s.pool.Query(ctx, `
		select m.media_type::text as media_type, m.tmdb_id, m.title, m.poster_path, count(*)::bigint as count
		from public.reviews r
		join public.media m on m.id = r.media_id
		where r.deleted_at is null
			and m.media_type::text = $1
			`+adminStatsWindowClause("r.created_at", window)+`
		group by m.media_type, m.tmdb_id, m.title, m.poster_path
		order by count(*) desc, m.title asc
		limit 10
	`, mediaType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAdminTopMediaRows(rows)
}

func (s *Store) adminTopFavorited(ctx context.Context, mediaType string, window admin.StatsWindow) ([]admin.TopMedia, error) {
	rows, err := s.pool.Query(ctx, `
		select m.media_type::text as media_type, m.tmdb_id, m.title, m.poster_path, count(*)::bigint as count
		from public.library_entries le
		join public.media m on m.id = le.media_id
		where le.is_favorite = true
			and le.favorited_at is not null
			and m.media_type::text = $1
			`+adminStatsWindowClause("le.favorited_at", window)+`
		group by m.media_type, m.tmdb_id, m.title, m.poster_path
		order by count(*) desc, m.title asc
		limit 10
	`, mediaType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAdminTopMediaRows(rows)
}

func (s *Store) adminTopPostedMedia(ctx context.Context, window admin.StatsWindow) ([]admin.TopMedia, error) {
	rows, err := s.pool.Query(ctx, `
		select m.media_type::text as media_type, m.tmdb_id, m.title, m.poster_path, count(*)::bigint as count
		from public.posts p
		join public.media m on m.id = p.media_id
		where p.deleted_at is null
			`+adminStatsWindowClause("p.created_at", window)+`
		group by m.media_type, m.tmdb_id, m.title, m.poster_path
		order by count(*) desc, m.title asc
		limit 10
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAdminTopMediaRows(rows)
}

func (s *Store) adminTopActiveUsers(ctx context.Context, window admin.StatsWindow) ([]admin.TopUser, error) {
	rows, err := s.pool.Query(ctx, `
		select u.id::text, u.username, u.role::text as role, u.avatar_url, count(*)::bigint as count
		from (
			select user_id, created_at from public.posts where deleted_at is null
			union all
			select user_id, created_at from public.reviews where deleted_at is null
			union all
			select author_id as user_id, created_at from public.comments where deleted_at is null
		) activity
		join public.users u on u.id = activity.user_id
		where u.is_active = true
			`+adminStatsWindowClause("activity.created_at", window)+`
		group by u.id, u.username, u.role, u.avatar_url
		order by count(*) desc, u.username asc
		limit 10
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []admin.TopUser{}
	for rows.Next() {
		user, err := scanAdminTopUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

func (s *Store) adminHighestReportTargets(ctx context.Context, window admin.StatsWindow) ([]admin.TopReportTarget, error) {
	rows, err := s.pool.Query(ctx, `
		select r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id)::text as target_id,
			count(*)::bigint as report_count, max(left(r.reason, 160)) as preview
		from private.reports r
		where 1 = 1
			`+adminStatsWindowClause("r.created_at", window)+`
		group by r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id)
		order by count(*) desc, max(r.created_at) desc
		limit 10
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	targets := []admin.TopReportTarget{}
	for rows.Next() {
		target, err := scanAdminTopReportTarget(rows)
		if err != nil {
			return nil, err
		}
		targets = append(targets, target)
	}
	return targets, rows.Err()
}

func scanAdminTopMediaRows(rows pgx.Rows) ([]admin.TopMedia, error) {
	items := []admin.TopMedia{}
	for rows.Next() {
		item, err := scanAdminTopMedia(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func scanAdminTopMedia(row rowScanner) (admin.TopMedia, error) {
	var item admin.TopMedia
	if err := row.Scan(
		&item.MediaType,
		&item.TMDBID,
		&item.Title,
		&item.PosterPath,
		&item.Count,
	); err != nil {
		return admin.TopMedia{}, err
	}
	return item, nil
}

func scanAdminTopUser(row rowScanner) (admin.TopUser, error) {
	var user admin.TopUser
	if err := row.Scan(
		&user.ID,
		&user.Username,
		&user.Role,
		&user.AvatarURL,
		&user.Count,
	); err != nil {
		return admin.TopUser{}, err
	}
	return user, nil
}

func scanAdminTopReportTarget(row rowScanner) (admin.TopReportTarget, error) {
	var target admin.TopReportTarget
	if err := row.Scan(
		&target.TargetType,
		&target.TargetID,
		&target.ReportCount,
		&target.Preview,
	); err != nil {
		return admin.TopReportTarget{}, err
	}
	return target, nil
}

func adminStatsWindowClause(column string, window admin.StatsWindow) string {
	switch window.Period {
	case "365d":
		return " and " + column + " >= now() - interval '365 days' "
	case "30d":
		return " and " + column + " >= now() - interval '30 days' "
	case "7d":
		return " and " + column + " >= now() - interval '7 days' "
	default:
		return ""
	}
}
