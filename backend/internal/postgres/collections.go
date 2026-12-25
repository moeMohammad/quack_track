package postgres

import (
	"context"
	"quacktrack/backend/internal/collections"
	"strings"

	"github.com/jackc/pgx/v5"
)

func (s *Store) FindCollectionUserByUsername(ctx context.Context, username string) (collections.User, bool, error) {
	user, ok, err := s.findActor(ctx, `lower(username) = lower($1)`, strings.TrimSpace(username))
	return collections.User(user), ok, err
}

func (s *Store) FindCollectionUserByID(ctx context.Context, userID string) (collections.User, bool, error) {
	user, ok, err := s.findActor(ctx, `id = $1::uuid`, userID)
	return collections.User(user), ok, err
}

func (s *Store) ListCollectionsByUser(ctx context.Context, userID string) ([]collections.Collection, error) {
	rows, err := s.pool.Query(ctx, `
		select id::text, user_id::text, name, slug, description, visibility::text, created_at, updated_at
		from public.collections
		where user_id = $1::uuid
		order by created_at desc
	`, userID)
	return collect(rows, err, scanCollection)
}

func (s *Store) FindCollectionByUserAndSlug(ctx context.Context, userID string, slug string) (collections.Collection, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, user_id::text, name, slug, description, visibility::text, created_at, updated_at
		from public.collections
		where user_id = $1::uuid
			and slug = $2
		limit 1
	`, userID, strings.TrimSpace(slug))
	return found(scanCollection(row))
}

func (s *Store) FindCollectionByID(ctx context.Context, collectionID string) (collections.Collection, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, user_id::text, name, slug, description, visibility::text, created_at, updated_at
		from public.collections
		where id = $1::uuid
		limit 1
	`, collectionID)
	return found(scanCollection(row))
}

func (s *Store) PersistCollection(ctx context.Context, collection collections.Collection) (collections.Collection, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.collections (id, user_id, name, slug, description, visibility, created_at, updated_at)
		values ($1::uuid, $2::uuid, $3, $4, $5, $6::public.content_visibility, $7, $8)
		on conflict (id)
		do update set
			name = excluded.name,
			slug = excluded.slug,
			description = excluded.description
		returning id::text, user_id::text, name, slug, description, visibility::text, created_at, updated_at
	`, collection.ID, collection.UserID, collection.Name, collection.Slug, collection.Description, defaultString(collection.Visibility, "public"), collection.CreatedAt, collection.UpdatedAt)
	return scanCollection(row)
}

func (s *Store) DeleteCollection(ctx context.Context, collectionID string) error {
	_, err := s.pool.Exec(ctx, `
		delete from public.collections
		where id = $1::uuid
	`, collectionID)
	return err
}

func (s *Store) ListCollectionItemsByCollectionIDs(ctx context.Context, collectionIDs []string) ([]collections.CollectionItem, error) {
	if len(collectionIDs) == 0 {
		return []collections.CollectionItem{}, nil
	}
	rows, err := s.pool.Query(ctx, `
		select id::text, collection_id::text, media_id::text, position, added_at
		from public.collection_items
		where collection_id = any($1::uuid[])
		order by collection_id asc, position asc, added_at asc
	`, collectionIDs)
	return collect(rows, err, scanCollectionItem)
}

func (s *Store) FindCollectionItemByCollectionAndMedia(ctx context.Context, collectionID string, mediaID string) (collections.CollectionItem, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, collection_id::text, media_id::text, position, added_at
		from public.collection_items
		where collection_id = $1::uuid
			and media_id = $2::uuid
		limit 1
	`, collectionID, mediaID)
	return found(scanCollectionItem(row))
}

func (s *Store) FindCollectionItemByIDAndCollection(ctx context.Context, itemID string, collectionID string) (collections.CollectionItem, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, collection_id::text, media_id::text, position, added_at
		from public.collection_items
		where id = $1::uuid
			and collection_id = $2::uuid
		limit 1
	`, itemID, collectionID)
	return found(scanCollectionItem(row))
}

func (s *Store) NextCollectionItemPosition(ctx context.Context, collectionID string) (int, error) {
	var position int
	err := s.pool.QueryRow(ctx, `
		select coalesce(max(position) + 1, 0)
		from public.collection_items
		where collection_id = $1::uuid
	`, collectionID).Scan(&position)
	return position, err
}

func (s *Store) PersistCollectionItem(ctx context.Context, item collections.CollectionItem) (collections.CollectionItem, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.collection_items (id, collection_id, media_id, position, added_at)
		values ($1::uuid, $2::uuid, $3::uuid, $4, $5)
		on conflict (collection_id, media_id)
		do update set position = public.collection_items.position
		returning id::text, collection_id::text, media_id::text, position, added_at
	`, item.ID, item.CollectionID, item.MediaID, item.Position, item.AddedAt)
	return scanCollectionItem(row)
}

func (s *Store) PersistCollectionItems(ctx context.Context, items []collections.CollectionItem) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, len(items))
	positions := make([]int, len(items))
	collectionID := items[0].CollectionID
	for i, item := range items {
		ids[i] = item.ID
		positions[i] = item.Position
	}
	updated, err := s.pool.Exec(ctx, `
		update public.collection_items ci
		set position = v.position
		from unnest($1::uuid[], $2::int[]) as v(id, position)
		where ci.id = v.id
			and ci.collection_id = $3::uuid
	`, ids, positions, collectionID)
	if err != nil {
		return err
	}
	if updated.RowsAffected() != int64(len(items)) {
		return pgx.ErrNoRows
	}
	return nil
}

func (s *Store) DeleteCollectionItem(ctx context.Context, itemID string) error {
	_, err := s.pool.Exec(ctx, `
		delete from public.collection_items
		where id = $1::uuid
	`, itemID)
	return err
}

func (s *Store) ListCollectionMediaByIDs(ctx context.Context, ids []string) ([]collections.Media, error) {
	if len(ids) == 0 {
		return []collections.Media{}, nil
	}
	rows, err := s.pool.Query(ctx, `
		select id::text, media_type::text, tmdb_id, title, release_year,
			poster_path, backdrop_path, media_variant::text, parent_media_id::text, variant_season_number
		from public.media
		where id = any($1::uuid[])
	`, ids)
	return collect(rows, err, scanCollectionMedia)
}

func (s *Store) FindCollectionMedia(ctx context.Context, mediaType string, tmdbID int64, variant string) (collections.Media, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, media_type::text, tmdb_id, title, release_year,
			poster_path, backdrop_path, media_variant::text, parent_media_id::text, variant_season_number
		from public.media
		where media_type = $1::public.media_type
			and tmdb_id = $2
			and media_variant = $3::public.media_variant
		limit 1
	`, mediaType, tmdbID, variant)
	return found(scanCollectionMedia(row))
}

func (s *Store) PersistCollectionMedia(ctx context.Context, media collections.Media) (collections.Media, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.media (
			id, media_type, tmdb_id, media_variant, parent_media_id, variant_season_number,
			title, release_year, poster_path, backdrop_path, release_date, rating_10,
			vote_count, runtime_minutes, is_adult, genres, metadata_synced_at
		)
		values (
			$1::uuid, $2::public.media_type, $3, $4::public.media_variant, $5::uuid, $6,
			$7, $8, $9, $10, $11::date, $12, $13, nullif($14::integer, 0), $15, $16, now()
		)
		on conflict (media_type, tmdb_id, media_variant)
		do update set
			parent_media_id = excluded.parent_media_id,
			variant_season_number = excluded.variant_season_number,
			title = excluded.title,
			release_year = excluded.release_year,
			poster_path = excluded.poster_path,
			backdrop_path = excluded.backdrop_path,
			release_date = excluded.release_date,
			rating_10 = excluded.rating_10,
			vote_count = excluded.vote_count,
			runtime_minutes = excluded.runtime_minutes,
			is_adult = excluded.is_adult,
			genres = excluded.genres,
			metadata_synced_at = now(),
			updated_at = now()
		returning id::text, media_type::text, tmdb_id, title, release_year,
			poster_path, backdrop_path, media_variant::text, parent_media_id::text, variant_season_number
	`, media.ID, media.MediaType, media.TMDBID, media.Variant, media.ParentMediaID, media.VariantSeasonNumber, media.Title, media.ReleaseYear, media.PosterPath, media.BackdropPath,
		parseDateOnlyPointer(media.ReleaseDate), media.Rating10, media.VoteCount, media.RuntimeMinutes, media.IsAdult, nonNilStrings(media.Genres))
	return scanCollectionMedia(row)
}

func (s *Store) LibraryEntryExists(ctx context.Context, userID string, mediaID string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `
		select exists (
			select 1
			from public.library_entries
			where user_id = $1::uuid
				and media_id = $2::uuid
		)
	`, userID, mediaID).Scan(&exists)
	return exists, err
}

func (s *Store) PersistPlanningLibraryEntry(ctx context.Context, userID string, mediaID string) (string, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.library_entries (user_id, media_id, status, last_interacted_at)
		values ($1::uuid, $2::uuid, 'planning'::public.library_status, now())
		on conflict (user_id, media_id)
		do update set status = public.library_entries.status
		returning id::text
	`, userID, mediaID)
	var entryID string
	if err := row.Scan(&entryID); err != nil {
		return "", err
	}
	return entryID, nil
}

func (s *Store) CreateCollectionActivity(ctx context.Context, activity collections.CollectionActivity) error {
	_, err := s.pool.Exec(ctx, `
		with created_post as (
			insert into public.posts (user_id, media_id, body)
			values ($1::uuid, $2::uuid, $3)
			returning id
		)
		insert into public.activity_events (
			actor_id, activity_type, media_id, library_entry_id, post_id, metadata
		)
		select $1::uuid, $4::public.activity_type, $2::uuid, $5::uuid, created_post.id, $6::jsonb
		from created_post
	`, activity.ActorID, activity.MediaID, activity.Body, activity.ActivityType, activity.LibraryEntryID, activity.Metadata)
	return err
}

func scanCollection(row pgx.Row) (collections.Collection, error) {
	var collection collections.Collection
	if err := row.Scan(
		&collection.ID,
		&collection.UserID,
		&collection.Name,
		&collection.Slug,
		&collection.Description,
		&collection.Visibility,
		&collection.CreatedAt,
		&collection.UpdatedAt,
	); err != nil {
		return collections.Collection{}, err
	}
	return collection, nil
}

func scanCollectionItem(row pgx.Row) (collections.CollectionItem, error) {
	var item collections.CollectionItem
	if err := row.Scan(
		&item.ID,
		&item.CollectionID,
		&item.MediaID,
		&item.Position,
		&item.AddedAt,
	); err != nil {
		return collections.CollectionItem{}, err
	}
	return item, nil
}

func scanCollectionMedia(row pgx.Row) (collections.Media, error) {
	var media collections.Media
	if err := row.Scan(
		&media.ID,
		&media.MediaType,
		&media.TMDBID,
		&media.Title,
		&media.ReleaseYear,
		&media.PosterPath,
		&media.BackdropPath,
		&media.Variant,
		&media.ParentMediaID,
		&media.VariantSeasonNumber,
	); err != nil {
		return collections.Media{}, err
	}
	return media, nil
}
