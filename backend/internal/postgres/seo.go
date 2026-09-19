package postgres

import (
	"context"
	"quacktrack/backend/internal/seo"

	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Store) CountSitemapMedia(mediaType string) (int64, error) {
	var count int64
	err := s.pool.QueryRow(context.Background(), `
		select count(*)
		from public.media
		where media_type::text = $1
			and `+sitemapMediaEngagedCondition+`
	`, mediaType).Scan(&count)
	return count, err
}

// sitemapMediaEngagedCondition keeps the sitemap limited to media real users
// have interacted with. Crawler snapshot renders insert every visited title
// into public.media (EnsureMedia), so without this filter the sitemap grows
// with every crawl and fills up with thin, zero-engagement pages.
const sitemapMediaEngagedCondition = `(
		exists (
			select 1
			from public.library_entries le
			where le.media_id = media.id
		)
		or exists (
			select 1
			from public.reviews r
			where r.media_id = media.id
				and r.deleted_at is null
		)
		or exists (
			select 1
			from public.collection_items ci
			where ci.media_id = media.id
		)
	)`

func (s *Store) ListSitemapMedia(mediaType string, limit int, offset int) ([]seo.SitemapMedia, error) {
	rows, err := s.pool.Query(context.Background(), `
		select media_type::text, tmdb_id, title, media_variant::text, updated_at
		from public.media
		where media_type::text = $1
			and `+sitemapMediaEngagedCondition+`
		order by created_at asc, id asc
		limit $2 offset $3
	`, mediaType, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []seo.SitemapMedia{}
	for rows.Next() {
		var item seo.SitemapMedia
		var updatedAt pgtype.Timestamptz
		if err := rows.Scan(&item.MediaType, &item.TMDBID, &item.Title, &item.Variant, &updatedAt); err != nil {
			return nil, err
		}
		if updatedAt.Valid {
			item.UpdatedAt = updatedAt.Time
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) IsMediaEngaged(ctx context.Context, mediaType string, tmdbID int64, variant string) (bool, error) {
	var engaged bool
	err := s.pool.QueryRow(ctx, `
		select exists (
			select 1
			from public.media
			where media_type = $1::public.media_type
				and tmdb_id = $2
				and media_variant = $3::public.media_variant
				and `+sitemapMediaEngagedCondition+`
		)
	`, mediaType, tmdbID, variant).Scan(&engaged)
	return engaged, err
}

func (s *Store) CountSitemapUsers() (int64, error) {
	var count int64
	err := s.pool.QueryRow(context.Background(), `
		select count(*)
		from public.users u
		where u.is_active = true
			and coalesce(u.profile_visibility::text, 'public') = 'public'
			and (
				select count(*)
				from public.library_entries le
				where le.user_id = u.id
			) >= 5
			and exists (
				select 1
				from public.reviews r
				where r.user_id = u.id
					and r.deleted_at is null
					and char_length(btrim(r.body)) > 0
			)
	`).Scan(&count)
	return count, err
}

func (s *Store) ListSitemapUsers(limit int, offset int) ([]seo.SitemapUser, error) {
	rows, err := s.pool.Query(context.Background(), `
		select u.username, u.updated_at
		from public.users u
		where u.is_active = true
			and coalesce(u.profile_visibility::text, 'public') = 'public'
			and (
				select count(*)
				from public.library_entries le
				where le.user_id = u.id
			) >= 5
			and exists (
				select 1
				from public.reviews r
				where r.user_id = u.id
					and r.deleted_at is null
					and char_length(btrim(r.body)) > 0
			)
		order by u.created_at asc, u.id asc
		limit $1 offset $2
	`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []seo.SitemapUser{}
	for rows.Next() {
		var item seo.SitemapUser
		var updatedAt pgtype.Timestamptz
		if err := rows.Scan(&item.Username, &updatedAt); err != nil {
			return nil, err
		}
		if updatedAt.Valid {
			item.UpdatedAt = updatedAt.Time
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
