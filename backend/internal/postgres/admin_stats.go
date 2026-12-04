package postgres

import (
	"context"
	"quacktrack/backend/internal/admin"

	"github.com/jackc/pgx/v5"
)

func (s *Store) AdminStats(ctx context.Context, window admin.StatsWindow) (admin.StatsData, error) {
	createdCond := adminStatsWindowCondition("created_at", window)
	favoritedCond := adminStatsWindowCondition("favorited_at", window)

	var batch pgx.Batch

	// 1. User metrics (single scan of public.users)
	batch.Queue(`
		select
			count(*) filter (where ` + createdCond + `)::bigint,
			count(*) filter (where ` + createdCond + ` and account_status = 'active'::public.account_status and is_active = true)::bigint,
			count(*) filter (where ` + createdCond + ` and account_status = 'suspended'::public.account_status)::bigint,
			count(*) filter (where ` + createdCond + ` and account_status = 'banned'::public.account_status)::bigint,
			count(*) filter (where ` + createdCond + ` and email_verified_at is not null)::bigint,
			count(*) filter (where account_status = 'banned'::public.account_status and ban_delete_after <= now())::bigint
		from public.users
	`)

	// 2. Report metrics (single scan of private.reports)
	batch.Queue(`
		select
			count(*)::bigint,
			count(*) filter (where status = 'open')::bigint,
			count(*) filter (where status = 'actioned')::bigint,
			count(*) filter (where status = 'dismissed')::bigint
		from private.reports
		where 1 = 1` + adminStatsWindowClause("created_at", window))

	// 3. Audit log moderation metrics (single scan of private.admin_audit_log)
	batch.Queue(`
		select
			count(*) filter (where action_type = 'suspend_user')::bigint,
			count(*) filter (where action_type = 'ban_user')::bigint,
			count(*) filter (where action_type = 'clear_restriction')::bigint
		from private.admin_audit_log
		where 1 = 1` + adminStatsWindowClause("created_at", window))

	// 4. Library & favorites counts (single scan of public.library_entries)
	batch.Queue(`
		select
			count(*) filter (where ` + createdCond + `)::bigint,
			count(*) filter (where favorited_at is not null and ` + favoritedCond + `)::bigint
		from public.library_entries
	`)

	// 5. Remaining table counts in one scalar query
	batch.Queue(`
		select
			(select count(*)::bigint from public.posts where deleted_at is null` + adminStatsWindowClause("created_at", window) + `),
			(select count(*)::bigint from public.reviews where deleted_at is null` + adminStatsWindowClause("created_at", window) + `),
			(select count(*)::bigint from public.comments where deleted_at is null` + adminStatsWindowClause("created_at", window) + `),
			(select count(*)::bigint from public.collections where 1 = 1` + adminStatsWindowClause("created_at", window) + `),
			(select count(*)::bigint from private.user_sessions where revoked_at is null and expires_at > now()` + adminStatsWindowClause("created_at", window) + `),
			(select count(*)::bigint from public.announcements where 1 = 1` + adminStatsWindowClause("created_at", window) + `),
			(select count(*)::bigint from private.moderation_warnings where 1 = 1` + adminStatsWindowClause("created_at", window) + `)
	`)

	// 6-7. Most reviewed TV & movies
	topReviewedSQL := `
		select m.media_type::text as media_type, m.tmdb_id, m.title, m.poster_path, count(*)::bigint as count
		from public.reviews r
		join public.media m on m.id = r.media_id
		where r.deleted_at is null
			and m.media_type = $1::public.media_type
			` + adminStatsWindowClause("r.created_at", window) + `
		group by m.media_type, m.tmdb_id, m.title, m.poster_path
		order by count(*) desc, m.title asc
		limit 10
	`
	batch.Queue(topReviewedSQL, "tv")
	batch.Queue(topReviewedSQL, "movie")

	// 8-9. Most favorited TV & movies
	topFavoritedSQL := `
		select m.media_type::text as media_type, m.tmdb_id, m.title, m.poster_path, count(*)::bigint as count
		from public.library_entries le
		join public.media m on m.id = le.media_id
		where le.is_favorite = true
			and le.favorited_at is not null
			and m.media_type = $1::public.media_type
			` + adminStatsWindowClause("le.favorited_at", window) + `
		group by m.media_type, m.tmdb_id, m.title, m.poster_path
		order by count(*) desc, m.title asc
		limit 10
	`
	batch.Queue(topFavoritedSQL, "tv")
	batch.Queue(topFavoritedSQL, "movie")

	// 10. Most posted media
	batch.Queue(`
		select m.media_type::text as media_type, m.tmdb_id, m.title, m.poster_path, count(*)::bigint as count
		from public.posts p
		join public.media m on m.id = p.media_id
		where p.deleted_at is null
			` + adminStatsWindowClause("p.created_at", window) + `
		group by m.media_type, m.tmdb_id, m.title, m.poster_path
		order by count(*) desc, m.title asc
		limit 10
	`)

	// 11. Most active users
	batch.Queue(`
		select u.id::text, u.username, u.role::text as role, u.avatar_url, count(*)::bigint as count
		from (
			select user_id, created_at from public.posts where deleted_at is null` + adminStatsWindowClause("created_at", window) + `
			union all
			select user_id, created_at from public.reviews where deleted_at is null` + adminStatsWindowClause("created_at", window) + `
			union all
			select author_id as user_id, created_at from public.comments where deleted_at is null` + adminStatsWindowClause("created_at", window) + `
		) activity
		join public.users u on u.id = activity.user_id
		where u.is_active = true
		group by u.id, u.username, u.role, u.avatar_url
		order by count(*) desc, u.username asc
		limit 10
	`)

	// 12. Highest report targets
	batch.Queue(`
		select r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id)::text as target_id,
			count(*)::bigint as report_count, max(left(r.reason, 160)) as preview
		from private.reports r
		where 1 = 1
			` + adminStatsWindowClause("r.created_at", window) + `
		group by r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id)
		order by count(*) desc, max(r.created_at) desc
		limit 10
	`)

	br := s.pool.SendBatch(ctx, &batch)

	var counts admin.MetricCounts
	var moderation admin.ModerationSummary

	if err := br.QueryRow().Scan(
		&counts.Users,
		&counts.ActiveUsers,
		&counts.SuspendedUsers,
		&counts.BannedUsers,
		&counts.VerifiedUsers,
		&moderation.BannedAccountsPastAppeal,
	); err != nil {
		_ = br.Close()
		return admin.StatsData{}, err
	}
	if err := br.QueryRow().Scan(
		&counts.Reports,
		&moderation.OpenReports,
		&moderation.ActionedReports,
		&moderation.DismissedReports,
	); err != nil {
		_ = br.Close()
		return admin.StatsData{}, err
	}
	if err := br.QueryRow().Scan(
		&moderation.Suspensions,
		&moderation.Bans,
		&moderation.Unbans,
	); err != nil {
		_ = br.Close()
		return admin.StatsData{}, err
	}
	if err := br.QueryRow().Scan(
		&counts.LibraryEntries,
		&counts.Favorites,
	); err != nil {
		_ = br.Close()
		return admin.StatsData{}, err
	}
	if err := br.QueryRow().Scan(
		&counts.Posts,
		&counts.Reviews,
		&counts.Comments,
		&counts.Collections,
		&counts.ActiveSessions,
		&counts.Announcements,
		&moderation.Warnings,
	); err != nil {
		_ = br.Close()
		return admin.StatsData{}, err
	}

	readTopMedia := func() ([]admin.TopMedia, error) {
		rows, err := br.Query()
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		return scanAdminTopMediaRows(rows)
	}

	mostReviewedShows, err := readTopMedia()
	if err != nil {
		_ = br.Close()
		return admin.StatsData{}, err
	}
	mostReviewedMovies, err := readTopMedia()
	if err != nil {
		_ = br.Close()
		return admin.StatsData{}, err
	}
	mostFavoritedShows, err := readTopMedia()
	if err != nil {
		_ = br.Close()
		return admin.StatsData{}, err
	}
	mostFavoritedMovies, err := readTopMedia()
	if err != nil {
		_ = br.Close()
		return admin.StatsData{}, err
	}
	mostPostedMedia, err := readTopMedia()
	if err != nil {
		_ = br.Close()
		return admin.StatsData{}, err
	}

	activeRows, err := br.Query()
	if err != nil {
		_ = br.Close()
		return admin.StatsData{}, err
	}
	mostActiveUsers := []admin.TopUser{}
	for activeRows.Next() {
		user, err := scanAdminTopUser(activeRows)
		if err != nil {
			activeRows.Close()
			_ = br.Close()
			return admin.StatsData{}, err
		}
		mostActiveUsers = append(mostActiveUsers, user)
	}
	if err := activeRows.Err(); err != nil {
		activeRows.Close()
		_ = br.Close()
		return admin.StatsData{}, err
	}
	activeRows.Close()

	reportRows, err := br.Query()
	if err != nil {
		_ = br.Close()
		return admin.StatsData{}, err
	}
	highestReportTargets := []admin.TopReportTarget{}
	for reportRows.Next() {
		target, err := scanAdminTopReportTarget(reportRows)
		if err != nil {
			reportRows.Close()
			_ = br.Close()
			return admin.StatsData{}, err
		}
		highestReportTargets = append(highestReportTargets, target)
	}
	if err := reportRows.Err(); err != nil {
		reportRows.Close()
		_ = br.Close()
		return admin.StatsData{}, err
	}
	reportRows.Close()

	if err := br.Close(); err != nil {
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

func adminStatsWindowCondition(column string, window admin.StatsWindow) string {
	switch window.Period {
	case "365d":
		return column + " >= now() - interval '365 days'"
	case "30d":
		return column + " >= now() - interval '30 days'"
	case "7d":
		return column + " >= now() - interval '7 days'"
	default:
		return "true"
	}
}
