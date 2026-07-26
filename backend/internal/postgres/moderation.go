package postgres

import (
	"context"
	"errors"
	"quacktrack/backend/internal/moderation"

	"github.com/jackc/pgx/v5"
)

func (s *Store) FindPostModerationTarget(ctx context.Context, postID string) (moderation.Target, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select u.id::text, u.email, u.username,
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
	`, postID)
	var target moderation.Target
	if err := row.Scan(&target.UserID, &target.Email, &target.Username, &target.Generated); errors.Is(err, pgx.ErrNoRows) {
		return moderation.Target{}, false, nil
	} else if err != nil {
		return moderation.Target{}, false, err
	}
	target.ID = postID
	return target, true, nil
}

func (s *Store) FindReviewModerationTarget(ctx context.Context, reviewID string) (moderation.Target, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select u.id::text, u.email, u.username
		from public.reviews r
		join public.users u on u.id = r.user_id
		where r.id = $1::uuid
			and r.deleted_at is null
	`, reviewID)
	var target moderation.Target
	if err := row.Scan(&target.UserID, &target.Email, &target.Username); errors.Is(err, pgx.ErrNoRows) {
		return moderation.Target{}, false, nil
	} else if err != nil {
		return moderation.Target{}, false, err
	}
	target.ID = reviewID
	return target, true, nil
}

func (s *Store) DeletePost(ctx context.Context, actorID string, postID string, reason *string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		update public.posts
		set deleted_at = now(),
			deleted_by = $1::uuid,
			deletion_reason = $2,
			updated_at = now()
		where id = $3::uuid
			and deleted_at is null
	`, actorID, reason, postID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) DeleteReview(ctx context.Context, actorID string, reviewID string, reason *string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		update public.reviews
		set deleted_at = now(),
			deleted_by = $1::uuid,
			deletion_reason = $2,
			updated_at = now()
		where id = $3::uuid
			and deleted_at is null
	`, actorID, reason, reviewID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) CreateDeletionNotification(ctx context.Context, notification moderation.Notification) error {
	_, err := s.pool.Exec(ctx, `
		insert into public.notifications (
			recipient_id, actor_id, notification_type, post_id, review_id, preview
		)
		values ($1::uuid, null, $2::public.notification_type, $3::uuid, $4::uuid, $5)
	`, notification.RecipientID, notification.NotificationType, notification.PostID, notification.ReviewID, nullableString(notification.Preview))
	return err
}

func (s *Store) CreateModerationWarning(ctx context.Context, warning moderation.Warning) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	if _, err := tx.Exec(ctx, `
		insert into private.moderation_warnings (
			user_id, issued_by, source_type, source_post_id, source_review_id, reason
		)
		values ($1::uuid, $2::uuid, $3, $4::uuid, $5::uuid, $6)
	`, warning.UserID, warning.IssuedBy, warning.SourceType, warning.SourcePostID, warning.SourceReviewID, warning.Reason); err != nil {
		return 0, err
	}
	var count int
	if err := tx.QueryRow(ctx, `
		select count(*)::int
		from private.moderation_warnings
		where user_id = $1::uuid
	`, warning.UserID).Scan(&count); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) SuspendUserForModeration(ctx context.Context, restriction moderation.Restriction) error {
	_, err := s.pool.Exec(ctx, `
		update public.users
		set account_status = 'suspended'::public.account_status,
			suspended_until = $3,
			moderation_reason = $4,
			restriction_started_at = now(),
			restriction_actioned_by = $2::uuid,
			ban_delete_after = null,
			updated_at = now()
		where id = $1::uuid
	`, restriction.UserID, restriction.ActorID, restriction.Until, restriction.Reason)
	return err
}

func (s *Store) BanUserForModeration(ctx context.Context, restriction moderation.Restriction) error {
	_, err := s.pool.Exec(ctx, `
		update public.users
		set account_status = 'banned'::public.account_status,
			suspended_until = null,
			moderation_reason = $4,
			restriction_started_at = now(),
			restriction_actioned_by = $2::uuid,
			ban_delete_after = $3,
			updated_at = now()
		where id = $1::uuid
	`, restriction.UserID, restriction.ActorID, restriction.Until, restriction.Reason)
	return err
}

func (s *Store) RevokeUserSessions(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `
		update private.user_sessions
		set revoked_at = now()
		where user_id = $1::uuid
			and revoked_at is null
			and expires_at > now()
	`, userID)
	return err
}
