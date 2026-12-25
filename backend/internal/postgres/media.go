package postgres

import (
	"context"
	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/library"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *Store) FindMedia(ctx context.Context, mediaType string, tmdbID int64, variant string) (library.Media, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select `+mediaColumns+`
		from public.media
		where media_type = $1::public.media_type
			and tmdb_id = $2
			and media_variant = $3::public.media_variant
		limit 1
	`, mediaType, tmdbID, variant)
	return found(scanLibraryMedia(row))
}

func (s *Store) FindMediaByID(ctx context.Context, mediaID string) (library.Media, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select `+mediaColumns+`
		from public.media
		where id = $1::uuid
		limit 1
	`, mediaID)
	return found(scanLibraryMedia(row))
}

func (s *Store) SaveMedia(ctx context.Context, media library.Media) (library.Media, error) {
	releaseDate := dateOnlyString(media.ReleaseDate)
	row := s.pool.QueryRow(ctx, `
		insert into public.media (
			media_type, tmdb_id, media_variant, parent_media_id, variant_season_number,
			title, release_date, release_year, poster_path, backdrop_path, rating_10, genres,
			vote_count, runtime_minutes, is_adult, metadata_synced_at
		)
		values (
			$1::public.media_type, $2, $3::public.media_variant, $4::uuid, $5, $6, $7::date, $8, $9, $10, $11, $12,
			$13, nullif($14::integer, 0), $15, now()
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
			vote_count = excluded.vote_count,
			runtime_minutes = excluded.runtime_minutes,
			is_adult = excluded.is_adult,
			metadata_synced_at = now(),
			updated_at = now()
		returning `+mediaColumns+`
	`, media.MediaType, media.TMDBID, media.Variant, media.ParentMediaID, media.VariantSeasonNumber, media.Title, releaseDate, media.ReleaseYear, media.PosterPath, media.BackdropPath, media.Rating10, nonNilStrings(media.Genres),
		media.VoteCount, media.RuntimeMinutes, media.IsAdult)
	return scanLibraryMedia(row)
}

// SyncMedia refreshes stored display and release metadata for media that
// already exists, so library posters, titles, and sitemap slugs stay aligned
// with TMDB. It never inserts: browsing or crawling untracked titles must not
// grow public.media without bound. User flows (library, reviews, collections)
// create media rows on demand themselves.
func (s *Store) SyncMedia(ctx context.Context, mediaType string, tmdbID int64, variant string, detail catalog.MediaDetail) error {
	return s.syncMedia(ctx, mediaType, tmdbID, variant, detail, `
			and (
				title is distinct from $4
				or release_date is distinct from $5::date
				or release_year is distinct from $6
				or poster_path is distinct from $7
				or backdrop_path is distinct from $8
				or rating_10 is distinct from $9::numeric(3,1)
				or genres is distinct from $10
				or vote_count is null
				or runtime_minutes is distinct from coalesce(nullif($12::integer, 0), runtime_minutes)
				or is_adult is distinct from $13
			)`)
}

// SyncMediaAndMarkChecked updates stored display metadata and advances
// metadata_synced_at even when nothing changed, so background refreshes do not
// repeatedly re-check unchanged titles. The media_set_updated_at trigger only
// bumps updated_at when a content column actually changes.
func (s *Store) SyncMediaAndMarkChecked(ctx context.Context, mediaType string, tmdbID int64, variant string, detail catalog.MediaDetail) error {
	return s.syncMedia(ctx, mediaType, tmdbID, variant, detail, "")
}

// syncMedia ends the update with filter, which narrows its where clause.
// vote_count always ends up set, because null marks rows that still need a
// refresh, and drifts of up to 10% are ignored so new votes alone do not bump
// updated_at and sitemap <lastmod>.
func (s *Store) syncMedia(ctx context.Context, mediaType string, tmdbID int64, variant string, detail catalog.MediaDetail, filter string) error {
	expectedTitle := defaultString(strings.TrimSpace(detail.Title), "Untitled")
	releaseDate := parseDateOnlyPointer(detail.ReleaseDate)
	releaseYear := validReleaseYear(detail.ReleaseYear)
	rating10 := validRating10(detail.Rating10)
	genres := nonNilStrings(detail.Genres)
	voteCount := 0
	if detail.VoteCount != nil {
		voteCount = *detail.VoteCount
	}
	_, err := s.pool.Exec(ctx, `
		update public.media
		set title = $4,
			release_date = $5::date,
			release_year = $6,
			poster_path = $7,
			backdrop_path = $8,
			rating_10 = $9::numeric(3,1),
			genres = $10,
			vote_count = case when abs(vote_count - $11::integer) * 10 <= vote_count then vote_count else $11::integer end,
			runtime_minutes = coalesce(nullif($12::integer, 0), runtime_minutes),
			is_adult = $13,
			metadata_synced_at = now()
		where media_type = $1::public.media_type
			and tmdb_id = $2
			and media_variant = $3::public.media_variant`+filter, mediaType, tmdbID, variant, expectedTitle, releaseDate, releaseYear, detail.PosterPath, detail.BackdropPath, rating10, genres,
		voteCount, detail.Runtime, detail.Adult)
	return err
}

// MarkMediaMetadataSynced records that TMDB no longer has the title.
func (s *Store) MarkMediaMetadataSynced(ctx context.Context, mediaType string, tmdbID int64, variant string) error {
	_, err := s.pool.Exec(ctx, `
		update public.media
		set metadata_synced_at = now(),
			vote_count = coalesce(vote_count, 0)
		where media_type = $1::public.media_type
			and tmdb_id = $2
			and media_variant = $3::public.media_variant
	`, mediaType, tmdbID, variant)
	return err
}

// ListStaleMedia also returns rows without a vote_count, which were stored
// before runtime, votes, and the adult flag were saved.
func (s *Store) ListStaleMedia(ctx context.Context, staleBefore time.Time, limit int) ([]catalog.StaleMediaRef, error) {
	rows, err := s.pool.Query(ctx, `
		select media_type::text, tmdb_id, media_variant::text, poster_path
		from public.media
		where metadata_synced_at is null or metadata_synced_at < $1 or vote_count is null
		order by metadata_synced_at asc nulls first, updated_at asc
		limit $2
	`, staleBefore.UTC(), limit)
	return collect(rows, err, func(row pgx.Row) (catalog.StaleMediaRef, error) {
		var ref catalog.StaleMediaRef
		err := row.Scan(&ref.MediaType, &ref.TMDBID, &ref.Variant, &ref.PosterPath)
		return ref, err
	})
}

// SyncMediaArtworkBatch opportunistically refreshes poster_path and
// backdrop_path on existing main media rows from TMDB list/search payloads.
func (s *Store) SyncMediaArtworkBatch(ctx context.Context, items []catalog.MediaArtworkSync) error {
	mediaTypes := make([]string, 0, len(items))
	tmdbIDs := make([]int64, 0, len(items))
	posterPaths := make([]*string, 0, len(items))
	backdropPaths := make([]*string, 0, len(items))
	for _, item := range items {
		mediaTypes = append(mediaTypes, item.MediaType)
		tmdbIDs = append(tmdbIDs, item.TMDBID)
		posterPaths = append(posterPaths, item.PosterPath)
		backdropPaths = append(backdropPaths, item.BackdropPath)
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
	var stats catalog.CommunityStats
	if err := s.pool.QueryRow(ctx, `
		select avg(le.score)::float8, count(le.score)::bigint
		from public.media m
		join public.library_entries le on le.media_id = m.id
		where m.media_type = $1::public.media_type
			and m.tmdb_id = $2
			and m.media_variant = $3::public.media_variant
			and le.score is not null
	`, mediaType, tmdbID, variant).Scan(&stats.Rating10, &stats.RatingCount); err != nil {
		return catalog.CommunityStats{}, err
	}
	return stats, nil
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
		var season catalog.CommunityStats
		if err := rows.Scan(&seasonNumber, &season.Rating10, &season.RatingCount); err != nil {
			return nil, err
		}
		stats[seasonNumber] = season
	}
	return stats, rows.Err()
}

const mediaColumns = `id::text, media_type::text, tmdb_id, media_variant::text,
	parent_media_id::text, variant_season_number, title,
	release_date, release_year, poster_path, backdrop_path, rating_10::float8,
	genres`

func scanLibraryMedia(row pgx.Row) (library.Media, error) {
	var media library.Media
	err := row.Scan(
		&media.ID,
		&media.MediaType,
		&media.TMDBID,
		&media.Variant,
		&media.ParentMediaID,
		&media.VariantSeasonNumber,
		&media.Title,
		&media.ReleaseDate,
		&media.ReleaseYear,
		&media.PosterPath,
		&media.BackdropPath,
		&media.Rating10,
		&media.Genres,
	)
	if err != nil {
		return library.Media{}, err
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
