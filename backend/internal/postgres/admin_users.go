package postgres

import (
	"context"
	"errors"
	"quacktrack/backend/internal/admin"

	"github.com/jackc/pgx/v5"
)

func (s *Store) LookupAdminUser(ctx context.Context, identifier string) (*admin.UserDetail, error) {
	row := s.pool.QueryRow(ctx, `
		select
			u.id::text, u.username, u.email, u.role::text as role, u.account_status::text as account_status,
			u.email_verified_at is not null as email_verified,
			u.created_at, u.suspended_until, u.ban_delete_after, u.moderation_reason,
			(select count(*)::bigint from private.moderation_warnings w where w.user_id = u.id) as warning_count,
			(select count(*)::bigint from private.user_sessions s where s.user_id = u.id and s.revoked_at is null and s.expires_at > now()) as active_session_count
		from public.users u
		where lower(u.email) = lower($1)
			or lower(u.username) = lower($1)
		limit 1
	`, identifier)
	user, err := scanAdminUserDetail(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (s *Store) FindAdminTargetUser(ctx context.Context, userID string) (admin.TargetUser, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, email, username, role::text as role, account_status::text as account_status, avatar_url, banner_url
		from public.users
		where id = $1::uuid
	`, userID)
	return found(scanAdminTargetUser(row))
}

func (s *Store) CreateAdminAccountNotification(ctx context.Context, recipientID string, notificationType string, preview string) error {
	_, err := s.pool.Exec(ctx, `
		insert into public.notifications (
			recipient_id, actor_id, notification_type, preview
		)
		values ($1::uuid, null, $2::public.notification_type, $3)
	`, recipientID, notificationType, preview)
	return err
}

func (s *Store) SuspendAdminUser(ctx context.Context, restriction admin.UserRestriction) (bool, error) {
	return suspendUser(ctx, s.pool, restriction, false)
}

// suspendUser with keepStricter leaves a ban or a longer suspension in place.
func suspendUser(ctx context.Context, db querier, restriction admin.UserRestriction, keepStricter bool) (bool, error) {
	tag, err := db.Exec(ctx, `
		update public.users
		set account_status = 'suspended'::public.account_status,
			suspended_until = $3,
			moderation_reason = $4,
			restriction_started_at = now(),
			restriction_actioned_by = $2::uuid,
			ban_delete_after = null
		where id = $1::uuid
			and not ($5 and (
				account_status = 'banned'::public.account_status
				or coalesce(suspended_until > $3, false)
			))
	`, restriction.UserID, restriction.ActorID, restriction.Until, restriction.Reason, keepStricter)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) BanAdminUser(ctx context.Context, restriction admin.UserRestriction) (bool, error) {
	return banUser(ctx, s.pool, restriction)
}

func banUser(ctx context.Context, db querier, restriction admin.UserRestriction) (bool, error) {
	tag, err := db.Exec(ctx, `
		update public.users
		set account_status = 'banned'::public.account_status,
			suspended_until = null,
			moderation_reason = $4,
			restriction_started_at = now(),
			restriction_actioned_by = $2::uuid,
			ban_delete_after = $3
		where id = $1::uuid
	`, restriction.UserID, restriction.ActorID, restriction.Until, restriction.Reason)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) ClearAdminUserRestriction(ctx context.Context, userID string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		update public.users
		set account_status = 'active'::public.account_status,
			suspended_until = null,
			moderation_reason = null,
			restriction_started_at = null,
			restriction_actioned_by = null,
			ban_delete_after = null
		where id = $1::uuid
	`, userID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) AnonymizeAdminUser(ctx context.Context, userID string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		update public.users
		set username = concat('deleted_', left(replace(id::text, '-', ''), 12)),
			email = concat('deleted-', id::text, '@quacktrack.local'),
			bio = '',
			avatar_url = null,
			banner_url = null,
			is_active = false
		where id = $1::uuid
	`, userID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) ChangeAdminUserRole(ctx context.Context, userID string, role string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		update public.users
		set role = $2::public.user_role
		where id = $1::uuid
	`, userID, role)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func scanAdminUserDetail(row pgx.Row) (admin.UserDetail, error) {
	var user admin.UserDetail
	if err := row.Scan(
		&user.ID,
		&user.Username,
		&user.Email,
		&user.Role,
		&user.AccountStatus,
		&user.EmailVerified,
		&user.CreatedAt,
		&user.SuspendedUntil,
		&user.BanDeleteAfter,
		&user.ModerationReason,
		&user.WarningCount,
		&user.ActiveSessionCount,
	); err != nil {
		return admin.UserDetail{}, err
	}
	return user, nil
}

func scanAdminTargetUser(row pgx.Row) (admin.TargetUser, error) {
	var user admin.TargetUser
	if err := row.Scan(
		&user.ID,
		&user.Email,
		&user.Username,
		&user.Role,
		&user.AccountStatus,
		&user.AvatarURL,
		&user.BannerURL,
	); err != nil {
		return admin.TargetUser{}, err
	}
	return user, nil
}
