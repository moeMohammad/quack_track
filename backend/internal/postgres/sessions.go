package postgres

import (
	"context"
	"errors"
	"quacktrack/backend/internal/app"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Store) FindUserBySessionHash(ctx context.Context, sessionHash string, now time.Time) (app.User, time.Time, error) {
	row := s.pool.QueryRow(ctx, `
		select u.id::text, u.email, u.username, u.role::text, u.bio, u.avatar_url, u.banner_url,
			u.email_verified_at, u.is_active, u.account_status::text, u.created_at,
			u.profile_visibility::text, s.last_seen_at
		from private.user_sessions s
		join public.users u on u.id = s.user_id
		where s.token_hash = $1
			and s.revoked_at is null
			and s.expires_at > $2
		limit 1
	`, sessionHash, now)
	return scanSessionUser(row)
}

func scanSessionUser(row rowScanner) (app.User, time.Time, error) {
	var user app.User
	var emailVerifiedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	var lastSeenAt pgtype.Timestamptz
	err := row.Scan(
		&user.ID,
		&user.Email,
		&user.Username,
		&user.Role,
		&user.Bio,
		&user.AvatarURL,
		&user.BannerURL,
		&emailVerifiedAt,
		&user.IsActive,
		&user.AccountStatus,
		&createdAt,
		&user.ProfileVisibility,
		&lastSeenAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.User{}, time.Time{}, app.ErrSessionNotFound
	}
	if err != nil {
		return app.User{}, time.Time{}, err
	}
	if emailVerifiedAt.Valid {
		user.EmailVerifiedAt = &emailVerifiedAt.Time
	}
	if createdAt.Valid {
		user.CreatedAt = createdAt.Time
	}
	var seen time.Time
	if lastSeenAt.Valid {
		seen = lastSeenAt.Time
	}
	return user, seen, nil
}

func (s *Store) CreateSession(ctx context.Context, session app.Session) error {
	_, err := s.pool.Exec(ctx, `
		insert into private.user_sessions (id, user_id, token_hash, expires_at, last_seen_at, created_at, ip_address, user_agent)
		values ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8)
	`, session.ID, session.UserID, session.TokenHash, session.ExpiresAt, session.LastSeenAt, session.CreatedAt, session.IPAddress, session.UserAgent)
	return err
}

func (s *Store) TouchSession(ctx context.Context, sessionHash string, now time.Time, expiresAt time.Time) error {
	// Throttled to one write per session per hour to keep reads cheap.
	_, err := s.pool.Exec(ctx, `
		update private.user_sessions
		set last_seen_at = $2,
			expires_at = $3
		where token_hash = $1
			and revoked_at is null
			and expires_at > $2
			and last_seen_at < $2 - interval '1 hour'
	`, sessionHash, now, expiresAt)
	return err
}

func (s *Store) RevokeSession(ctx context.Context, sessionHash string, now time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update private.user_sessions
		set revoked_at = $2
		where token_hash = $1
			and revoked_at is null
			and expires_at > $2
	`, sessionHash, now)
	return err
}

func (s *Store) RevokeSessionsForUser(ctx context.Context, userID string, now time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update private.user_sessions
		set revoked_at = $2
		where user_id = $1::uuid
			and revoked_at is null
			and expires_at > $2
	`, userID, now)
	return err
}

func (s *Store) SavePasswordResetToken(ctx context.Context, token app.PasswordResetToken) error {
	_, err := s.pool.Exec(ctx, `
		insert into private.password_reset_tokens (id, user_id, token_hash, expires_at, used_at, created_at)
		values ($1::uuid, $2::uuid, $3, $4, $5, $6)
	`, token.ID, token.UserID, token.TokenHash, token.ExpiresAt, token.UsedAt, token.CreatedAt)
	return err
}

func (s *Store) FindPasswordResetToken(ctx context.Context, tokenHash string) (app.PasswordResetToken, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, user_id::text, token_hash, expires_at, used_at, created_at
		from private.password_reset_tokens
		where token_hash = $1
		limit 1
	`, tokenHash)
	return scanPasswordResetToken(row)
}

func (s *Store) MarkPasswordResetTokenUsed(ctx context.Context, tokenHash string, usedAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update private.password_reset_tokens
		set used_at = coalesce(used_at, $2)
		where token_hash = $1
	`, tokenHash, usedAt)
	return err
}

func (s *Store) MarkUnusedPasswordResetTokensUsedForUser(ctx context.Context, userID string, usedAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update private.password_reset_tokens
		set used_at = coalesce(used_at, $2)
		where user_id = $1::uuid
			and used_at is null
	`, userID, usedAt)
	return err
}

func (s *Store) SaveEmailVerificationToken(ctx context.Context, token app.EmailVerificationToken) error {
	_, err := s.pool.Exec(ctx, `
		insert into private.email_verification_tokens (id, user_id, token_hash, expires_at, used_at, created_at)
		values ($1::uuid, $2::uuid, $3, $4, $5, $6)
	`, token.ID, token.UserID, token.TokenHash, token.ExpiresAt, token.UsedAt, token.CreatedAt)
	return err
}

func (s *Store) FindEmailVerificationToken(ctx context.Context, tokenHash string) (app.EmailVerificationToken, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, user_id::text, token_hash, expires_at, used_at, created_at
		from private.email_verification_tokens
		where token_hash = $1
		limit 1
	`, tokenHash)
	return scanEmailVerificationToken(row)
}

func (s *Store) MarkEmailVerificationTokenUsed(ctx context.Context, tokenHash string, usedAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update private.email_verification_tokens
		set used_at = coalesce(used_at, $2)
		where token_hash = $1
	`, tokenHash, usedAt)
	return err
}

func (s *Store) MarkUnusedEmailVerificationTokensUsedForUser(ctx context.Context, userID string, usedAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update private.email_verification_tokens
		set used_at = coalesce(used_at, $2)
		where user_id = $1::uuid
			and used_at is null
	`, userID, usedAt)
	return err
}

func scanPasswordResetToken(row rowScanner) (app.PasswordResetToken, error) {
	var token app.PasswordResetToken
	var expiresAt pgtype.Timestamptz
	var usedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	err := row.Scan(
		&token.ID,
		&token.UserID,
		&token.TokenHash,
		&expiresAt,
		&usedAt,
		&createdAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.PasswordResetToken{}, app.ErrPasswordResetTokenNotFound
	}
	if err != nil {
		return app.PasswordResetToken{}, err
	}
	if expiresAt.Valid {
		token.ExpiresAt = expiresAt.Time
	}
	token.UsedAt = timePointer(usedAt)
	if createdAt.Valid {
		token.CreatedAt = createdAt.Time
	}
	return token, nil
}

func scanEmailVerificationToken(row rowScanner) (app.EmailVerificationToken, error) {
	var token app.EmailVerificationToken
	var expiresAt pgtype.Timestamptz
	var usedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	err := row.Scan(
		&token.ID,
		&token.UserID,
		&token.TokenHash,
		&expiresAt,
		&usedAt,
		&createdAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.EmailVerificationToken{}, app.ErrEmailVerificationTokenNotFound
	}
	if err != nil {
		return app.EmailVerificationToken{}, err
	}
	if expiresAt.Valid {
		token.ExpiresAt = expiresAt.Time
	}
	token.UsedAt = timePointer(usedAt)
	if createdAt.Valid {
		token.CreatedAt = createdAt.Time
	}
	return token, nil
}
