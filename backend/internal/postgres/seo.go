package postgres

import (
	"context"
	"quacktrack/backend/internal/seo"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const sitemapMediaReviewBaseWhere = `r.target_type = 'media'
				and r.deleted_at is null
				and r.visibility = 'public'::public.content_visibility
				and u.is_active = true`

const sitemapUserReviewBaseWhere = `r.deleted_at is null
				and r.visibility = 'public'::public.content_visibility`

var sitemapReviewCondition = `
		r.deleted_at is null
		and r.visibility = 'public'::public.content_visibility
		and char_length(btrim(r.body)) >= ` + strconv.Itoa(seo.MinIndexableReviewChars) + `
		and u.is_active = true`

func (s *Store) CountSitemapIndexCtx(ctx context.Context) (int64, int64, int64, int64, int64, error) {
	var batch pgx.Batch
	batch.Queue(`
		select count(*)
		from public.media m
		where m.media_type = 'movie'::public.media_type
			and exists (
				select 1
				from public.reviews r
				join public.users u on u.id = r.user_id
				where r.media_id = m.id
					and ` + sitemapMediaReviewBaseWhere + `
			)
	`)
	batch.Queue(`
		select count(*)
		from public.media m
		where m.media_type = 'tv'::public.media_type
			and exists (
				select 1
				from public.reviews r
				join public.users u on u.id = r.user_id
				where r.media_id = m.id
					and ` + sitemapMediaReviewBaseWhere + `
			)
	`)
	batch.Queue(`
		with eligible_libs as (
			select le.user_id
			from public.library_entries le
			group by le.user_id
			having count(*) >= 5
		),
		reviewed_users as (
			select distinct r.user_id
			from public.reviews r
			where ` + sitemapUserReviewBaseWhere + `
		)
		select count(*)
		from public.users u
		join eligible_libs el on el.user_id = u.id
		join reviewed_users ru on ru.user_id = u.id
		where u.is_active = true
			and u.profile_visibility = 'public'::public.content_visibility
	`)
	batch.Queue(`
		select count(*)
		from public.reviews r
		join public.users u on u.id = r.user_id
		where ` + sitemapReviewCondition + `
	`)
	batch.Queue(`
		with eligible_collections as (
			select ci.collection_id
			from public.collection_items ci
			group by ci.collection_id
			having count(*) >= ` + strconv.Itoa(seo.MinIndexableCollectionItems) + `
		)
		select count(*)
		from public.collections c
		join eligible_collections ec on ec.collection_id = c.id
		join public.users u on u.id = c.user_id
		where u.is_active = true
			and u.profile_visibility = 'public'::public.content_visibility
			and c.visibility = 'public'::public.content_visibility
	`)

	br := s.pool.SendBatch(ctx, &batch)
	var movies, tv, users, reviewsCount, collectionsCount int64
	if err := br.QueryRow().Scan(&movies); err != nil {
		_ = br.Close()
		return 0, 0, 0, 0, 0, err
	}
	if err := br.QueryRow().Scan(&tv); err != nil {
		_ = br.Close()
		return 0, 0, 0, 0, 0, err
	}
	if err := br.QueryRow().Scan(&users); err != nil {
		_ = br.Close()
		return 0, 0, 0, 0, 0, err
	}
	if err := br.QueryRow().Scan(&reviewsCount); err != nil {
		_ = br.Close()
		return 0, 0, 0, 0, 0, err
	}
	if err := br.QueryRow().Scan(&collectionsCount); err != nil {
		_ = br.Close()
		return 0, 0, 0, 0, 0, err
	}
	if err := br.Close(); err != nil {
		return 0, 0, 0, 0, 0, err
	}
	return movies, tv, users, reviewsCount, collectionsCount, nil
}

func (s *Store) CountSitemapMedia(mediaType string) (int64, error) {
	var count int64
	err := s.pool.QueryRow(context.Background(), `
		select count(*)
		from public.media m
		where m.media_type = $1::public.media_type
			and exists (
				select 1
				from public.reviews r
				join public.users u on u.id = r.user_id
				where r.media_id = m.id
					and `+sitemapMediaReviewBaseWhere+`
			)
	`, mediaType).Scan(&count)
	return count, err
}

func (s *Store) ListSitemapMedia(mediaType string, limit int, offset int) ([]seo.SitemapMedia, error) {
	return s.ListSitemapMediaCtx(context.Background(), mediaType, limit, offset)
}

func (s *Store) ListSitemapMediaCtx(ctx context.Context, mediaType string, limit int, offset int) ([]seo.SitemapMedia, error) {
	rows, err := s.pool.Query(ctx, `
		with reviewed as (
			select r.media_id, max(r.updated_at) as last_review_at
			from public.reviews r
			join public.users u on u.id = r.user_id
			where `+sitemapMediaReviewBaseWhere+`
			group by r.media_id
		)
		select m.media_type::text, m.tmdb_id, m.title, m.media_variant::text,
			greatest(m.updated_at, rv.last_review_at)
		from public.media m
		join reviewed rv on rv.media_id = m.id
		where m.media_type = $1::public.media_type
		order by m.created_at asc, m.id asc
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
		with eligible_libs as (
			select le.user_id
			from public.library_entries le
			group by le.user_id
			having count(*) >= 5
		),
		reviewed_users as (
			select distinct r.user_id
			from public.reviews r
			where `+sitemapUserReviewBaseWhere+`
		)
		select count(*)
		from public.users u
		join eligible_libs el on el.user_id = u.id
		join reviewed_users ru on ru.user_id = u.id
		where u.is_active = true
			and u.profile_visibility = 'public'::public.content_visibility
	`).Scan(&count)
	return count, err
}

func (s *Store) ListSitemapUsers(limit int, offset int) ([]seo.SitemapUser, error) {
	return s.ListSitemapUsersCtx(context.Background(), limit, offset)
}

func (s *Store) ListSitemapUsersCtx(ctx context.Context, limit int, offset int) ([]seo.SitemapUser, error) {
	rows, err := s.pool.Query(ctx, `
		with eligible_libs as (
			select le.user_id
			from public.library_entries le
			group by le.user_id
			having count(*) >= 5
		),
		user_reviews as (
			select r.user_id, max(r.updated_at) as last_review_at
			from public.reviews r
			where `+sitemapUserReviewBaseWhere+`
			group by r.user_id
		)
		select u.username, greatest(u.updated_at, ur.last_review_at)
		from public.users u
		join eligible_libs el on el.user_id = u.id
		join user_reviews ur on ur.user_id = u.id
		where u.is_active = true
			and u.profile_visibility = 'public'::public.content_visibility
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
		with reviewed as (
			select r.media_id, count(*)::bigint as public_review_count
			from public.reviews r
			join public.users u on u.id = r.user_id
			where `+sitemapMediaReviewBaseWhere+`
			group by r.media_id
		),
		candidates as (
			select m.id, m.media_type, m.tmdb_id, m.title, m.media_variant, m.updated_at, m.created_at
			from public.media m
			join reviewed rv on rv.media_id = m.id
			where m.media_type = $1::public.media_type
				and m.media_variant = 'main'::public.media_variant
		)
		select c.media_type::text, c.tmdb_id, c.title, c.media_variant::text, c.updated_at
		from candidates c
		left join lateral (
			select count(*)::bigint as cnt
			from public.library_entries le
			where le.media_id = c.id
		) lc on true
		left join lateral (
			select count(*)::bigint as cnt
			from public.reviews r
			where r.media_id = c.id
				and r.deleted_at is null
		) rc on true
		order by (coalesce(lc.cnt, 0) + coalesce(rc.cnt, 0)) desc, c.created_at asc, c.id asc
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
	return s.ListSitemapReviewsCtx(context.Background(), limit, offset)
}

func (s *Store) ListSitemapReviewsCtx(ctx context.Context, limit int, offset int) ([]seo.SitemapReview, error) {
	rows, err := s.pool.Query(ctx, `
		select r.id::text, r.updated_at
		from public.reviews r
		join public.users u on u.id = r.user_id
		where `+sitemapReviewCondition+`
		order by r.created_at asc, r.id asc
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
		if err := rows.Scan(&item.ID, &updatedAt); err != nil {
			return nil, err
		}
		if updatedAt.Valid {
			item.UpdatedAt = updatedAt.Time
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) ListRecentSitemapReviews(ctx context.Context, limit int) ([]seo.SitemapReview, error) {
	rows, err := s.pool.Query(ctx, `
		select r.id::text, u.username, m.title, left(btrim(r.body), 600), r.updated_at
		from public.reviews r
		join public.users u on u.id = r.user_id
		join public.media m on m.id = r.media_id
		where `+sitemapReviewCondition+`
		order by r.created_at desc, r.id desc
		limit $1
	`, limit)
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

func (s *Store) CountSitemapCollections() (int64, error) {
	var count int64
	err := s.pool.QueryRow(context.Background(), `
		with eligible_collections as (
			select ci.collection_id
			from public.collection_items ci
			group by ci.collection_id
			having count(*) >= `+strconv.Itoa(seo.MinIndexableCollectionItems)+`
		)
		select count(*)
		from public.collections c
		join eligible_collections ec on ec.collection_id = c.id
		join public.users u on u.id = c.user_id
		where u.is_active = true
			and u.profile_visibility = 'public'::public.content_visibility
			and c.visibility = 'public'::public.content_visibility
	`).Scan(&count)
	return count, err
}

func (s *Store) ListSitemapCollections(limit int, offset int) ([]seo.SitemapCollection, error) {
	return s.ListSitemapCollectionsCtx(context.Background(), limit, offset)
}

func (s *Store) ListSitemapCollectionsCtx(ctx context.Context, limit int, offset int) ([]seo.SitemapCollection, error) {
	rows, err := s.pool.Query(ctx, `
		with eligible_collections as (
			select ci.collection_id, max(ci.added_at) as last_item_at
			from public.collection_items ci
			group by ci.collection_id
			having count(*) >= `+strconv.Itoa(seo.MinIndexableCollectionItems)+`
		)
		select u.username, c.slug, greatest(c.updated_at, ec.last_item_at)
		from public.collections c
		join eligible_collections ec on ec.collection_id = c.id
		join public.users u on u.id = c.user_id
		where u.is_active = true
			and u.profile_visibility = 'public'::public.content_visibility
			and c.visibility = 'public'::public.content_visibility
		order by c.created_at asc, c.id asc
		limit $1 offset $2
	`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []seo.SitemapCollection{}
	for rows.Next() {
		var item seo.SitemapCollection
		var updatedAt pgtype.Timestamptz
		if err := rows.Scan(&item.Username, &item.Slug, &updatedAt); err != nil {
			return nil, err
		}
		if updatedAt.Valid {
			item.UpdatedAt = updatedAt.Time
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
