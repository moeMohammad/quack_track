package postgres

import (
	"context"
	"errors"
	"quacktrack/backend/internal/reports"

	"github.com/jackc/pgx/v5"
)

func (s *Store) FindReportPostTarget(ctx context.Context, postID string) (reports.PostTarget, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select p.user_id::text,
			exists (
				select 1
				from public.activity_events ae
				where ae.post_id = p.id
					and ae.activity_type <> 'post_created'::public.activity_type
			) as generated
		from public.posts p
		join public.users u on u.id = p.user_id
		where p.id = $1::uuid
			and p.deleted_at is null
			and u.is_active = true
	`, postID)
	var target reports.PostTarget
	if err := row.Scan(&target.AuthorID, &target.Generated); errors.Is(err, pgx.ErrNoRows) {
		return reports.PostTarget{}, false, nil
	} else if err != nil {
		return reports.PostTarget{}, false, err
	}
	return target, true, nil
}

func (s *Store) FindReviewAuthor(ctx context.Context, reviewID string) (string, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select r.user_id::text
		from public.reviews r
		join public.users u on u.id = r.user_id
		where r.id = $1::uuid
			and r.deleted_at is null
			and u.is_active = true
	`, reviewID)
	var authorID string
	if err := row.Scan(&authorID); errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	} else if err != nil {
		return "", false, err
	}
	return authorID, true, nil
}

func (s *Store) FindCommentAuthor(ctx context.Context, commentID string) (string, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select c.author_id::text
		from public.comments c
		join public.users u on u.id = c.author_id
		where c.id = $1::uuid
			and c.deleted_at is null
			and u.is_active = true
	`, commentID)
	var authorID string
	if err := row.Scan(&authorID); errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	} else if err != nil {
		return "", false, err
	}
	return authorID, true, nil
}

func (s *Store) FindActiveUser(ctx context.Context, userID string) (string, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text
		from public.users
		where id = $1::uuid
			and is_active = true
	`, userID)
	var id string
	if err := row.Scan(&id); errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	} else if err != nil {
		return "", false, err
	}
	return id, true, nil
}

func (s *Store) PersistReport(ctx context.Context, report reports.Report) error {
	switch report.TargetType {
	case "post":
		_, err := s.pool.Exec(ctx, `
			insert into private.reports (reporter_id, target_type, post_id, reason)
			values ($1::uuid, 'post', $2::uuid, $3)
			on conflict do nothing
		`, report.ReporterID, report.TargetID, report.Reason)
		return err
	case "review":
		_, err := s.pool.Exec(ctx, `
			insert into private.reports (reporter_id, target_type, review_id, reason)
			values ($1::uuid, 'review', $2::uuid, $3)
			on conflict do nothing
		`, report.ReporterID, report.TargetID, report.Reason)
		return err
	case "comment":
		_, err := s.pool.Exec(ctx, `
			insert into private.reports (reporter_id, target_type, comment_id, reason)
			values ($1::uuid, 'comment', $2::uuid, $3)
			on conflict do nothing
		`, report.ReporterID, report.TargetID, report.Reason)
		return err
	case "user":
		_, err := s.pool.Exec(ctx, `
			insert into private.reports (reporter_id, target_type, reported_user_id, reason)
			values ($1::uuid, 'user', $2::uuid, $3)
			on conflict do nothing
		`, report.ReporterID, report.TargetID, report.Reason)
		return err
	default:
		return reports.NewHTTPError(400, "Unsupported report target")
	}
}
