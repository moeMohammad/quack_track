package postgres

import (
	"context"
	"quacktrack/backend/internal/seo"
	"strconv"

	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Store) CountSitemapMedia(mediaType string) (int64, error) {
	var count int64
	err := s.pool.QueryRow(context.Background(), `
		select count(*)
		from public.media
		where media_type::text = $1
			and `+sitemapMediaReviewedCondition+`
	`, mediaType).Scan(&count)
	return count, err
}

// sitemapMediaReviewFilter matches the reviews the SEO renderer shows on a
// title's crawler snapshot: public, live, written about the title itself by an
// active user. It expects public.reviews aliased as r, public.users as u, and
// the title's public.media row in scope.
const sitemapMediaReviewFilter = `r.media_id = media.id
				and r.target_type = 'media'
				and r.deleted_at is null
				and coalesce(r.visibility::text, 'public') = 'public'
				and char_length(btrim(r.body)) > 0
				and u.is_active = true`

// sitemapMediaReviewedCondition keeps the sitemap limited to titles with at
// least one public review. Library entries and collections alone add nothing
// to the page beyond TMDB's metadata, which Google crawls and then declines to
// index, so only reviewed titles are offered for indexing. Crawler snapshot
// renders also insert every visited title into public.media (EnsureMedia), so
// without a filter the sitemap would grow with every crawl.
const sitemapMediaReviewedCondition = `exists (
			select 1
			from public.reviews r
			join public.users u on u.id = r.user_id
			where ` + sitemapMediaReviewFilter + `
		)`

// sitemapMediaLastModified is when a title's indexable content last changed:
// its metadata row or its newest public review, whichever is later. The
// metadata row alone goes stale, which tells crawlers nothing has changed
// even after new reviews land.
const sitemapMediaLastModified = `greatest(
			media.updated_at,
			(
				select max(r.updated_at)
				from public.reviews r
				join public.users u on u.id = r.user_id
				where ` + sitemapMediaReviewFilter + `
			)
		)`

func (s *Store) ListSitemapMedia(mediaType string, limit int, offset int) ([]seo.SitemapMedia, error) {
	rows, err := s.pool.Query(context.Background(), `
		select media_type::text, tmdb_id, title, media_variant::text, `+sitemapMediaLastModified+`
		from public.media
		where media_type::text = $1
			and `+sitemapMediaReviewedCondition+`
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

// ListPopularMedia returns the reviewed titles members track most, so crawler
// landing pages only link to indexable pages, most active first.
func (s *Store) ListPopularMedia(ctx context.Context, mediaType string, limit int) ([]seo.SitemapMedia, error) {
	rows, err := s.pool.Query(ctx, `
		select media_type::text, tmdb_id, title, media_variant::text, updated_at
		from public.media
		where media_type::text = $1
			and media_variant::text = 'main'
			and `+sitemapMediaReviewedCondition+`
		order by (
			select count(*)
			from public.library_entries le
			where le.media_id = media.id
		) + (
			select count(*)
			from public.reviews r
			where r.media_id = media.id
				and r.deleted_at is null
		) desc, created_at asc, id asc
		limit $2
	`, mediaType, limit)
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

// sitemapReviewCondition matches review pages the SEO renderer serves as
// index,follow: public, live, written by an active user, and long enough to
// stand on their own.
var sitemapReviewCondition = `
		r.deleted_at is null
		and coalesce(r.visibility::text, 'public') = 'public'
		and char_length(btrim(r.body)) >= ` + strconv.Itoa(seo.MinIndexableReviewChars) + `
		and u.is_active = true`

func (s *Store) CountSitemapReviews() (int64, error) {
	var count int64
	err := s.pool.QueryRow(context.Background(), `
		select count(*)
		from public.reviews r
		join public.users u on u.id = r.user_id
		where `+sitemapReviewCondition+`
	`).Scan(&count)
	return count, err
}

func (s *Store) ListSitemapReviews(limit int, offset int) ([]seo.SitemapReview, error) {
	return s.listSitemapReviews(context.Background(), `order by r.created_at asc, r.id asc`, limit, offset)
}

func (s *Store) ListRecentSitemapReviews(ctx context.Context, limit int) ([]seo.SitemapReview, error) {
	return s.listSitemapReviews(ctx, `order by r.created_at desc, r.id desc`, limit, 0)
}

func (s *Store) listSitemapReviews(ctx context.Context, orderBy string, limit int, offset int) ([]seo.SitemapReview, error) {
	rows, err := s.pool.Query(ctx, `
		select r.id::text, u.username, m.title, left(btrim(r.body), 600), r.updated_at
		from public.reviews r
		join public.users u on u.id = r.user_id
		join public.media m on m.id = r.media_id
		where `+sitemapReviewCondition+`
		`+orderBy+`
		limit $1 offset $2
	`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []seo.SitemapReview{}
	for rows.Next() {
		var item seo.SitemapReview
		var updatedAt pgtype.Timestamptz
		if err := rows.Scan(&item.ID, &item.Username, &item.MediaTitle, &item.Body, &updatedAt); err != nil {
			return nil, err
		}
		if updatedAt.Valid {
			item.UpdatedAt = updatedAt.Time
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
