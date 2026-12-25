package postgres

import (
	"context"
	"quacktrack/backend/internal/reports"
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
	err := row.Scan(&target.AuthorID, &target.Generated)
	return found(target, err)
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
	err := row.Scan(&authorID)
	return found(authorID, err)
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
	err := row.Scan(&authorID)
	return found(authorID, err)
}

func (s *Store) FindActiveUser(ctx context.Context, userID string) (string, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text
		from public.users
		where id = $1::uuid
			and is_active = true
	`, userID)
	var id string
	err := row.Scan(&id)
	return found(id, err)
}

func (s *Store) PersistReport(ctx context.Context, report reports.Report) error {
	col, ok := reportTargetColumn(report.TargetType)
	if !ok {
		return reports.NewHTTPError(400, "Unsupported report target")
	}
	_, err := s.pool.Exec(ctx, `
		insert into private.reports (reporter_id, target_type, `+col+`, reason)
		values ($1::uuid, $2, $3::uuid, $4)
		on conflict do nothing
	`, report.ReporterID, report.TargetType, report.TargetID, report.Reason)
	return err
}
