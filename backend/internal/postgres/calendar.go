package postgres

import (
	"context"
	"errors"
	"time"

	"quacktrack/backend/internal/calendar"

	"github.com/jackc/pgx/v5"
)

func (s *Store) SaveCalendarFeed(ctx context.Context, userID string, tokenHash string, now time.Time) error {
	_, err := s.pool.Exec(ctx, `
		insert into private.calendar_feeds (user_id, token_hash, created_at)
		values ($1::uuid, $2, $3)
		on conflict (user_id) do update
		set token_hash = excluded.token_hash, created_at = excluded.created_at
	`, userID, tokenHash, now)
	return err
}

func (s *Store) DeleteCalendarFeed(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `delete from private.calendar_feeds where user_id = $1::uuid`, userID)
	return err
}

func (s *Store) FindCalendarFeedCreatedAt(ctx context.Context, userID string) (*time.Time, error) {
	var createdAt time.Time
	err := s.pool.QueryRow(ctx, `
		select created_at from private.calendar_feeds where user_id = $1::uuid
	`, userID).Scan(&createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &createdAt, nil
}

// FindCalendarFeedUserID ignores suspended and banned accounts, whose schedule
// shouldn't keep being served to a link they can't manage.
func (s *Store) FindCalendarFeedUserID(ctx context.Context, tokenHash string) (string, error) {
	var userID string
	err := s.pool.QueryRow(ctx, `
		select u.id::text
		from private.calendar_feeds f
		join public.users u on u.id = f.user_id
		where f.token_hash = $1
			and u.is_active
			and u.account_status = 'active'::public.account_status
	`, tokenHash).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", calendar.ErrFeedNotFound
	}
	return userID, err
}
