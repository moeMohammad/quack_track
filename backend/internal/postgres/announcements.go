package postgres

import (
	"context"
	"errors"
	"quacktrack/backend/internal/announcements"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Store) ListAllAnnouncements(ctx context.Context) ([]announcements.Announcement, error) {
	rows, err := s.pool.Query(ctx, `
		select id::text, title, body, placements, status::text,
			starts_at, expires_at, published_at, unpublished_at, created_at, updated_at
		from public.announcements
		order by updated_at desc, created_at desc
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []announcements.Announcement{}
	for rows.Next() {
		announcement, err := scanAnnouncement(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, announcement)
	}
	return items, rows.Err()
}

func (s *Store) CreateAnnouncement(ctx context.Context, actorID string, input announcements.Input) (announcements.Announcement, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.announcements (
			title, body, placements, status, starts_at, expires_at, created_by, updated_by
		)
		values ($1, $2, $3::text[], $4::public.announcement_status, $5, $6, $7::uuid, $7::uuid)
		returning id::text, title, body, placements, status::text,
			starts_at, expires_at, published_at, unpublished_at, created_at, updated_at
	`, pointerString(input.Title), pointerString(input.Body), input.Placements, pointerString(input.Status), input.StartsAt, input.ExpiresAt, actorID)
	return scanAnnouncement(row)
}

func (s *Store) UpdateAnnouncement(ctx context.Context, actorID string, announcementID string, input announcements.Input) (announcements.Announcement, bool, error) {
	var placements any
	if input.Placements != nil {
		placements = input.Placements
	}
	row := s.pool.QueryRow(ctx, `
		update public.announcements
		set title = coalesce($2, title),
			body = coalesce($3, body),
			placements = coalesce($4::text[], placements),
			status = coalesce($5::public.announcement_status, status),
			starts_at = $6,
			expires_at = $7,
			updated_by = $8::uuid,
			updated_at = now()
		where id = $1::uuid
		returning id::text, title, body, placements, status::text,
			starts_at, expires_at, published_at, unpublished_at, created_at, updated_at
	`, announcementID, input.Title, input.Body, placements, input.Status, input.StartsAt, input.ExpiresAt, actorID)
	announcement, err := scanAnnouncement(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return announcements.Announcement{}, false, nil
	}
	if err != nil {
		return announcements.Announcement{}, false, err
	}
	return announcement, true, nil
}

func (s *Store) UpdateAnnouncementStatus(ctx context.Context, actorID string, announcementID string, status string, now time.Time) (announcements.Announcement, bool, error) {
	publishing := status == "published"
	row := s.pool.QueryRow(ctx, `
		update public.announcements
		set status = $2::public.announcement_status,
			published_at = case when $3 then coalesce(published_at, $5) else published_at end,
			unpublished_at = case when $3 then null else $5 end,
			updated_by = $4::uuid,
			updated_at = now()
		where id = $1::uuid
		returning id::text, title, body, placements, status::text,
			starts_at, expires_at, published_at, unpublished_at, created_at, updated_at
	`, announcementID, status, publishing, actorID, now)
	announcement, err := scanAnnouncement(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return announcements.Announcement{}, false, nil
	}
	if err != nil {
		return announcements.Announcement{}, false, err
	}
	return announcement, true, nil
}

func (s *Store) ListActiveAnnouncements(ctx context.Context, placement string, now time.Time) ([]announcements.Announcement, error) {
	rows, err := s.pool.Query(ctx, `
		select id::text, title, body, placements, status::text,
			starts_at, expires_at, published_at, unpublished_at, created_at, updated_at
		from public.announcements
		where status = 'published'::public.announcement_status
			and $1 = any(placements)
			and (starts_at is null or starts_at <= $2)
			and (expires_at is null or expires_at > $2)
			and unpublished_at is null
		order by published_at desc nulls last, starts_at desc nulls last, created_at desc
	`, placement, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []announcements.Announcement{}
	for rows.Next() {
		announcement, err := scanAnnouncement(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, announcement)
	}
	return items, rows.Err()
}

func scanAnnouncement(row rowScanner) (announcements.Announcement, error) {
	var announcement announcements.Announcement
	var startsAt pgtype.Timestamptz
	var expiresAt pgtype.Timestamptz
	var publishedAt pgtype.Timestamptz
	var unpublishedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	var updatedAt pgtype.Timestamptz
	if err := row.Scan(
		&announcement.ID,
		&announcement.Title,
		&announcement.Body,
		&announcement.Placements,
		&announcement.Status,
		&startsAt,
		&expiresAt,
		&publishedAt,
		&unpublishedAt,
		&createdAt,
		&updatedAt,
	); err != nil {
		return announcements.Announcement{}, err
	}
	announcement.StartsAt = timePointer(startsAt)
	announcement.ExpiresAt = timePointer(expiresAt)
	announcement.PublishedAt = timePointer(publishedAt)
	announcement.UnpublishedAt = timePointer(unpublishedAt)
	if createdAt.Valid {
		announcement.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		announcement.UpdatedAt = updatedAt.Time
	}
	if announcement.Placements == nil {
		announcement.Placements = []string{}
	}
	return announcement, nil
}
