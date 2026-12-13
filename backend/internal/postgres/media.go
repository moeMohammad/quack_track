package postgres

import (
	"context"
	"errors"
	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/library"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Store) FindMedia(ctx context.Context, mediaType string, tmdbID int64, variant string) (library.Media, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, media_type::text, tmdb_id, media_variant::text,
			parent_media_id::text, variant_season_number, title,
			release_date::text, release_year, poster_path, backdrop_path, rating_10::float8,
			genres
		from public.media
		where media_type = $1::public.media_type
			and tmdb_id = $2
			and media_variant = $3::public.media_variant
		limit 1
	`, mediaType, tmdbID, variant)
	media, err := scanLibraryMedia(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return library.Media{}, false, nil
	}
	if err != nil {
		return library.Media{}, false, err
	}
	return media, true, nil
}

func (s *Store) FindMediaByID(ctx context.Context, mediaID string) (library.Media, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, media_type::text, tmdb_id, media_variant::text,
			parent_media_id::text, variant_season_number, title,
			release_date::text, release_year, poster_path, backdrop_path, rating_10::float8,
			genres
		from public.media
		where id = $1::uuid
		limit 1
	`, mediaID)
	media, err := scanLibraryMedia(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return library.Media{}, false, nil
	}
	if err != nil {
		return library.Media{}, false, err
	}
	return media, true, nil
}

func (s *Store) SaveMedia(ctx context.Context, media library.Media) (library.Media, error) {
	releaseDate := dateOnlyString(media.ReleaseDate)
	row := s.pool.QueryRow(ctx, `
		insert into public.media (
			media_type, tmdb_id, media_variant, parent_media_id, variant_season_number,
			title, release_date, release_year, poster_path, backdrop_path, rating_10, genres,
			metadata_synced_at
		)
		values (
			$1::public.media_type, $2, $3::public.media_variant, $4::uuid, $5, $6, $7::date, $8, $9, $10, $11, $12,
			now()
		)
		on conflict (media_type, tmdb_id, media_variant)
		do update set
			parent_media_id = excluded.parent_media_id,
			variant_season_number = excluded.variant_season_number,
			title = excluded.title,
			release_date = excluded.release_date,
			release_year = excluded.release_year,
			poster_path = excluded.poster_path,
			backdrop_path = excluded.backdrop_path,
			rating_10 = excluded.rating_10,
			genres = excluded.genres,
			metadata_synced_at = now(),
			updated_at = now()
		returning id::text, media_type::text, tmdb_id, media_variant::text,
			parent_media_id::text, variant_season_number, title,
			release_date::text, release_year, poster_path, backdrop_path, rating_10::float8,
			genres
	`, media.MediaType, media.TMDBID, media.Variant, media.ParentMediaID, media.VariantSeasonNumber, media.Title, releaseDate, media.ReleaseYear, media.PosterPath, media.BackdropPath, media.Rating10, nonNilStrings(media.Genres))
	return scanLibraryMedia(row)
}

func (s *Store) UpdateMediaReleaseDate(ctx context.Context, mediaType string, tmdbID int64, variant string, releaseDate *time.Time) error {
	// Existing rows only: catalog browsing of media nobody has saved must not
	// create rows. `is distinct from` is null-safe and skips no-op writes.
	_, err := s.pool.Exec(ctx, `
		update public.media
		set release_date = $4::date, updated_at = now()
		where media_type = $1::public.media_type
			and tmdb_id = $2
			and media_variant = $3::public.media_variant
			and release_date is distinct from $4::date
	`, mediaType, tmdbID, variant, dateOnlyString(releaseDate))
	return err
}

// SyncMedia refreshes stored display and release metadata for media that
// already exists, so library posters, titles, and sitemap slugs stay aligned
// with TMDB. It never inserts: browsing or crawling untracked titles must not
// grow public.media without bound. User flows (library, reviews, collections)
// create media rows on demand themselves.
func (s *Store) SyncMedia(ctx context.Context, mediaType string, tmdbID int64, variant string, detail catalog.MediaDetail) error {
	expectedTitle := defaultTitle(detail.Title)
	releaseDate := parseDateOnlyPointer(detail.ReleaseDate)
	releaseYear := validReleaseYear(detail.ReleaseYear)
	rating10 := validRating10(detail.Rating10)
	genres := nonNilStrings(detail.Genres)
	_, err := s.pool.Exec(ctx, `
		update public.media
		set title = $4,
			release_date = $5::date,
			release_year = $6,
			poster_path = $7,
			backdrop_path = $8,
			rating_10 = $9::numeric(3,1),
			genres = $10,
			metadata_synced_at = now()
		where media_type = $1::public.media_type
			and tmdb_id = $2
			and media_variant = $3::public.media_variant
			and (
				title is distinct from $4
				or release_date is distinct from $5::date
				or release_year is distinct from $6
				or poster_path is distinct from $7
				or backdrop_path is distinct from $8
				or rating_10 is distinct from $9::numeric(3,1)
				or genres is distinct from $10
			)
	`, mediaType, tmdbID, variant, expectedTitle, releaseDate, releaseYear, detail.PosterPath, detail.BackdropPath, rating10, genres)
	return err
}

// SyncMediaAndMarkChecked updates stored display metadata and advances
// metadata_synced_at even when nothing changed, so background refreshes do not
// repeatedly re-check unchanged titles. The media_set_updated_at trigger only
// bumps updated_at when a content column actually changes.
func (s *Store) SyncMediaAndMarkChecked(ctx context.Context, mediaType string, tmdbID int64, variant string, detail catalog.MediaDetail) error {
	expectedTitle := defaultTitle(detail.Title)
	releaseDate := parseDateOnlyPointer(detail.ReleaseDate)
	releaseYear := validReleaseYear(detail.ReleaseYear)
	rating10 := validRating10(detail.Rating10)
	genres := nonNilStrings(detail.Genres)
	_, err := s.pool.Exec(ctx, `
		update public.media
		set title = $4,
			release_date = $5::date,
			release_year = $6,
			poster_path = $7,
			backdrop_path = $8,
			rating_10 = $9::numeric(3,1),
			genres = $10,
			metadata_synced_at = now()
		where media_type = $1::public.media_type
			and tmdb_id = $2
			and media_variant = $3::public.media_variant
	`, mediaType, tmdbID, variant, expectedTitle, releaseDate, releaseYear, detail.PosterPath, detail.BackdropPath, rating10, genres)
	return err
}

func (s *Store) MarkMediaMetadataSynced(ctx context.Context, mediaType string, tmdbID int64, variant string) error {
	_, err := s.pool.Exec(ctx, `
		update public.media
		set metadata_synced_at = now()
		where media_type = $1::public.media_type
			and tmdb_id = $2
			and media_variant = $3::public.media_variant
	`, mediaType, tmdbID, variant)
	return err
}

func (s *Store) ListStaleMedia(ctx context.Context, staleBefore time.Time, limit int) ([]catalog.StaleMediaRef, error) {
	if limit <= 0 {
		return []catalog.StaleMediaRef{}, nil
	}
	rows, err := s.pool.Query(ctx, `
		select media_type::text, tmdb_id, media_variant::text, poster_path
		from public.media
		where metadata_synced_at is null or metadata_synced_at < $1
		order by metadata_synced_at asc nulls first, updated_at asc
		limit $2
	`, staleBefore.UTC(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	refs := make([]catalog.StaleMediaRef, 0, limit)
	for rows.Next() {
		var ref catalog.StaleMediaRef
		if err := rows.Scan(&ref.MediaType, &ref.TMDBID, &ref.Variant, &ref.PosterPath); err != nil {
			return nil, err
		}
		refs = append(refs, ref)
	}
	return refs, rows.Err()
}

// SyncMediaArtworkBatch opportunistically refreshes poster_path and
// backdrop_path on existing main media rows from TMDB list/search payloads.
func (s *Store) SyncMediaArtworkBatch(ctx context.Context, items []catalog.MediaArtworkSync) error {
	if len(items) == 0 {
		return nil
	}
	mediaTypes := make([]string, 0, len(items))
	tmdbIDs := make([]int64, 0, len(items))
	posterPaths := make([]*string, 0, len(items))
	backdropPaths := make([]*string, 0, len(items))
	for _, item := range items {
		if (item.MediaType != "movie" && item.MediaType != "tv") || item.TMDBID <= 0 {
			continue
		}
		if item.PosterPath == nil && item.BackdropPath == nil {
			continue
		}
		mediaTypes = append(mediaTypes, item.MediaType)
		tmdbIDs = append(tmdbIDs, item.TMDBID)
		posterPaths = append(posterPaths, item.PosterPath)
		backdropPaths = append(backdropPaths, item.BackdropPath)
	}
	if len(mediaTypes) == 0 {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		update public.media as m
		set poster_path = coalesce(u.poster_path, m.poster_path),
			backdrop_path = coalesce(u.backdrop_path, m.backdrop_path)
		from unnest($1::text[], $2::bigint[], $3::text[], $4::text[])
			as u(media_type, tmdb_id, poster_path, backdrop_path)
		where m.media_type = u.media_type::public.media_type
			and m.tmdb_id = u.tmdb_id
			and m.media_variant = 'main'::public.media_variant
			and (
				(u.poster_path is not null and m.poster_path is distinct from u.poster_path)
				or (u.backdrop_path is not null and m.backdrop_path is distinct from u.backdrop_path)
			)
	`, mediaTypes, tmdbIDs, posterPaths, backdropPaths)
	return err
}

func (s *Store) MediaCommunityStats(ctx context.Context, mediaType string, tmdbID int64, variant string) (catalog.CommunityStats, error) {
	var rating pgtype.Float8
	var count int64
	if err := s.pool.QueryRow(ctx, `
		select avg(le.score)::float8, count(le.score)::bigint
		from public.media m
		join public.library_entries le on le.media_id = m.id
		where m.media_type = $1::public.media_type
			and m.tmdb_id = $2
			and m.media_variant = $3::public.media_variant
			and le.score is not null
	`, mediaType, tmdbID, variant).Scan(&rating, &count); err != nil {
		return catalog.CommunityStats{}, err
	}
	return catalog.CommunityStats{Rating10: float8Pointer(rating), RatingCount: count}, nil
}

func (s *Store) SeasonCommunityStats(ctx context.Context, mediaType string, tmdbID int64, variant string) (map[int]catalog.CommunityStats, error) {
	rows, err := s.pool.Query(ctx, `
		select sp.season_number, avg(sp.score)::float8, count(sp.score)::bigint
		from public.media m
		join public.library_entries le on le.media_id = m.id
		join public.season_progress sp on sp.library_entry_id = le.id
		where m.media_type = $1::public.media_type
			and m.tmdb_id = $2
			and m.media_variant = $3::public.media_variant
			and sp.score is not null
		group by sp.season_number
	`, mediaType, tmdbID, variant)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	stats := map[int]catalog.CommunityStats{}
	for rows.Next() {
		var seasonNumber int
		var rating pgtype.Float8
		var count int64
		if err := rows.Scan(&seasonNumber, &rating, &count); err != nil {
			return nil, err
		}
		stats[seasonNumber] = catalog.CommunityStats{
			Rating10:    float8Pointer(rating),
			RatingCount: count,
		}
	}
	return stats, rows.Err()
}

func scanLibraryMedia(row rowScanner) (library.Media, error) {
	var media library.Media
	var releaseDate *string
	err := row.Scan(
		&media.ID,
		&media.MediaType,
		&media.TMDBID,
		&media.Variant,
		&media.ParentMediaID,
		&media.VariantSeasonNumber,
		&media.Title,
		&releaseDate,
		&media.ReleaseYear,
		&media.PosterPath,
		&media.BackdropPath,
		&media.Rating10,
		&media.Genres,
	)
	if err != nil {
		return library.Media{}, err
	}
	if releaseDate != nil && *releaseDate != "" {
		if parsed, err := time.Parse(time.DateOnly, *releaseDate); err == nil {
			media.ReleaseDate = &parsed
		}
	}
	if media.Genres == nil {
		media.Genres = []string{}
	}
	return media, nil
}

func dateOnlyString(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := value.Format(time.DateOnly)
	return &formatted
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func defaultTitle(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "Untitled"
	}
	return value
}

func parseDateOnlyPointer(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	parsed, err := time.Parse(time.DateOnly, trimmed)
	if err != nil {
		return nil
	}
	formatted := parsed.Format(time.DateOnly)
	return &formatted
}

func validReleaseYear(value *int) *int {
	if value == nil || *value < 1800 || *value > 2100 {
		return nil
	}
	return value
}

func validRating10(value *float64) *float64 {
	if value == nil || *value < 0 || *value > 10 {
		return nil
	}
	return value
}
