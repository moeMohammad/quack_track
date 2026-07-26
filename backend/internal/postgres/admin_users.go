package postgres

import (
	"context"
	"errors"
	"quacktrack/backend/internal/admin"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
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
		select id::text, email, username, role::text as role, account_status::text as account_status
		from public.users
		where id = $1::uuid
	`, userID)
	user, err := scanAdminTargetUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return admin.TargetUser{}, false, nil
	}
	if err != nil {
		return admin.TargetUser{}, false, err
	}
	return user, true, nil
}

func (s *Store) CreateAdminModerationWarning(ctx context.Context, warning admin.ModerationWarning) error {
	_, err := s.pool.Exec(ctx, `
		insert into private.moderation_warnings (
			user_id, issued_by, source_type, reason
		)
		values ($1::uuid, $2::uuid, $3, $4)
	`, warning.UserID, warning.ActorID, warning.SourceType, warning.Reason)
	return err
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
	tag, err := s.pool.Exec(ctx, `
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
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) BanAdminUser(ctx context.Context, restriction admin.UserRestriction) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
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
			ban_delete_after = null,
			updated_at = now()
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
			is_active = false,
			updated_at = now()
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
		set role = $2::public.user_role,
			updated_at = now()
		where id = $1::uuid
	`, userID, role)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) RevokeAdminUserSessions(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `
		update private.user_sessions
		set revoked_at = now()
		where user_id = $1::uuid
			and revoked_at is null
			and expires_at > now()
	`, userID)
	return err
}

func scanAdminUserDetail(row rowScanner) (admin.UserDetail, error) {
	var user admin.UserDetail
	var createdAt pgtype.Timestamptz
	var suspendedUntil pgtype.Timestamptz
	var banDeleteAfter pgtype.Timestamptz
	if err := row.Scan(
		&user.ID,
		&user.Username,
		&user.Email,
		&user.Role,
		&user.AccountStatus,
		&user.EmailVerified,
		&createdAt,
		&suspendedUntil,
		&banDeleteAfter,
		&user.ModerationReason,
		&user.WarningCount,
		&user.ActiveSessionCount,
	); err != nil {
		return admin.UserDetail{}, err
	}
	if createdAt.Valid {
		user.CreatedAt = createdAt.Time
	}
	user.SuspendedUntil = timePointer(suspendedUntil)
	user.BanDeleteAfter = timePointer(banDeleteAfter)
	return user, nil
}

func scanAdminTargetUser(row rowScanner) (admin.TargetUser, error) {
	var user admin.TargetUser
	if err := row.Scan(
		&user.ID,
		&user.Email,
		&user.Username,
		&user.Role,
		&user.AccountStatus,
	); err != nil {
		return admin.TargetUser{}, err
	}
	return user, nil
}
