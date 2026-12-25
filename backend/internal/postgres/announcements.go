package postgres

import (
	"context"
	"quacktrack/backend/internal/announcements"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *Store) ListAllAnnouncements(ctx context.Context) ([]announcements.Announcement, error) {
	rows, err := s.pool.Query(ctx, `
		select id::text, title, body, placements, status::text,
			starts_at, expires_at, published_at, unpublished_at, created_at, updated_at
		from public.announcements
		order by updated_at desc, created_at desc
	`)
	return collect(rows, err, scanAnnouncement)
}

func (s *Store) CreateAnnouncement(ctx context.Context, actorID string, input announcements.Input) (announcements.Announcement, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.announcements (
			title, body, placements, status, starts_at, expires_at, created_by, updated_by, published_at
		)
		values ($1, $2, $3::text[], $4::public.announcement_status, $5, $6, $7::uuid, $7::uuid,
			case when $4::public.announcement_status = 'published' then now() end)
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
			published_at = case when $5::public.announcement_status = 'published' then coalesce(published_at, now()) else published_at end,
			unpublished_at = case when $5::public.announcement_status in ('published', 'scheduled') then null else unpublished_at end,
			starts_at = case when coalesce($5::public.announcement_status, status) = 'scheduled' then coalesce($6, starts_at) else $6 end,
			expires_at = $7,
			updated_by = $8::uuid
		where id = $1::uuid
		returning id::text, title, body, placements, status::text,
			starts_at, expires_at, published_at, unpublished_at, created_at, updated_at
	`, announcementID, input.Title, input.Body, placements, input.Status, input.StartsAt, input.ExpiresAt, actorID)
	return found(scanAnnouncement(row))
}

func (s *Store) UpdateAnnouncementStatus(ctx context.Context, actorID string, announcementID string, status string, now time.Time) (announcements.Announcement, bool, error) {
	publishing := status == "published"
	row := s.pool.QueryRow(ctx, `
		update public.announcements
		set status = $2::public.announcement_status,
			published_at = case when $3 then coalesce(published_at, $5) else published_at end,
			unpublished_at = case when $3 then null else $5 end,
			updated_by = $4::uuid
		where id = $1::uuid
		returning id::text, title, body, placements, status::text,
			starts_at, expires_at, published_at, unpublished_at, created_at, updated_at
	`, announcementID, status, publishing, actorID, now)
	return found(scanAnnouncement(row))
}

func (s *Store) ListActiveAnnouncements(ctx context.Context, placement string, now time.Time) ([]announcements.Announcement, error) {
	rows, err := s.pool.Query(ctx, `
		select id::text, title, body, placements, status::text,
			starts_at, expires_at, published_at, unpublished_at, created_at, updated_at
		from public.announcements
		where $1 = any(placements)
			and (
				(status = 'published'::public.announcement_status and (starts_at is null or starts_at <= $2))
				or (status = 'scheduled'::public.announcement_status and starts_at <= $2)
			)
			and (expires_at is null or expires_at > $2)
			and unpublished_at is null
		order by case when status = 'scheduled'::public.announcement_status then starts_at else published_at end desc nulls last, starts_at desc nulls last, created_at desc
	`, placement, now)
	return collect(rows, err, scanAnnouncement)
}

func scanAnnouncement(row pgx.Row) (announcements.Announcement, error) {
	var announcement announcements.Announcement
	if err := row.Scan(
		&announcement.ID,
		&announcement.Title,
		&announcement.Body,
		&announcement.Placements,
		&announcement.Status,
		&announcement.StartsAt,
		&announcement.ExpiresAt,
		&announcement.PublishedAt,
		&announcement.UnpublishedAt,
		&announcement.CreatedAt,
		&announcement.UpdatedAt,
	); err != nil {
		return announcements.Announcement{}, err
	}
	return announcement, nil
}
