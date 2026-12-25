package postgres

import (
	"context"
	"quacktrack/backend/internal/admin"
	"quacktrack/backend/internal/moderation"

	"github.com/jackc/pgx/v5"
)

func (s *Store) FindPostModerationTarget(ctx context.Context, postID string) (moderation.Target, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select u.id::text, u.email, u.username, u.role::text,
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
	err := row.Scan(&target.UserID, &target.Email, &target.Username, &target.Role, &target.Generated)
	target.ID = postID
	return found(target, err)
}

func (s *Store) FindReviewModerationTarget(ctx context.Context, reviewID string) (moderation.Target, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select u.id::text, u.email, u.username, u.role::text
		from public.reviews r
		join public.users u on u.id = r.user_id
		where r.id = $1::uuid
			and r.deleted_at is null
	`, reviewID)
	var target moderation.Target
	err := row.Scan(&target.UserID, &target.Email, &target.Username, &target.Role)
	target.ID = reviewID
	return found(target, err)
}

func (s *Store) ModerationTx(ctx context.Context, fn func(moderation.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(moderationTx{tx})
	})
}

type moderationTx struct {
	tx pgx.Tx
}

func (t moderationTx) DeletePost(ctx context.Context, actorID string, postID string, reason *string) (bool, error) {
	return softDelete(ctx, t.tx, "public.posts", actorID, postID, reason)
}

func (t moderationTx) DeleteReview(ctx context.Context, actorID string, reviewID string, reason *string) (bool, error) {
	return softDelete(ctx, t.tx, "public.reviews", actorID, reviewID, reason)
}

// softDelete concatenates table into the statement: pass only fixed names.
func softDelete(ctx context.Context, db querier, table string, actorID string, id string, reason *string) (bool, error) {
	tag, err := db.Exec(ctx, `
		update `+table+`
		set deleted_at = now(),
			deleted_by = $1::uuid,
			deletion_reason = $2
		where id = $3::uuid
			and deleted_at is null
	`, actorID, reason, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (t moderationTx) CreateDeletionNotification(ctx context.Context, notification moderation.Notification) error {
	_, err := t.tx.Exec(ctx, `
		insert into public.notifications (
			recipient_id, actor_id, notification_type, post_id, review_id, preview
		)
		values ($1::uuid, null, $2::public.notification_type, $3::uuid, $4::uuid, $5)
	`, notification.RecipientID, notification.NotificationType, notification.PostID, notification.ReviewID, nullableString(notification.Preview))
	return err
}

func (t moderationTx) CreateModerationWarning(ctx context.Context, warning moderation.Warning) (int, error) {
	// Warnings issued to the same user at once must each see the others, or the
	// count misses a sanction.
	if _, err := t.tx.Exec(ctx, `select 1 from public.users where id = $1::uuid for no key update`, warning.UserID); err != nil {
		return 0, err
	}
	return createModerationWarning(ctx, t.tx, warning)
}

func (s *Store) CreateModerationWarning(ctx context.Context, warning moderation.Warning) (int, error) {
	return createModerationWarning(ctx, s.pool, warning)
}

func createModerationWarning(ctx context.Context, db querier, warning moderation.Warning) (int, error) {
	var count int
	if err := db.QueryRow(ctx, `
		with inserted as (
			insert into private.moderation_warnings (
				user_id, issued_by, source_type, source_post_id, source_review_id, reason
			)
			values ($1::uuid, $2::uuid, $3, $4::uuid, $5::uuid, $6)
			returning id
		)
		select (
			(select count(*) from private.moderation_warnings where user_id = $1::uuid)
			+ (select count(*) from inserted)
		)::int
	`, warning.UserID, warning.IssuedBy, warning.SourceType, warning.SourcePostID, warning.SourceReviewID, warning.Reason).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (t moderationTx) SuspendUserForModeration(ctx context.Context, restriction moderation.Restriction) (bool, error) {
	return suspendUser(ctx, t.tx, admin.UserRestriction(restriction), true)
}

func (t moderationTx) BanUserForModeration(ctx context.Context, restriction moderation.Restriction) error {
	_, err := banUser(ctx, t.tx, admin.UserRestriction(restriction))
	return err
}

func (t moderationTx) RevokeUserSessions(ctx context.Context, userID string) error {
	return revokeUserSessions(ctx, t.tx, userID)
}

func (s *Store) RevokeUserSessions(ctx context.Context, userID string) error {
	return revokeUserSessions(ctx, s.pool, userID)
}

func revokeUserSessions(ctx context.Context, db querier, userID string) error {
	_, err := db.Exec(ctx, `
		update private.user_sessions
		set revoked_at = now()
		where user_id = $1::uuid
			and revoked_at is null
			and expires_at > now()
	`, userID)
	return err
}
