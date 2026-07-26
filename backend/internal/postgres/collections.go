package postgres

import (
	"context"
	"errors"
	"quacktrack/backend/internal/collections"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Store) FindCollectionUserByUsername(ctx context.Context, username string) (collections.User, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, username, avatar_url, role::text, is_active
		from public.users
		where lower(username) = lower($1)
		limit 1
	`, strings.TrimSpace(username))
	user, err := scanCollectionUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return collections.User{}, false, nil
	}
	if err != nil {
		return collections.User{}, false, err
	}
	return user, true, nil
}

func (s *Store) FindCollectionUserByID(ctx context.Context, userID string) (collections.User, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, username, avatar_url, role::text, is_active
		from public.users
		where id = $1::uuid
		limit 1
	`, userID)
	user, err := scanCollectionUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return collections.User{}, false, nil
	}
	if err != nil {
		return collections.User{}, false, err
	}
	return user, true, nil
}

func (s *Store) ListCollectionsByUser(ctx context.Context, userID string) ([]collections.Collection, error) {
	rows, err := s.pool.Query(ctx, `
		select id::text, user_id::text, name, slug, description, visibility::text, created_at, updated_at
		from public.collections
		where user_id = $1::uuid
		order by created_at desc
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanCollections(rows)
}

func (s *Store) FindCollectionByUserAndSlug(ctx context.Context, userID string, slug string) (collections.Collection, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, user_id::text, name, slug, description, visibility::text, created_at, updated_at
		from public.collections
		where user_id = $1::uuid
			and slug = $2
		limit 1
	`, userID, strings.TrimSpace(slug))
	collection, err := scanCollection(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return collections.Collection{}, false, nil
	}
	if err != nil {
		return collections.Collection{}, false, err
	}
	return collection, true, nil
}

func (s *Store) FindCollectionByID(ctx context.Context, collectionID string) (collections.Collection, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, user_id::text, name, slug, description, visibility::text, created_at, updated_at
		from public.collections
		where id = $1::uuid
		limit 1
	`, collectionID)
	collection, err := scanCollection(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return collections.Collection{}, false, nil
	}
	if err != nil {
		return collections.Collection{}, false, err
	}
	return collection, true, nil
}

func (s *Store) CollectionSlugExists(ctx context.Context, userID string, slug string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `
		select exists (
			select 1
			from public.collections
			where user_id = $1::uuid
				and slug = $2
		)
	`, userID, slug).Scan(&exists)
	return exists, err
}

func (s *Store) PersistCollection(ctx context.Context, collection collections.Collection) (collections.Collection, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.collections (id, user_id, name, slug, description, visibility, created_at, updated_at)
		values ($1::uuid, $2::uuid, $3, $4, $5, $6::public.content_visibility, coalesce($7::timestamptz, now()), coalesce($8::timestamptz, now()))
		on conflict (id)
		do update set
			name = excluded.name,
			slug = excluded.slug,
			description = excluded.description,
			updated_at = now()
		returning id::text, user_id::text, name, slug, description, visibility::text, created_at, updated_at
	`, collection.ID, collection.UserID, collection.Name, collection.Slug, collection.Description, defaultString(collection.Visibility, "public"), nullableTime(collection.CreatedAt), nullableTime(collection.UpdatedAt))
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
		where collection_id::text = any($1)
		order by collection_id asc, position asc, added_at asc
	`, collectionIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanCollectionItems(rows)
}

func (s *Store) ListCollectionItems(ctx context.Context, collectionID string) ([]collections.CollectionItem, error) {
	rows, err := s.pool.Query(ctx, `
		select id::text, collection_id::text, media_id::text, position, added_at
		from public.collection_items
		where collection_id = $1::uuid
		order by position asc, added_at asc
	`, collectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanCollectionItems(rows)
}

func (s *Store) FindCollectionItemByCollectionAndMedia(ctx context.Context, collectionID string, mediaID string) (collections.CollectionItem, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, collection_id::text, media_id::text, position, added_at
		from public.collection_items
		where collection_id = $1::uuid
			and media_id = $2::uuid
		limit 1
	`, collectionID, mediaID)
	item, err := scanCollectionItem(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return collections.CollectionItem{}, false, nil
	}
	if err != nil {
		return collections.CollectionItem{}, false, err
	}
	return item, true, nil
}

func (s *Store) FindCollectionItemByIDAndCollection(ctx context.Context, itemID string, collectionID string) (collections.CollectionItem, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, collection_id::text, media_id::text, position, added_at
		from public.collection_items
		where id = $1::uuid
			and collection_id = $2::uuid
		limit 1
	`, itemID, collectionID)
	item, err := scanCollectionItem(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return collections.CollectionItem{}, false, nil
	}
	if err != nil {
		return collections.CollectionItem{}, false, err
	}
	return item, true, nil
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
		values ($1::uuid, $2::uuid, $3::uuid, $4, coalesce($5::timestamptz, now()))
		on conflict (collection_id, media_id)
		do update set position = public.collection_items.position
		returning id::text, collection_id::text, media_id::text, position, added_at
	`, item.ID, item.CollectionID, item.MediaID, item.Position, nullableTime(item.AddedAt))
	return scanCollectionItem(row)
}

func (s *Store) PersistCollectionItems(ctx context.Context, items []collections.CollectionItem) ([]collections.CollectionItem, error) {
	if len(items) == 0 {
		return []collections.CollectionItem{}, nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	updated := make([]collections.CollectionItem, 0, len(items))
	for _, item := range items {
		row := tx.QueryRow(ctx, `
			update public.collection_items
			set position = $3
			where id = $1::uuid
				and collection_id = $2::uuid
			returning id::text, collection_id::text, media_id::text, position, added_at
		`, item.ID, item.CollectionID, item.Position)
		saved, err := scanCollectionItem(row)
		if err != nil {
			return nil, err
		}
		updated = append(updated, saved)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return updated, nil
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
		where id::text = any($1)
	`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	mediaItems := []collections.Media{}
	for rows.Next() {
		media, err := scanCollectionMedia(rows)
		if err != nil {
			return nil, err
		}
		mediaItems = append(mediaItems, media)
	}
	return mediaItems, rows.Err()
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
	media, err := scanCollectionMedia(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return collections.Media{}, false, nil
	}
	if err != nil {
		return collections.Media{}, false, err
	}
	return media, true, nil
}

func (s *Store) PersistCollectionMedia(ctx context.Context, media collections.Media) (collections.Media, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.media (
			id, media_type, tmdb_id, media_variant, parent_media_id, variant_season_number,
			title, release_year, poster_path, backdrop_path
		)
		values (
			$1::uuid, $2::public.media_type, $3, $4::public.media_variant, $5::uuid, $6,
			$7, $8, $9, $10
		)
		on conflict (media_type, tmdb_id, media_variant)
		do update set
			parent_media_id = excluded.parent_media_id,
			variant_season_number = excluded.variant_season_number,
			title = excluded.title,
			release_year = excluded.release_year,
			poster_path = excluded.poster_path,
			backdrop_path = excluded.backdrop_path,
			updated_at = now()
		returning id::text, media_type::text, tmdb_id, title, release_year,
			poster_path, backdrop_path, media_variant::text, parent_media_id::text, variant_season_number
	`, media.ID, media.MediaType, media.TMDBID, media.Variant, media.ParentMediaID, media.VariantSeasonNumber, media.Title, media.ReleaseYear, media.PosterPath, media.BackdropPath)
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
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	var postID string
	if err := tx.QueryRow(ctx, `
		insert into public.posts (user_id, media_id, body)
		values ($1::uuid, $2::uuid, $3)
		returning id::text
	`, activity.ActorID, activity.MediaID, activity.Body).Scan(&postID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		insert into public.activity_events (
			actor_id, activity_type, media_id, library_entry_id, post_id, metadata
		)
		values ($1::uuid, $2::public.activity_type, $3::uuid, $4::uuid, $5::uuid, $6::jsonb)
	`, activity.ActorID, activity.ActivityType, activity.MediaID, activity.LibraryEntryID, postID, activity.Metadata); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func scanCollectionUser(row rowScanner) (collections.User, error) {
	var user collections.User
	if err := row.Scan(
		&user.ID,
		&user.Username,
		&user.AvatarURL,
		&user.Role,
		&user.IsActive,
	); err != nil {
		return collections.User{}, err
	}
	return user, nil
}

func scanCollection(row rowScanner) (collections.Collection, error) {
	var collection collections.Collection
	var createdAt pgtype.Timestamptz
	var updatedAt pgtype.Timestamptz
	if err := row.Scan(
		&collection.ID,
		&collection.UserID,
		&collection.Name,
		&collection.Slug,
		&collection.Description,
		&collection.Visibility,
		&createdAt,
		&updatedAt,
	); err != nil {
		return collections.Collection{}, err
	}
	if createdAt.Valid {
		collection.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		collection.UpdatedAt = updatedAt.Time
	}
	return collection, nil
}

func scanCollections(rows pgx.Rows) ([]collections.Collection, error) {
	collectionList := []collections.Collection{}
	for rows.Next() {
		collection, err := scanCollection(rows)
		if err != nil {
			return nil, err
		}
		collectionList = append(collectionList, collection)
	}
	return collectionList, rows.Err()
}

func scanCollectionItem(row rowScanner) (collections.CollectionItem, error) {
	var item collections.CollectionItem
	var addedAt pgtype.Timestamptz
	if err := row.Scan(
		&item.ID,
		&item.CollectionID,
		&item.MediaID,
		&item.Position,
		&addedAt,
	); err != nil {
		return collections.CollectionItem{}, err
	}
	if addedAt.Valid {
		item.AddedAt = addedAt.Time
	}
	return item, nil
}

func scanCollectionItems(rows pgx.Rows) ([]collections.CollectionItem, error) {
	items := []collections.CollectionItem{}
	for rows.Next() {
		item, err := scanCollectionItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func scanCollectionMedia(row rowScanner) (collections.Media, error) {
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
