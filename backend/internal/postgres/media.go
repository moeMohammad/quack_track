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
			title, release_date, release_year, poster_path, backdrop_path, rating_10, genres
		)
		values (
			$1::public.media_type, $2, $3::public.media_variant, $4::uuid, $5, $6, $7::date, $8, $9, $10, $11, $12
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

func (s *Store) EnsureMedia(ctx context.Context, mediaType string, tmdbID int64, variant string, detail catalog.MediaDetail) error {
	existing, ok, err := s.FindMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return err
	}
	expectedTitle := defaultTitle(detail.Title)
	if ok {
		if existing.Title != expectedTitle {
			existing.Title = expectedTitle
			existing.ReleaseYear = detail.ReleaseYear
			existing.PosterPath = detail.PosterPath
			existing.BackdropPath = detail.BackdropPath
			existing.Rating10 = detail.Rating10
			existing.Genres = nonNilStrings(detail.Genres)
			_, err := s.SaveMedia(ctx, existing)
			return err
		}
		return nil
	}
	media := library.Media{
		MediaType:    mediaType,
		TMDBID:       tmdbID,
		Variant:      variant,
		Title:        defaultTitle(detail.Title),
		ReleaseDate:  parseDateOnlyPointer(detail.ReleaseDate),
		ReleaseYear:  detail.ReleaseYear,
		PosterPath:   detail.PosterPath,
		BackdropPath: detail.BackdropPath,
		Rating10:     detail.Rating10,
		Genres:       nonNilStrings(detail.Genres),
	}
	if variant == "specials" {
		parent, ok, err := s.FindMedia(ctx, mediaType, tmdbID, "main")
		if err != nil {
			return err
		}
		if !ok {
			parentTitle := strings.TrimSuffix(defaultTitle(detail.Title), ": Specials")
			if detail.ParentTitle != nil && strings.TrimSpace(*detail.ParentTitle) != "" {
				parentTitle = strings.TrimSpace(*detail.ParentTitle)
			}
			parent, err = s.SaveMedia(ctx, library.Media{
				MediaType: mediaType,
				TMDBID:    tmdbID,
				Variant:   "main",
				Title:     defaultTitle(parentTitle),
			})
			if err != nil {
				return err
			}
		}
		seasonNumber := 0
		media.ParentMediaID = &parent.ID
		media.VariantSeasonNumber = &seasonNumber
	}
	_, err = s.SaveMedia(ctx, media)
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

func parseDateOnlyPointer(value *string) *time.Time {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	parsed, err := time.Parse(time.DateOnly, strings.TrimSpace(*value))
	if err != nil {
		return nil
	}
	return &parsed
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
