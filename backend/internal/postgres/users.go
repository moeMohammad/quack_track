package postgres

import (
	"context"
	"errors"
	"quacktrack/backend/internal/app"
	"quacktrack/backend/internal/httpapi"
	"quacktrack/backend/internal/profilemedia"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// pgInvalidTextEncoding is SQLSTATE character_not_in_repertoire.
const pgInvalidTextEncoding = "22021"

func (s *Store) CreateUser(ctx context.Context, user app.User, passwordHash string) (app.User, error) {
	row := s.pool.QueryRow(ctx, `
		with created as (
			insert into public.users (email, username, bio, avatar_url, banner_url, age_confirmed_at, terms_accepted_at)
			values ($1, $2, $3, $4, $5, now(), now())
			returning id, email, username, role, bio, avatar_url, banner_url,
				email_verified_at, is_active, account_status, created_at, profile_visibility
		),
		creds as (
			insert into private.user_credentials (user_id, password_hash)
			select id, $6 from created
		)
		select id::text, email, username, role::text, bio, avatar_url, banner_url,
			email_verified_at, is_active, account_status::text, created_at, profile_visibility::text
		from created
	`, user.Email, user.Username, user.Bio, user.AvatarURL, user.BannerURL, passwordHash)
	created, err := scanUser(row)
	if err != nil {
		return app.User{}, mapCreateUserError(err)
	}
	return created, nil
}

func (s *Store) FindUserByIdentifier(ctx context.Context, identifier string) (app.User, app.Credential, error) {
	identifier = strings.TrimSpace(identifier)
	column := "username"
	if strings.Contains(identifier, "@") {
		column = "email"
	}
	row := s.pool.QueryRow(ctx, `
		select u.id::text, u.email, u.username, u.role::text, u.bio, u.avatar_url, u.banner_url,
			u.email_verified_at, u.is_active, u.account_status::text, u.created_at,
			u.profile_visibility::text, c.password_hash
		from public.users u
		join private.user_credentials c on c.user_id = u.id
		where lower(`+column+`) = lower($1)
		limit 1
	`, identifier)
	user, credential, err := scanUserCredential(row)
	if err != nil {
		return app.User{}, app.Credential{}, err
	}
	return user, credential, nil
}

func (s *Store) FindUserByEmail(ctx context.Context, email string) (app.User, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, email, username, role::text, bio, avatar_url, banner_url,
			email_verified_at, is_active, account_status::text, created_at, profile_visibility::text
		from public.users
		where lower(email) = lower($1)
		limit 1
	`, strings.TrimSpace(email))
	return scanUserLookup(row)
}

func (s *Store) FindUserByID(ctx context.Context, userID string) (app.User, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, email, username, role::text, bio, avatar_url, banner_url,
			email_verified_at, is_active, account_status::text, created_at, profile_visibility::text
		from public.users
		where id = $1::uuid
		limit 1
	`, strings.TrimSpace(userID))
	return scanUserLookup(row)
}

func (s *Store) FindUser(ctx context.Context, userID string) (profilemedia.User, bool, error) {
	user, err := s.FindUserByID(ctx, userID)
	return profileMediaLookup(user, err)
}

func profileMediaLookup(user app.User, err error) (profilemedia.User, bool, error) {
	if errors.Is(err, app.ErrUserNotFound) {
		return profilemedia.User{}, false, nil
	}
	if err != nil {
		return profilemedia.User{}, false, err
	}
	return profileMediaUserFromApp(user), true, nil
}

func (s *Store) FindUserByUsername(ctx context.Context, username string) (app.User, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, email, username, role::text, bio, avatar_url, banner_url,
			email_verified_at, is_active, account_status::text, created_at, profile_visibility::text
		from public.users
		where lower(username) = lower($1)
		limit 1
	`, strings.TrimSpace(username))
	return scanUserLookup(row)
}

func (s *Store) FindCredentialByUserID(ctx context.Context, userID string) (app.Credential, error) {
	row := s.pool.QueryRow(ctx, `
		select user_id::text, password_hash
		from private.user_credentials
		where user_id = $1::uuid
	`, userID)
	return scanCredential(row)
}

func scanCredential(row rowScanner) (app.Credential, error) {
	var credential app.Credential
	err := row.Scan(&credential.UserID, &credential.PasswordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.Credential{}, app.ErrCredentialNotFound
	}
	if err != nil {
		return app.Credential{}, err
	}
	return credential, nil
}

func (s *Store) UpsertCredential(ctx context.Context, credential app.Credential) error {
	_, err := s.pool.Exec(ctx, `
		insert into private.user_credentials (user_id, password_hash)
		values ($1::uuid, $2)
		on conflict (user_id) do update set password_hash = excluded.password_hash
	`, credential.UserID, credential.PasswordHash)
	return err
}

func (s *Store) UpdateUserProfile(ctx context.Context, userID string, bio *string) (app.User, error) {
	row := s.pool.QueryRow(ctx, `
		update public.users
		set bio = coalesce($2, bio),
			updated_at = now()
		where id = $1::uuid
		returning id::text, email, username, role::text, bio, avatar_url, banner_url,
			email_verified_at, is_active, account_status::text, created_at, profile_visibility::text
	`, userID, bio)
	return scanUser(row)
}

func (s *Store) UpdateAvatarURL(ctx context.Context, userID string, publicURL string) (profilemedia.User, error) {
	row := s.pool.QueryRow(ctx, `
		update public.users
		set avatar_url = $2,
			updated_at = now()
		where id = $1::uuid
		returning id::text, email, username, role::text, bio, avatar_url, banner_url,
			email_verified_at, is_active, account_status::text, created_at, profile_visibility::text
	`, userID, publicURL)
	user, err := scanUser(row)
	if err != nil {
		return profilemedia.User{}, err
	}
	return profileMediaUserFromApp(user), nil
}

func (s *Store) UpdateBannerURL(ctx context.Context, userID string, publicURL string) (profilemedia.User, error) {
	row := s.pool.QueryRow(ctx, `
		update public.users
		set banner_url = $2,
			updated_at = now()
		where id = $1::uuid
		returning id::text, email, username, role::text, bio, avatar_url, banner_url,
			email_verified_at, is_active, account_status::text, created_at, profile_visibility::text
	`, userID, publicURL)
	user, err := scanUser(row)
	if err != nil {
		return profilemedia.User{}, err
	}
	return profileMediaUserFromApp(user), nil
}

func (s *Store) MarkUserEmailVerified(ctx context.Context, userID string, verifiedAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update public.users
		set email_verified_at = coalesce(email_verified_at, $2),
			updated_at = now()
		where id = $1::uuid
	`, userID, verifiedAt)
	return err
}

func (s *Store) DeleteUser(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `
		delete from public.users
		where id = $1::uuid
	`, userID)
	return err
}

func (s *Store) FindUsersPastBanDeadline(ctx context.Context, now time.Time, limit int) ([]app.User, error) {
	rows, err := s.pool.Query(ctx, `
		select id::text, email, username, role::text, bio, avatar_url, banner_url,
			email_verified_at, is_active, account_status::text, created_at, profile_visibility::text
		from public.users
		where account_status = 'banned'::public.account_status
			and ban_delete_after <= $1
		order by ban_delete_after
		limit $2
	`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []app.User{}
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

// DeleteBannedUser rechecks the ban so an appeal granted after the account was
// selected still keeps it.
func (s *Store) DeleteBannedUser(ctx context.Context, userID string, now time.Time) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		delete from public.users
		where id = $1::uuid
			and account_status = 'banned'::public.account_status
			and ban_delete_after <= $2
	`, userID, now)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) LiftExpiredSuspensions(ctx context.Context, now time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		update public.users
		set account_status = 'active'::public.account_status,
			suspended_until = null,
			moderation_reason = null,
			restriction_started_at = null,
			restriction_actioned_by = null,
			updated_at = now()
		where account_status = 'suspended'::public.account_status
			and suspended_until <= $1
	`, now)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func scanUser(row rowScanner) (app.User, error) {
	var user app.User
	var emailVerifiedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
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
	)
	if err != nil {
		return app.User{}, err
	}
	if emailVerifiedAt.Valid {
		user.EmailVerifiedAt = &emailVerifiedAt.Time
	}
	if createdAt.Valid {
		user.CreatedAt = createdAt.Time
	}
	return user, nil
}

// scanUserLookup is for finding a user, where no match is a normal outcome.
// scanUser itself stays neutral because its other callers give a missing row
// their own meaning.
func scanUserLookup(row rowScanner) (app.User, error) {
	user, err := scanUser(row)
	if isUserLookupMiss(err) {
		return app.User{}, app.ErrUserNotFound
	}
	return user, err
}

func isUserLookupMiss(err error) bool {
	if errors.Is(err, pgx.ErrNoRows) {
		return true
	}
	// Usernames and emails arrive straight from URLs and request bodies. Text
	// Postgres can't represent, such as a NUL byte, can't belong to any stored
	// user, so it must not become a logged 500 that anyone can trigger.
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgInvalidTextEncoding
}

func scanUserCredential(row rowScanner) (app.User, app.Credential, error) {
	var user app.User
	var credential app.Credential
	var emailVerifiedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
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
		&credential.PasswordHash,
	)
	if isUserLookupMiss(err) {
		return app.User{}, app.Credential{}, app.ErrUserNotFound
	}
	if err != nil {
		return app.User{}, app.Credential{}, err
	}
	if emailVerifiedAt.Valid {
		user.EmailVerifiedAt = &emailVerifiedAt.Time
	}
	if createdAt.Valid {
		user.CreatedAt = createdAt.Time
	}
	credential.UserID = user.ID
	return user, credential, nil
}

func profileMediaUserFromApp(user app.User) profilemedia.User {
	return profilemedia.User{
		ID:            user.ID,
		Email:         user.Email,
		Username:      user.Username,
		Role:          defaultString(user.Role, "user"),
		Bio:           user.Bio,
		AvatarURL:     user.AvatarURL,
		BannerURL:     user.BannerURL,
		EmailVerified: user.EmailVerifiedAt != nil,
	}
}

func scanUsers(rows pgx.Rows) ([]app.User, error) {
	users := []app.User{}
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

func mapCreateUserError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "users_email_lower_unique_idx":
			return httpapi.NewHTTPError(409, "Email is already in use")
		case "users_username_lower_unique_idx":
			return httpapi.NewHTTPError(409, "Username is already taken")
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return err
}
