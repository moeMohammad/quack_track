package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"quacktrack/backend/internal/admin"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Store) ResolveReportedUser(ctx context.Context, targetType string, targetID string) (string, bool, error) {
	sql := ""
	switch targetType {
	case "user":
		sql = `select id::text from public.users where id = $1::uuid`
	case "post":
		sql = `select user_id::text from public.posts where id = $1::uuid`
	case "review":
		sql = `select user_id::text from public.reviews where id = $1::uuid`
	case "comment":
		sql = `select author_id::text from public.comments where id = $1::uuid`
	default:
		return "", false, admin.NewHTTPError(400, "Unsupported target type")
	}
	var userID string
	if err := s.pool.QueryRow(ctx, sql, targetID).Scan(&userID); errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	} else if err != nil {
		return "", false, err
	}
	return userID, true, nil
}

func (s *Store) DeleteAdminTargetContent(ctx context.Context, actorID string, targetType string, targetID string, reason string) (bool, error) {
	sql := ""
	switch targetType {
	case "post":
		sql = `
			update public.posts
			set deleted_at = now(), deleted_by = $1::uuid, deletion_reason = $2, updated_at = now()
			where id = $3::uuid and deleted_at is null
		`
	case "review":
		sql = `
			update public.reviews
			set deleted_at = now(), deleted_by = $1::uuid, deletion_reason = $2, updated_at = now()
			where id = $3::uuid and deleted_at is null
		`
	case "comment":
		sql = `
			update public.comments
			set deleted_at = now(), deleted_by = $1::uuid, deletion_reason = $2, updated_at = now()
			where id = $3::uuid and deleted_at is null
		`
	default:
		return false, admin.NewHTTPError(400, "Target is not content")
	}
	tag, err := s.pool.Exec(ctx, sql, actorID, reason, targetID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func reportTargetColumn(targetType string) (string, bool) {
	switch targetType {
	case "post":
		return "post_id", true
	case "review":
		return "review_id", true
	case "comment":
		return "comment_id", true
	case "user":
		return "reported_user_id", true
	default:
		return "", false
	}
}

func (s *Store) UpdateReportGroupStatus(ctx context.Context, targetType string, targetID string, status string) error {
	col, ok := reportTargetColumn(targetType)
	if !ok {
		return admin.NewHTTPError(400, "Unsupported target type")
	}
	_, err := s.pool.Exec(ctx, `
		update private.reports
		set status = $3, updated_at = now()
		where target_type = $1
			and `+col+` = $2::uuid
			and status = 'open'
	`, targetType, targetID, status)
	return err
}

func (s *Store) RecordAdminAudit(ctx context.Context, event admin.AuditEvent) error {
	metadata, err := json.Marshal(event.Metadata)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		insert into private.admin_audit_log (
			actor_id, actor_role, action_type, target_type, target_id, reason, metadata
		)
		values ($1::uuid, $2, $3, $4, $5::uuid, $6, $7::jsonb)
	`, event.ActorID, event.ActorRole, event.ActionType, event.TargetType, event.TargetID, event.Reason, string(metadata))
	return err
}

func (s *Store) CountReportGroups(ctx context.Context, status *string, targetType *string) (int64, error) {
	where, args := adminReportFilter(status, targetType)
	var count int64
	err := s.pool.QueryRow(ctx, `
		select count(*)
		from (
			select r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id) as target_id
			from private.reports r
			`+where+`
			group by r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id)
		) grouped
	`, args...).Scan(&count)
	return count, err
}

func (s *Store) ListReportGroupsWithCount(ctx context.Context, status *string, targetType *string, limit int, offset int) ([]admin.ReportGroup, int64, error) {
	where, args := adminReportFilter(status, targetType)
	args = append(args, limit, offset)
	rows, err := s.pool.Query(ctx, `
		select
			r.target_type,
			coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id)::text as target_id,
			min(r.status) as status,
			count(*)::bigint as report_count,
			min(r.created_at) as first_reported_at,
			max(r.created_at) as latest_reported_at,
			max(left(r.reason, 160)) as target_preview,
			count(*) over()::bigint as total_count
		from private.reports r
		`+where+`
		group by r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id)
		order by max(r.created_at) desc
		limit $`+strconv.Itoa(len(args)-1)+` offset $`+strconv.Itoa(len(args))+`
	`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	groups := []admin.ReportGroup{}
	var total int64
	for rows.Next() {
		var group admin.ReportGroup
		var firstReportedAt pgtype.Timestamptz
		var latestReportedAt pgtype.Timestamptz
		if err := rows.Scan(
			&group.TargetType,
			&group.TargetID,
			&group.Status,
			&group.ReportCount,
			&firstReportedAt,
			&latestReportedAt,
			&group.TargetPreview,
			&total,
		); err != nil {
			return nil, 0, err
		}
		if firstReportedAt.Valid {
			group.FirstReportedAt = firstReportedAt.Time
		}
		if latestReportedAt.Valid {
			group.LatestReportedAt = latestReportedAt.Time
		}
		groups = append(groups, group)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(groups) == 0 && offset > 0 {
		total, err = s.CountReportGroups(ctx, status, targetType)
		if err != nil {
			return nil, 0, err
		}
	}
	return groups, total, nil
}

func (s *Store) ListReportGroups(ctx context.Context, status *string, targetType *string, limit int, offset int) ([]admin.ReportGroup, error) {
	where, args := adminReportFilter(status, targetType)
	args = append(args, limit, offset)
	rows, err := s.pool.Query(ctx, `
		select
			r.target_type,
			coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id)::text as target_id,
			min(r.status) as status,
			count(*)::bigint as report_count,
			min(r.created_at) as first_reported_at,
			max(r.created_at) as latest_reported_at,
			max(left(r.reason, 160)) as target_preview
		from private.reports r
		`+where+`
		group by r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id)
		order by max(r.created_at) desc
		limit $`+strconv.Itoa(len(args)-1)+` offset $`+strconv.Itoa(len(args))+`
	`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []admin.ReportGroup{}
	for rows.Next() {
		group, err := scanAdminReportGroup(rows)
		if err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	return groups, rows.Err()
}

func (s *Store) ResolveReportTarget(ctx context.Context, targetType string, targetID string) (*admin.ReportTarget, error) {
	switch targetType {
	case "post":
		return s.resolvePostReportTarget(ctx, targetID)
	case "review":
		return s.resolveReviewReportTarget(ctx, targetID)
	case "comment":
		return s.resolveCommentReportTarget(ctx, targetID)
	case "user":
		return s.resolveUserReportTarget(ctx, targetID)
	default:
		return nil, nil
	}
}

func (s *Store) resolvePostReportTarget(ctx context.Context, targetID string) (*admin.ReportTarget, error) {
	row := s.pool.QueryRow(ctx, `
		select
			p.id::text, p.body, p.created_at, p.deleted_at,
			u.id::text as author_id, u.username as author_username, u.avatar_url as author_avatar, u.role::text as author_role,
			m.media_type::text as media_type, m.tmdb_id, m.title as media_title, m.poster_path
		from public.posts p
		join public.users u on u.id = p.user_id
		left join public.media m on m.id = p.media_id
		where p.id = $1::uuid
	`, targetID)
	var id string
	var body *string
	var createdAt pgtype.Timestamptz
	var deletedAt pgtype.Timestamptz
	author := admin.ActorSummary{}
	media := admin.MediaSummary{}
	var mediaType *string
	var mediaTMDB pgtype.Int8
	var mediaTitle *string
	if err := row.Scan(&id, &body, &createdAt, &deletedAt, &author.ID, &author.Username, &author.AvatarURL, &author.Role, &mediaType, &mediaTMDB, &mediaTitle, &media.PosterPath); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	title := "Post by " + author.Username
	var mediaPtr *admin.MediaSummary
	if mediaType != nil {
		media.MediaType = *mediaType
		media.TMDBID = mediaTMDB.Int64
		media.Title = pointerString(mediaTitle)
		media.MediaVariant = "main"
		mediaPtr = &media
		if media.Title != "" {
			title = "Post about " + media.Title
		}
	}
	target := admin.ReportTarget{
		TargetType: "post",
		TargetID:   id,
		Title:      title,
		Body:       body,
		Status:     activeDeletedStatus(deletedAt),
		URL:        stringPtr("/posts/" + id),
		Author:     &author,
		Media:      mediaPtr,
		DeletedAt:  timePointer(deletedAt),
	}
	if createdAt.Valid {
		target.CreatedAt = createdAt.Time
	}
	return &target, nil
}

func (s *Store) resolveReviewReportTarget(ctx context.Context, targetID string) (*admin.ReportTarget, error) {
	row := s.pool.QueryRow(ctx, `
		select
			r.id::text, r.body, r.target_type as review_target_type, r.season_number, r.episode_number,
			r.created_at, r.deleted_at,
			u.id::text as author_id, u.username as author_username, u.avatar_url as author_avatar, u.role::text as author_role,
			m.media_type::text as media_type, m.tmdb_id, m.title as media_title, m.poster_path
		from public.reviews r
		join public.users u on u.id = r.user_id
		join public.media m on m.id = r.media_id
		where r.id = $1::uuid
	`, targetID)
	var id string
	var body *string
	var reviewTargetType *string
	var seasonNumber *int
	var episodeNumber *int
	var createdAt pgtype.Timestamptz
	var deletedAt pgtype.Timestamptz
	author := admin.ActorSummary{}
	media := admin.MediaSummary{MediaVariant: "main"}
	if err := row.Scan(&id, &body, &reviewTargetType, &seasonNumber, &episodeNumber, &createdAt, &deletedAt, &author.ID, &author.Username, &author.AvatarURL, &author.Role, &media.MediaType, &media.TMDBID, &media.Title, &media.PosterPath); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	target := admin.ReportTarget{
		TargetType:       "review",
		TargetID:         id,
		Title:            reviewReportTitle(media.Title, reviewTargetType, seasonNumber, episodeNumber),
		Body:             body,
		Status:           activeDeletedStatus(deletedAt),
		URL:              stringPtr("/reviews/" + id),
		Author:           &author,
		Media:            &media,
		ReviewTargetType: reviewTargetType,
		SeasonNumber:     seasonNumber,
		EpisodeNumber:    episodeNumber,
		DeletedAt:        timePointer(deletedAt),
	}
	if createdAt.Valid {
		target.CreatedAt = createdAt.Time
	}
	return &target, nil
}

func (s *Store) resolveCommentReportTarget(ctx context.Context, targetID string) (*admin.ReportTarget, error) {
	row := s.pool.QueryRow(ctx, `
		select
			c.id::text, c.body, c.target_type::text as comment_target_type, c.post_id::text, c.review_id::text,
			c.created_at, c.deleted_at,
			u.id::text as author_id, u.username as author_username, u.avatar_url as author_avatar, u.role::text as author_role,
			coalesce(pm.media_type::text, rm.media_type::text) as media_type,
			coalesce(pm.tmdb_id, rm.tmdb_id) as tmdb_id,
			coalesce(pm.title, rm.title) as media_title,
			coalesce(pm.poster_path, rm.poster_path) as poster_path
		from public.comments c
		join public.users u on u.id = c.author_id
		left join public.posts p on p.id = c.post_id
		left join public.media pm on pm.id = p.media_id
		left join public.reviews rv on rv.id = c.review_id
		left join public.media rm on rm.id = rv.media_id
		where c.id = $1::uuid
	`, targetID)
	var id string
	var body *string
	var commentTargetType string
	var postID *string
	var reviewID *string
	var createdAt pgtype.Timestamptz
	var deletedAt pgtype.Timestamptz
	author := admin.ActorSummary{}
	media := admin.MediaSummary{MediaVariant: "main"}
	var mediaType *string
	var mediaTMDB pgtype.Int8
	var mediaTitle *string
	if err := row.Scan(&id, &body, &commentTargetType, &postID, &reviewID, &createdAt, &deletedAt, &author.ID, &author.Username, &author.AvatarURL, &author.Role, &mediaType, &mediaTMDB, &mediaTitle, &media.PosterPath); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var mediaPtr *admin.MediaSummary
	if mediaType != nil {
		media.MediaType = *mediaType
		media.TMDBID = mediaTMDB.Int64
		media.Title = pointerString(mediaTitle)
		mediaPtr = &media
	}
	target := admin.ReportTarget{
		TargetType: "comment",
		TargetID:   id,
		Title:      commentReportTitle(commentTargetType, pointerString(mediaTitle)),
		Body:       body,
		Status:     activeDeletedStatus(deletedAt),
		URL:        commentReportURL(commentTargetType, postID, reviewID, id),
		Author:     &author,
		Media:      mediaPtr,
		DeletedAt:  timePointer(deletedAt),
	}
	if createdAt.Valid {
		target.CreatedAt = createdAt.Time
	}
	return &target, nil
}

func (s *Store) resolveUserReportTarget(ctx context.Context, targetID string) (*admin.ReportTarget, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, username, avatar_url, role::text, account_status::text, created_at
		from public.users
		where id = $1::uuid
	`, targetID)
	var id string
	var username string
	var avatarURL *string
	var role string
	var accountStatus string
	var createdAt pgtype.Timestamptz
	if err := row.Scan(&id, &username, &avatarURL, &role, &accountStatus, &createdAt); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	target := admin.ReportTarget{
		TargetType: "user",
		TargetID:   id,
		Title:      "User @" + username,
		Status:     accountStatus,
		URL:        stringPtr("/u/" + url.PathEscape(username)),
		Author:     &admin.ActorSummary{ID: id, Username: username, AvatarURL: avatarURL, Role: role},
	}
	if createdAt.Valid {
		target.CreatedAt = createdAt.Time
	}
	return &target, nil
}

func (s *Store) ResolveTargetOwner(ctx context.Context, targetType string, targetID string) (*admin.ActorSummary, error) {
	sql := ""
	switch targetType {
	case "user":
		sql = `select id::text, username, avatar_url, role::text from public.users where id = $1::uuid`
	case "post":
		sql = `select u.id::text, u.username, u.avatar_url, u.role::text from public.posts p join public.users u on u.id = p.user_id where p.id = $1::uuid`
	case "review":
		sql = `select u.id::text, u.username, u.avatar_url, u.role::text from public.reviews r join public.users u on u.id = r.user_id where r.id = $1::uuid`
	case "comment":
		sql = `select u.id::text, u.username, u.avatar_url, u.role::text from public.comments c join public.users u on u.id = c.author_id where c.id = $1::uuid`
	default:
		return nil, nil
	}
	var actor admin.ActorSummary
	if err := s.pool.QueryRow(ctx, sql, targetID).Scan(&actor.ID, &actor.Username, &actor.AvatarURL, &actor.Role); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return &actor, nil
}

func (s *Store) ListReportEntries(ctx context.Context, targetType string, targetID string) ([]admin.ReportEntry, error) {
	col, ok := reportTargetColumn(targetType)
	if !ok {
		return []admin.ReportEntry{}, nil
	}
	rows, err := s.pool.Query(ctx, `
		select
			r.id::text, r.reason, r.status, r.created_at,
			u.id::text as reporter_id, u.username as reporter_username, u.avatar_url as reporter_avatar, u.role::text as reporter_role
		from private.reports r
		join public.users u on u.id = r.reporter_id
		where r.target_type = $1
			and r.`+col+` = $2::uuid
		order by r.created_at desc
	`, targetType, targetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []admin.ReportEntry{}
	for rows.Next() {
		entry, err := scanAdminReportEntry(rows, targetType, targetID)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *Store) BatchListReportEntries(ctx context.Context, groups []admin.ReportGroup) ([][]admin.ReportEntry, error) {
	if len(groups) == 0 {
		return nil, nil
	}
	result := make([][]admin.ReportEntry, len(groups))
	var batch pgx.Batch
	queuedIndices := make([]int, 0, len(groups))
	for i, group := range groups {
		col, ok := reportTargetColumn(group.TargetType)
		if !ok {
			result[i] = []admin.ReportEntry{}
			continue
		}
		batch.Queue(`
			select
				r.id::text, r.reason, r.status, r.created_at,
				u.id::text as reporter_id, u.username as reporter_username, u.avatar_url as reporter_avatar, u.role::text as reporter_role
			from private.reports r
			join public.users u on u.id = r.reporter_id
			where r.target_type = $1
				and r.`+col+` = $2::uuid
			order by r.created_at desc
		`, group.TargetType, group.TargetID)
		queuedIndices = append(queuedIndices, i)
	}
	if len(queuedIndices) == 0 {
		return result, nil
	}
	br := s.pool.SendBatch(ctx, &batch)
	for _, idx := range queuedIndices {
		group := groups[idx]
		rows, err := br.Query()
		if err != nil {
			_ = br.Close()
			return nil, err
		}
		entries := []admin.ReportEntry{}
		for rows.Next() {
			entry, err := scanAdminReportEntry(rows, group.TargetType, group.TargetID)
			if err != nil {
				rows.Close()
				_ = br.Close()
				return nil, err
			}
			entries = append(entries, entry)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			_ = br.Close()
			return nil, err
		}
		rows.Close()
		result[idx] = entries
	}
	if err := br.Close(); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Store) CountAuditLog(ctx context.Context, actionType *string, targetType *string) (int64, error) {
	where, args := adminAuditFilter(actionType, targetType)
	var count int64
	err := s.pool.QueryRow(ctx, `
		select count(*)
		from private.admin_audit_log a
		`+where+`
	`, args...).Scan(&count)
	return count, err
}

func (s *Store) ListAuditLog(ctx context.Context, actionType *string, targetType *string, limit int, offset int) ([]admin.AuditLogEntry, error) {
	where, args := adminAuditFilter(actionType, targetType)
	args = append(args, limit, offset)
	rows, err := s.pool.Query(ctx, `
		select a.id::text, a.actor_id::text, actor.username as actor_username, a.actor_role,
			a.action_type, a.target_type, a.target_id::text,
			a.reason, a.metadata::text as metadata, a.ip_address, a.user_agent, a.created_at
		from private.admin_audit_log a
		left join public.users actor on actor.id = a.actor_id
		`+where+`
		order by a.created_at desc, a.id desc
		limit $`+strconv.Itoa(len(args)-1)+` offset $`+strconv.Itoa(len(args))+`
	`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []admin.AuditLogEntry{}
	for rows.Next() {
		entry, err := scanAdminAuditLog(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func scanAdminReportGroup(row rowScanner) (admin.ReportGroup, error) {
	var group admin.ReportGroup
	var firstReportedAt pgtype.Timestamptz
	var latestReportedAt pgtype.Timestamptz
	if err := row.Scan(
		&group.TargetType,
		&group.TargetID,
		&group.Status,
		&group.ReportCount,
		&firstReportedAt,
		&latestReportedAt,
		&group.TargetPreview,
	); err != nil {
		return admin.ReportGroup{}, err
	}
	if firstReportedAt.Valid {
		group.FirstReportedAt = firstReportedAt.Time
	}
	if latestReportedAt.Valid {
		group.LatestReportedAt = latestReportedAt.Time
	}
	return group, nil
}

func scanAdminReportEntry(row rowScanner, targetType string, targetID string) (admin.ReportEntry, error) {
	var entry admin.ReportEntry
	var createdAt pgtype.Timestamptz
	if err := row.Scan(
		&entry.ID,
		&entry.Reason,
		&entry.Status,
		&createdAt,
		&entry.Reporter.ID,
		&entry.Reporter.Username,
		&entry.Reporter.AvatarURL,
		&entry.Reporter.Role,
	); err != nil {
		return admin.ReportEntry{}, err
	}
	entry.TargetType = targetType
	entry.TargetID = targetID
	if createdAt.Valid {
		entry.CreatedAt = createdAt.Time
	}
	return entry, nil
}

func scanAdminAuditLog(row rowScanner) (admin.AuditLogEntry, error) {
	var entry admin.AuditLogEntry
	var metadataText *string
	var createdAt pgtype.Timestamptz
	if err := row.Scan(
		&entry.ID,
		&entry.ActorID,
		&entry.ActorUsername,
		&entry.ActorRole,
		&entry.ActionType,
		&entry.TargetType,
		&entry.TargetID,
		&entry.Reason,
		&metadataText,
		&entry.IPAddress,
		&entry.UserAgent,
		&createdAt,
	); err != nil {
		return admin.AuditLogEntry{}, err
	}
	entry.Metadata = map[string]any{}
	if metadataText != nil && strings.TrimSpace(*metadataText) != "" {
		_ = json.Unmarshal([]byte(*metadataText), &entry.Metadata)
	}
	if createdAt.Valid {
		entry.CreatedAt = createdAt.Time
	}
	return entry, nil
}

func adminReportFilter(status *string, targetType *string) (string, []any) {
	where := "where 1 = 1"
	args := []any{}
	if status != nil {
		args = append(args, *status)
		where += " and r.status = $" + strconv.Itoa(len(args))
	}
	if targetType != nil {
		args = append(args, *targetType)
		where += " and r.target_type = $" + strconv.Itoa(len(args))
	}
	return where, args
}

func adminAuditFilter(actionType *string, targetType *string) (string, []any) {
	where := "where 1 = 1"
	args := []any{}
	if actionType != nil {
		args = append(args, *actionType)
		where += " and a.action_type = $" + strconv.Itoa(len(args))
	}
	if targetType != nil {
		args = append(args, *targetType)
		where += " and a.target_type = $" + strconv.Itoa(len(args))
	}
	return where, args
}

func activeDeletedStatus(deletedAt pgtype.Timestamptz) string {
	if deletedAt.Valid {
		return "deleted"
	}
	return "active"
}

func reviewReportTitle(mediaTitle string, reviewTargetType *string, seasonNumber *int, episodeNumber *int) string {
	if reviewTargetType != nil && *reviewTargetType == "episode" && seasonNumber != nil && episodeNumber != nil {
		return "Episode review of " + mediaTitle + " S" + strconv.Itoa(*seasonNumber) + "E" + strconv.Itoa(*episodeNumber)
	}
	if reviewTargetType != nil && *reviewTargetType == "season" && seasonNumber != nil {
		return "Season review of " + mediaTitle + " S" + strconv.Itoa(*seasonNumber)
	}
	return "Review of " + mediaTitle
}

func commentReportTitle(commentTargetType string, mediaTitle string) string {
	targetLabel := "post"
	if commentTargetType == "review" {
		targetLabel = "review"
	}
	if mediaTitle == "" {
		return "Comment on " + targetLabel
	}
	return "Comment on " + targetLabel + " about " + mediaTitle
}

func commentReportURL(commentTargetType string, postID *string, reviewID *string, commentID string) *string {
	if commentTargetType == "review" && reviewID != nil {
		return stringPtr("/reviews/" + *reviewID + "#comment-" + commentID)
	}
	if postID != nil {
		return stringPtr("/posts/" + *postID + "#comment-" + commentID)
	}
	return nil
}

func stringPtr(value string) *string {
	return &value
}
