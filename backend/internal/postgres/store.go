package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"quacktrack/backend/internal/admin"
	"quacktrack/backend/internal/announcements"
	"quacktrack/backend/internal/app"
	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/collections"
	"quacktrack/backend/internal/feed"
	"quacktrack/backend/internal/httpapi"
	"quacktrack/backend/internal/library"
	"quacktrack/backend/internal/moderation"
	"quacktrack/backend/internal/notifications"
	"quacktrack/backend/internal/profilemedia"
	"quacktrack/backend/internal/recommendations"
	"quacktrack/backend/internal/reports"
	"quacktrack/backend/internal/reviews"
	"quacktrack/backend/internal/seo"
)

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	return pgxpool.New(ctx, databaseURL)
}

func (s *Store) CreateUser(ctx context.Context, user app.User, passwordHash string) (app.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return app.User{}, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	row := tx.QueryRow(ctx, `
		insert into public.users (email, username, bio, avatar_url, banner_url, age_confirmed_at, terms_accepted_at)
		values ($1, $2, $3, $4, $5, now(), now())
		returning id::text, email, username, role::text, bio, avatar_url, banner_url,
			email_verified_at, is_active, account_status::text, created_at, profile_visibility::text
	`, user.Email, user.Username, user.Bio, user.AvatarURL, user.BannerURL)
	created, err := scanUser(row)
	if err != nil {
		return app.User{}, mapCreateUserError(err)
	}

	if _, err = tx.Exec(ctx, `
		insert into private.user_credentials (user_id, password_hash)
		values ($1::uuid, $2)
	`, created.ID, passwordHash); err != nil {
		return app.User{}, err
	}

	if err = tx.Commit(ctx); err != nil {
		return app.User{}, err
	}
	return created, nil
}

func (s *Store) FindUserByIdentifier(ctx context.Context, identifier string) (app.User, app.Credential, error) {
	identifier = strings.TrimSpace(identifier)
	column := "username"
	if strings.Contains(identifier, "@") {
		column = "email"
	}
	row := s.pool.QueryRow(ctx, `
		select u.id::text, u.email, u.username, u.role::text, u.bio, u.avatar_url, u.banner_url,
			u.email_verified_at, u.is_active, u.account_status::text, u.created_at,
			u.profile_visibility::text, c.password_hash
		from public.users u
		join private.user_credentials c on c.user_id = u.id
		where lower(`+column+`) = lower($1)
		limit 1
	`, identifier)
	user, credential, err := scanUserCredential(row)
	if err != nil {
		return app.User{}, app.Credential{}, err
	}
	return user, credential, nil
}

func (s *Store) FindUserByEmail(ctx context.Context, email string) (app.User, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, email, username, role::text, bio, avatar_url, banner_url,
			email_verified_at, is_active, account_status::text, created_at, profile_visibility::text
		from public.users
		where lower(email) = lower($1)
		limit 1
	`, strings.TrimSpace(email))
	return scanUser(row)
}

func (s *Store) FindUserByID(ctx context.Context, userID string) (app.User, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, email, username, role::text, bio, avatar_url, banner_url,
			email_verified_at, is_active, account_status::text, created_at, profile_visibility::text
		from public.users
		where id = $1::uuid
		limit 1
	`, strings.TrimSpace(userID))
	return scanUser(row)
}

func (s *Store) FindUser(ctx context.Context, userID string) (profilemedia.User, bool, error) {
	user, err := s.FindUserByID(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return profilemedia.User{}, false, nil
	}
	if err != nil {
		return profilemedia.User{}, false, err
	}
	return profileMediaUserFromApp(user), true, nil
}

func (s *Store) FindUserByUsername(ctx context.Context, username string) (app.User, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, email, username, role::text, bio, avatar_url, banner_url,
			email_verified_at, is_active, account_status::text, created_at, profile_visibility::text
		from public.users
		where lower(username) = lower($1)
		limit 1
	`, strings.TrimSpace(username))
	return scanUser(row)
}

func (s *Store) FindUserBySessionHash(ctx context.Context, sessionHash string, now time.Time) (app.User, error) {
	row := s.pool.QueryRow(ctx, `
		select u.id::text, u.email, u.username, u.role::text, u.bio, u.avatar_url, u.banner_url,
			u.email_verified_at, u.is_active, u.account_status::text, u.created_at,
			u.profile_visibility::text
		from private.user_sessions s
		join public.users u on u.id = s.user_id
		where s.token_hash = $1
			and s.revoked_at is null
			and s.expires_at > $2
		limit 1
	`, sessionHash, now)
	return scanUser(row)
}

func (s *Store) FindCredentialByUserID(ctx context.Context, userID string) (app.Credential, error) {
	row := s.pool.QueryRow(ctx, `
		select user_id::text, password_hash
		from private.user_credentials
		where user_id = $1::uuid
	`, userID)
	var credential app.Credential
	if err := row.Scan(&credential.UserID, &credential.PasswordHash); err != nil {
		return app.Credential{}, err
	}
	return credential, nil
}

func (s *Store) UpsertCredential(ctx context.Context, credential app.Credential) error {
	_, err := s.pool.Exec(ctx, `
		insert into private.user_credentials (user_id, password_hash)
		values ($1::uuid, $2)
		on conflict (user_id) do update set password_hash = excluded.password_hash
	`, credential.UserID, credential.PasswordHash)
	return err
}

func (s *Store) UpdateUserProfile(ctx context.Context, userID string, bio *string) (app.User, error) {
	row := s.pool.QueryRow(ctx, `
		update public.users
		set bio = coalesce($2, bio),
			updated_at = now()
		where id = $1::uuid
		returning id::text, email, username, role::text, bio, avatar_url, banner_url,
			email_verified_at, is_active, account_status::text, created_at, profile_visibility::text
	`, userID, bio)
	return scanUser(row)
}

func (s *Store) UpdateAvatarURL(ctx context.Context, userID string, publicURL string) (profilemedia.User, error) {
	row := s.pool.QueryRow(ctx, `
		update public.users
		set avatar_url = $2,
			updated_at = now()
		where id = $1::uuid
		returning id::text, email, username, role::text, bio, avatar_url, banner_url,
			email_verified_at, is_active, account_status::text, created_at, profile_visibility::text
	`, userID, publicURL)
	user, err := scanUser(row)
	if err != nil {
		return profilemedia.User{}, err
	}
	return profileMediaUserFromApp(user), nil
}

func (s *Store) UpdateBannerURL(ctx context.Context, userID string, publicURL string) (profilemedia.User, error) {
	row := s.pool.QueryRow(ctx, `
		update public.users
		set banner_url = $2,
			updated_at = now()
		where id = $1::uuid
		returning id::text, email, username, role::text, bio, avatar_url, banner_url,
			email_verified_at, is_active, account_status::text, created_at, profile_visibility::text
	`, userID, publicURL)
	user, err := scanUser(row)
	if err != nil {
		return profilemedia.User{}, err
	}
	return profileMediaUserFromApp(user), nil
}

func (s *Store) MarkUserEmailVerified(ctx context.Context, userID string, verifiedAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update public.users
		set email_verified_at = coalesce(email_verified_at, $2),
			updated_at = now()
		where id = $1::uuid
	`, userID, verifiedAt)
	return err
}

func (s *Store) DeleteUser(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `
		delete from public.users
		where id = $1::uuid
	`, userID)
	return err
}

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

func (s *Store) EnsureMedia(ctx context.Context, mediaType string, tmdbID int64, variant string, detail catalog.MediaDetail) error {
	if _, ok, err := s.FindMedia(ctx, mediaType, tmdbID, variant); err != nil || ok {
		return err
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
	_, err := s.SaveMedia(ctx, media)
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

func (s *Store) FindEntry(ctx context.Context, userID string, mediaID string) (library.Entry, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, user_id::text, media_id::text, status::text, score::float8,
			is_favorite, favorited_at, started_at, completed_at, last_interacted_at, created_at, updated_at
		from public.library_entries
		where user_id = $1::uuid
			and media_id = $2::uuid
		limit 1
	`, userID, mediaID)
	entry, err := scanLibraryEntry(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return library.Entry{}, false, nil
	}
	if err != nil {
		return library.Entry{}, false, err
	}
	return entry, true, nil
}

func (s *Store) ListEntries(ctx context.Context, userID string, status string) ([]library.Entry, error) {
	var rows pgx.Rows
	var err error
	if status == "" {
		rows, err = s.pool.Query(ctx, `
			select id::text, user_id::text, media_id::text, status::text, score::float8,
				is_favorite, favorited_at, started_at, completed_at, last_interacted_at, created_at, updated_at
			from public.library_entries
			where user_id = $1::uuid
			order by last_interacted_at desc, id desc
		`, userID)
	} else {
		rows, err = s.pool.Query(ctx, `
			select id::text, user_id::text, media_id::text, status::text, score::float8,
				is_favorite, favorited_at, started_at, completed_at, last_interacted_at, created_at, updated_at
			from public.library_entries
			where user_id = $1::uuid
				and status = $2::public.library_status
			order by last_interacted_at desc, id desc
		`, userID, status)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := []library.Entry{}
	for rows.Next() {
		entry, err := scanLibraryEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *Store) SaveEntry(ctx context.Context, entry library.Entry) (library.Entry, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.library_entries (
			user_id, media_id, status, score, is_favorite, favorited_at,
			started_at, completed_at, last_interacted_at
		)
		values (
			$1::uuid, $2::uuid, $3::public.library_status, $4, $5, $6, $7, $8, $9
		)
		on conflict (user_id, media_id)
		do update set
			status = excluded.status,
			score = excluded.score,
			is_favorite = excluded.is_favorite,
			favorited_at = excluded.favorited_at,
			started_at = excluded.started_at,
			completed_at = excluded.completed_at,
			last_interacted_at = excluded.last_interacted_at,
			updated_at = now()
		returning id::text, user_id::text, media_id::text, status::text, score::float8,
			is_favorite, favorited_at, started_at, completed_at, last_interacted_at, created_at, updated_at
	`, entry.UserID, entry.MediaID, entry.Status, entry.Score, entry.Favorite, entry.FavoritedAt, entry.StartedAt, entry.CompletedAt, entry.LastInteractedAt)
	return scanLibraryEntry(row)
}

func (s *Store) DeleteEntry(ctx context.Context, userID string, mediaID string) error {
	_, err := s.pool.Exec(ctx, `
		delete from public.library_entries
		where user_id = $1::uuid
			and media_id = $2::uuid
	`, userID, mediaID)
	return err
}

func (s *Store) FindEpisodeProgress(ctx context.Context, libraryEntryID string, seasonNumber int) ([]library.EpisodeProgress, error) {
	rows, err := s.pool.Query(ctx, `
		select id::text, library_entry_id::text, season_number, episode_number,
			watched, watch_count, first_watched_at, last_watched_at, created_at, updated_at
		from public.episode_progress
		where library_entry_id = $1::uuid
			and season_number = $2
		order by episode_number asc
	`, libraryEntryID, seasonNumber)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	progress := []library.EpisodeProgress{}
	for rows.Next() {
		row, err := scanEpisodeProgress(rows)
		if err != nil {
			return nil, err
		}
		progress = append(progress, row)
	}
	return progress, rows.Err()
}

func (s *Store) FindEpisodeProgressEntry(ctx context.Context, libraryEntryID string, seasonNumber int, episodeNumber int) (library.EpisodeProgress, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, library_entry_id::text, season_number, episode_number,
			watched, watch_count, first_watched_at, last_watched_at, created_at, updated_at
		from public.episode_progress
		where library_entry_id = $1::uuid
			and season_number = $2
			and episode_number = $3
		limit 1
	`, libraryEntryID, seasonNumber, episodeNumber)
	progress, err := scanEpisodeProgress(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return library.EpisodeProgress{}, false, nil
	}
	if err != nil {
		return library.EpisodeProgress{}, false, err
	}
	return progress, true, nil
}

func (s *Store) FindLastWatchedEpisode(ctx context.Context, libraryEntryID string) (library.EpisodeProgress, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, library_entry_id::text, season_number, episode_number,
			watched, watch_count, first_watched_at, last_watched_at, created_at, updated_at
		from public.episode_progress
		where library_entry_id = $1::uuid
			and watched = true
		order by season_number desc, episode_number desc
		limit 1
	`, libraryEntryID)
	progress, err := scanEpisodeProgress(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return library.EpisodeProgress{}, false, nil
	}
	if err != nil {
		return library.EpisodeProgress{}, false, err
	}
	return progress, true, nil
}

func (s *Store) CountWatchedEpisodes(ctx context.Context, libraryEntryID string) (int, error) {
	row := s.pool.QueryRow(ctx, `
		select count(*)::int
		from public.episode_progress
		where library_entry_id = $1::uuid
			and watched = true
	`, libraryEntryID)
	var count int
	if err := row.Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) SaveEpisodeProgress(ctx context.Context, progress library.EpisodeProgress) (library.EpisodeProgress, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.episode_progress (
			library_entry_id, season_number, episode_number, watched, watch_count,
			first_watched_at, last_watched_at
		)
		values ($1::uuid, $2, $3, $4, $5, $6, $7)
		on conflict (library_entry_id, season_number, episode_number)
		do update set
			watched = excluded.watched,
			watch_count = excluded.watch_count,
			first_watched_at = excluded.first_watched_at,
			last_watched_at = excluded.last_watched_at,
			updated_at = now()
		returning id::text, library_entry_id::text, season_number, episode_number,
			watched, watch_count, first_watched_at, last_watched_at, created_at, updated_at
	`, progress.LibraryEntryID, progress.SeasonNumber, progress.EpisodeNumber, progress.Watched, progress.WatchCount, progress.FirstWatchedAt, progress.LastWatchedAt)
	return scanEpisodeProgress(row)
}

func (s *Store) FindSeasonProgressForEntry(ctx context.Context, libraryEntryID string) ([]library.SeasonProgress, error) {
	rows, err := s.pool.Query(ctx, `
		select id::text, library_entry_id::text, season_number, watched_episode_count,
			total_episode_count, is_completed, last_watched_episode_number,
			first_watched_at, last_watched_at, started_at_override, completed_at_override,
			status::text, score::float8, rewatches, created_at, updated_at
		from public.season_progress
		where library_entry_id = $1::uuid
		order by season_number asc
	`, libraryEntryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	seasons := []library.SeasonProgress{}
	for rows.Next() {
		season, err := scanSeasonProgress(rows)
		if err != nil {
			return nil, err
		}
		seasons = append(seasons, season)
	}
	return seasons, rows.Err()
}

func (s *Store) FindSeasonProgress(ctx context.Context, libraryEntryID string, seasonNumber int) (library.SeasonProgress, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, library_entry_id::text, season_number, watched_episode_count,
			total_episode_count, is_completed, last_watched_episode_number,
			first_watched_at, last_watched_at, started_at_override, completed_at_override,
			status::text, score::float8, rewatches, created_at, updated_at
		from public.season_progress
		where library_entry_id = $1::uuid
			and season_number = $2
		limit 1
	`, libraryEntryID, seasonNumber)
	season, err := scanSeasonProgress(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return library.SeasonProgress{}, false, nil
	}
	if err != nil {
		return library.SeasonProgress{}, false, err
	}
	return season, true, nil
}

func (s *Store) SaveSeasonProgress(ctx context.Context, progress library.SeasonProgress) (library.SeasonProgress, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.season_progress (
			library_entry_id, season_number, watched_episode_count, total_episode_count,
			is_completed, last_watched_episode_number, first_watched_at, last_watched_at,
			started_at_override, completed_at_override, status, score, rewatches
		)
		values (
			$1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11::public.library_status, $12, $13
		)
		on conflict (library_entry_id, season_number)
		do update set
			watched_episode_count = excluded.watched_episode_count,
			total_episode_count = excluded.total_episode_count,
			is_completed = excluded.is_completed,
			last_watched_episode_number = excluded.last_watched_episode_number,
			first_watched_at = excluded.first_watched_at,
			last_watched_at = excluded.last_watched_at,
			started_at_override = excluded.started_at_override,
			completed_at_override = excluded.completed_at_override,
			status = excluded.status,
			score = excluded.score,
			rewatches = excluded.rewatches,
			updated_at = now()
		returning id::text, library_entry_id::text, season_number, watched_episode_count,
			total_episode_count, is_completed, last_watched_episode_number,
			first_watched_at, last_watched_at, started_at_override, completed_at_override,
			status::text, score::float8, rewatches, created_at, updated_at
	`, progress.LibraryEntryID, progress.SeasonNumber, progress.WatchedEpisodeCount, progress.TotalEpisodeCount, progress.Completed, progress.LastWatchedEpisodeNumber, progress.FirstWatchedAt, progress.LastWatchedAt, progress.StartedAtOverride, progress.CompletedAtOverride, nullableString(progress.Status), progress.Score, progress.Rewatches)
	return scanSeasonProgress(row)
}

func (s *Store) SaveRewatchPass(ctx context.Context, pass library.RewatchPass) (library.RewatchPass, error) {
	if strings.TrimSpace(pass.ID) != "" {
		row := s.pool.QueryRow(ctx, `
			update public.rewatch_passes
			set status = $2::public.rewatch_status,
				completed_at = $3,
				updated_at = now()
			where id = $1::uuid
			returning id::text, library_entry_id::text, media_type::text, scope::text,
				season_number, status::text, started_at, completed_at, created_at, updated_at
		`, pass.ID, pass.Status, pass.CompletedAt)
		return scanRewatchPass(row)
	}
	row := s.pool.QueryRow(ctx, `
		insert into public.rewatch_passes (
			library_entry_id, media_type, scope, season_number, status, started_at, completed_at
		)
		values (
			$1::uuid, $2::public.media_type, $3::public.rewatch_scope, $4, $5::public.rewatch_status, $6, $7
		)
		returning id::text, library_entry_id::text, media_type::text, scope::text,
			season_number, status::text, started_at, completed_at, created_at, updated_at
	`, pass.LibraryEntryID, pass.MediaType, pass.Scope, pass.SeasonNumber, pass.Status, pass.StartedAt, pass.CompletedAt)
	return scanRewatchPass(row)
}

func (s *Store) CountMovieRewatches(ctx context.Context, libraryEntryID string) (int, error) {
	row := s.pool.QueryRow(ctx, `
		select count(*)::int
		from public.rewatch_passes
		where library_entry_id = $1::uuid
			and scope = 'movie'::public.rewatch_scope
			and status = 'completed'::public.rewatch_status
	`, libraryEntryID)
	var count int
	if err := row.Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) FindActiveSeasonRewatch(ctx context.Context, libraryEntryID string, seasonNumber int) (library.RewatchPass, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, library_entry_id::text, media_type::text, scope::text,
			season_number, status::text, started_at, completed_at, created_at, updated_at
		from public.rewatch_passes
		where library_entry_id = $1::uuid
			and scope = 'season'::public.rewatch_scope
			and status = 'active'::public.rewatch_status
			and season_number = $2
		order by started_at desc
		limit 1
	`, libraryEntryID, seasonNumber)
	pass, err := scanRewatchPass(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return library.RewatchPass{}, false, nil
	}
	if err != nil {
		return library.RewatchPass{}, false, err
	}
	return pass, true, nil
}

func (s *Store) CountSeasonRewatches(ctx context.Context, libraryEntryID string, seasonNumber int) (int, error) {
	row := s.pool.QueryRow(ctx, `
		select count(*)::int
		from public.rewatch_passes
		where library_entry_id = $1::uuid
			and scope = 'season'::public.rewatch_scope
			and status = 'completed'::public.rewatch_status
			and season_number = $2
	`, libraryEntryID, seasonNumber)
	var count int
	if err := row.Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) CountShowRewatches(ctx context.Context, libraryEntryID string) (int, error) {
	row := s.pool.QueryRow(ctx, `
		select count(*)::int
		from public.rewatch_passes
		where library_entry_id = $1::uuid
			and scope = 'season'::public.rewatch_scope
			and status = 'completed'::public.rewatch_status
	`, libraryEntryID)
	var count int
	if err := row.Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) FindRewatchEpisodeProgress(ctx context.Context, rewatchPassID string, seasonNumber int) ([]library.RewatchEpisodeProgress, error) {
	rows, err := s.pool.Query(ctx, `
		select id::text, rewatch_pass_id::text, season_number, episode_number,
			watched, watched_at, created_at, updated_at
		from public.rewatch_episode_progress
		where rewatch_pass_id = $1::uuid
			and season_number = $2
		order by episode_number asc
	`, rewatchPassID, seasonNumber)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	progress := []library.RewatchEpisodeProgress{}
	for rows.Next() {
		row, err := scanRewatchEpisodeProgress(rows)
		if err != nil {
			return nil, err
		}
		progress = append(progress, row)
	}
	return progress, rows.Err()
}

func (s *Store) FindRewatchEpisodeProgressEntry(ctx context.Context, rewatchPassID string, seasonNumber int, episodeNumber int) (library.RewatchEpisodeProgress, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, rewatch_pass_id::text, season_number, episode_number,
			watched, watched_at, created_at, updated_at
		from public.rewatch_episode_progress
		where rewatch_pass_id = $1::uuid
			and season_number = $2
			and episode_number = $3
		limit 1
	`, rewatchPassID, seasonNumber, episodeNumber)
	progress, err := scanRewatchEpisodeProgress(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return library.RewatchEpisodeProgress{}, false, nil
	}
	if err != nil {
		return library.RewatchEpisodeProgress{}, false, err
	}
	return progress, true, nil
}

func (s *Store) SaveRewatchEpisodeProgress(ctx context.Context, progress library.RewatchEpisodeProgress) (library.RewatchEpisodeProgress, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.rewatch_episode_progress (
			rewatch_pass_id, season_number, episode_number, watched, watched_at
		)
		values ($1::uuid, $2, $3, $4, $5)
		on conflict (rewatch_pass_id, season_number, episode_number)
		do update set
			watched = excluded.watched,
			watched_at = excluded.watched_at,
			updated_at = now()
		returning id::text, rewatch_pass_id::text, season_number, episode_number,
			watched, watched_at, created_at, updated_at
	`, progress.RewatchPassID, progress.SeasonNumber, progress.EpisodeNumber, progress.Watched, progress.WatchedAt)
	return scanRewatchEpisodeProgress(row)
}

func (s *Store) CreateLibraryActivity(ctx context.Context, activity library.LibraryActivity) error {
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
			actor_id, activity_type, media_id, library_entry_id, post_id, metadata,
			season_number, episode_number
		)
		values ($1::uuid, $2::public.activity_type, $3::uuid, $4::uuid, $5::uuid, $6::jsonb, $7, $8)
	`, activity.ActorID, activity.ActivityType, activity.MediaID, activity.LibraryEntryID, postID, activity.Metadata, activity.SeasonNumber, activity.EpisodeNumber); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) UpsertEpisodeRangeActivity(ctx context.Context, activity library.LibraryActivity, since time.Time, merge func(existingEpisodes []int) (body string, metadata string, firstEpisode int)) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	// Concurrent episode toggles for the same entry/season must not race the
	// find-or-create below, or they create duplicate posts / drop episodes.
	lockKey := activity.ActorID + ":" + activity.LibraryEntryID + ":" + activity.ActivityType + ":" + strconv.Itoa(*activity.SeasonNumber)
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended($1, 0))`, lockKey); err != nil {
		return "", err
	}
	row := tx.QueryRow(ctx, `
		select id::text, post_id::text, metadata::text, episode_number
		from public.activity_events
		where actor_id = $1::uuid
			and activity_type = $2::public.activity_type
			and media_id = $3::uuid
			and library_entry_id = $4::uuid
			and season_number = $5
			and created_at >= $6
			and post_id is not null
		order by created_at desc
		limit 1
	`, activity.ActorID, activity.ActivityType, activity.MediaID, activity.LibraryEntryID, activity.SeasonNumber, since)
	var activityID, postID, metadata string
	var episodeNumber pgtype.Int4
	err = row.Scan(&activityID, &postID, &metadata, &episodeNumber)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if errors.Is(err, pgx.ErrNoRows) {
		if err := tx.QueryRow(ctx, `
			insert into public.posts (user_id, media_id, body)
			values ($1::uuid, $2::uuid, $3)
			returning id::text
		`, activity.ActorID, activity.MediaID, activity.Body).Scan(&postID); err != nil {
			return "", err
		}
		if _, err := tx.Exec(ctx, `
			insert into public.activity_events (
				actor_id, activity_type, media_id, library_entry_id, post_id, metadata,
				season_number, episode_number
			)
			values ($1::uuid, $2::public.activity_type, $3::uuid, $4::uuid, $5::uuid, $6::jsonb, $7, $8)
		`, activity.ActorID, activity.ActivityType, activity.MediaID, activity.LibraryEntryID, postID, activity.Metadata, activity.SeasonNumber, activity.EpisodeNumber); err != nil {
			return "", err
		}
		return activity.Body, tx.Commit(ctx)
	}
	var fallback *int
	if episodeNumber.Valid {
		value := int(episodeNumber.Int32)
		fallback = &value
	}
	body, mergedMetadata, firstEpisode := merge(postgresEpisodeNumbersFromMetadata(metadata, fallback))
	if _, err := tx.Exec(ctx, `
		update public.posts
		set body = $2,
			updated_at = now()
		where id = $1::uuid
			and deleted_at is null
	`, postID, body); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `
		update public.activity_events
		set episode_number = $2,
			metadata = $3::jsonb
		where id = $1::uuid
	`, activityID, firstEpisode, mergedMetadata); err != nil {
		return "", err
	}
	return body, tx.Commit(ctx)
}

func postgresEpisodeNumbersFromMetadata(metadata string, fallback *int) []int {
	var parsed struct {
		EpisodeNumbers []int `json:"episodeNumbers"`
	}
	if strings.TrimSpace(metadata) != "" {
		if err := json.Unmarshal([]byte(metadata), &parsed); err == nil && len(parsed.EpisodeNumbers) > 0 {
			values := append([]int(nil), parsed.EpisodeNumbers...)
			sort.Ints(values)
			out := values[:0]
			last := 0
			for _, value := range values {
				if value <= 0 || (len(out) > 0 && value == last) {
					continue
				}
				out = append(out, value)
				last = value
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	if fallback == nil {
		return nil
	}
	return []int{*fallback}
}

func (s *Store) FindReviewUserByID(ctx context.Context, userID string) (reviews.User, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, username, avatar_url, role::text, is_active
		from public.users
		where id = $1::uuid
		limit 1
	`, userID)
	user, err := scanReviewUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return reviews.User{}, false, nil
	}
	if err != nil {
		return reviews.User{}, false, err
	}
	return user, true, nil
}

func (s *Store) FindReviewUserByUsername(ctx context.Context, username string) (reviews.User, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, username, avatar_url, role::text, is_active
		from public.users
		where lower(username) = lower($1)
		limit 1
	`, strings.TrimSpace(username))
	user, err := scanReviewUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return reviews.User{}, false, nil
	}
	if err != nil {
		return reviews.User{}, false, err
	}
	return user, true, nil
}

func (s *Store) FindReviewByID(ctx context.Context, reviewID string) (reviews.Review, bool, error) {
	row := s.pool.QueryRow(ctx, reviewSelectSQL()+`
		where r.id = $1::uuid
			and r.deleted_at is null
		limit 1
	`, reviewID)
	review, err := scanReview(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return reviews.Review{}, false, nil
	}
	if err != nil {
		return reviews.Review{}, false, err
	}
	return review, true, nil
}

func (s *Store) FindExistingReview(ctx context.Context, userID string, mediaID string, target reviews.ReviewTarget) (reviews.Review, bool, error) {
	row := s.pool.QueryRow(ctx, reviewSelectSQL()+`
		where r.user_id = $1::uuid
			and r.media_id = $2::uuid
			and r.target_type = $3
			and coalesce(r.season_number, 0) = $4
			and coalesce(r.episode_number, 0) = $5
			and r.deleted_at is null
		limit 1
	`, userID, mediaID, target.TargetType, intPointerValue(target.SeasonNumber), intPointerValue(target.EpisodeNumber))
	review, err := scanReview(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return reviews.Review{}, false, nil
	}
	if err != nil {
		return reviews.Review{}, false, err
	}
	return review, true, nil
}

func (s *Store) SaveReview(ctx context.Context, review reviews.Review) (reviews.Review, error) {
	var row pgx.Row
	if review.ID == "" {
		row = s.pool.QueryRow(ctx, `
			insert into public.reviews (
				user_id, media_id, target_type, season_number, episode_number, sentiment, body
			)
			values ($1::uuid, $2::uuid, $3, $4, $5, $6, $7)
			returning id::text, user_id::text, media_id::text, target_type,
				season_number, episode_number, sentiment, body, created_at, updated_at,
				coalesce(visibility::text, 'public') as visibility
		`, review.UserID, review.MediaID, review.TargetType, review.SeasonNumber, review.EpisodeNumber, review.Sentiment, review.Body)
	} else {
		row = s.pool.QueryRow(ctx, `
			update public.reviews
			set body = $1,
				sentiment = $2,
				updated_at = now()
			where id = $3::uuid
				and deleted_at is null
			returning id::text, user_id::text, media_id::text, target_type,
				season_number, episode_number, sentiment, body, created_at, updated_at,
				coalesce(visibility::text, 'public') as visibility
		`, review.Body, review.Sentiment, review.ID)
	}
	return scanReview(row)
}

func (s *Store) CreateReviewActivity(ctx context.Context, activity reviews.ReviewActivity) error {
	_, err := s.pool.Exec(ctx, `
		insert into public.activity_events (
			actor_id, activity_type, media_id, review_id, season_number, episode_number, metadata
		)
		values ($1::uuid, $2::public.activity_type, $3::uuid, $4::uuid, $5, $6, $7::jsonb)
	`, activity.ActorID, activity.ActivityType, activity.MediaID, activity.ReviewID, activity.SeasonNumber, activity.EpisodeNumber, activity.Metadata)
	return err
}

func (s *Store) ListReviewsByTarget(ctx context.Context, mediaID string, target reviews.ReviewTarget) ([]reviews.Review, error) {
	rows, err := s.pool.Query(ctx, reviewSelectSQL()+`
		where r.media_id = $1::uuid
			and r.target_type = $2
			and coalesce(r.season_number, 0) = $3
			and coalesce(r.episode_number, 0) = $4
			and r.deleted_at is null
	`, mediaID, target.TargetType, intPointerValue(target.SeasonNumber), intPointerValue(target.EpisodeNumber))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReviews(rows)
}

func (s *Store) ListReviewsByUser(ctx context.Context, userID string) ([]reviews.Review, error) {
	rows, err := s.pool.Query(ctx, reviewSelectSQL()+`
		where r.user_id = $1::uuid
			and r.deleted_at is null
		order by r.updated_at desc, r.created_at desc
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReviews(rows)
}

func (s *Store) SetReviewVote(ctx context.Context, userID string, reviewID string, vote string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	if _, err := tx.Exec(ctx, `
		delete from public.reactions
		where user_id = $1::uuid
			and review_id = $2::uuid
			and reaction_type::text in ('upvote', 'downvote')
	`, userID, reviewID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		insert into public.reactions (user_id, target_type, review_id, reaction_type)
		values ($1::uuid, 'review'::public.content_target_type, $2::uuid, $3::public.reaction_type)
	`, userID, reviewID, vote); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) ClearReviewVote(ctx context.Context, userID string, reviewID string) error {
	_, err := s.pool.Exec(ctx, `
		delete from public.reactions
		where user_id = $1::uuid
			and review_id = $2::uuid
			and reaction_type::text in ('upvote', 'downvote')
	`, userID, reviewID)
	return err
}

func (s *Store) ReviewVoteCounts(ctx context.Context, reviewID string) (int64, int64, error) {
	row := s.pool.QueryRow(ctx, `
		select
			count(*) filter (where reaction_type::text = 'upvote')::bigint as upvote_count,
			count(*) filter (where reaction_type::text = 'downvote')::bigint as downvote_count
		from public.reactions
		where review_id = $1::uuid
			and reaction_type::text in ('upvote', 'downvote')
	`, reviewID)
	var upvotes int64
	var downvotes int64
	if err := row.Scan(&upvotes, &downvotes); err != nil {
		return 0, 0, err
	}
	return upvotes, downvotes, nil
}

func (s *Store) ViewerVote(ctx context.Context, userID string, reviewID string) (*string, error) {
	row := s.pool.QueryRow(ctx, `
		select reaction_type::text
		from public.reactions
		where user_id = $1::uuid
			and review_id = $2::uuid
			and reaction_type::text in ('upvote', 'downvote')
		limit 1
	`, userID, reviewID)
	var vote string
	if err := row.Scan(&vote); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return &vote, nil
}

func (s *Store) CreateSession(ctx context.Context, session app.Session) error {
	_, err := s.pool.Exec(ctx, `
		insert into private.user_sessions (id, user_id, token_hash, expires_at, last_seen_at, created_at, ip_address, user_agent)
		values ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8)
	`, session.ID, session.UserID, session.TokenHash, session.ExpiresAt, session.LastSeenAt, session.CreatedAt, session.IPAddress, session.UserAgent)
	return err
}

func (s *Store) TouchSession(ctx context.Context, sessionHash string, now time.Time, expiresAt time.Time) error {
	// Throttled to one write per session per hour to keep reads cheap.
	_, err := s.pool.Exec(ctx, `
		update private.user_sessions
		set last_seen_at = $2,
			expires_at = $3
		where token_hash = $1
			and revoked_at is null
			and expires_at > $2
			and last_seen_at < $2 - interval '1 hour'
	`, sessionHash, now, expiresAt)
	return err
}

func (s *Store) RevokeSession(ctx context.Context, sessionHash string, now time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update private.user_sessions
		set revoked_at = $2
		where token_hash = $1
			and revoked_at is null
			and expires_at > $2
	`, sessionHash, now)
	return err
}

func (s *Store) RevokeSessionsForUser(ctx context.Context, userID string, now time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update private.user_sessions
		set revoked_at = $2
		where user_id = $1::uuid
			and revoked_at is null
			and expires_at > $2
	`, userID, now)
	return err
}

func (s *Store) SavePasswordResetToken(ctx context.Context, token app.PasswordResetToken) error {
	_, err := s.pool.Exec(ctx, `
		insert into private.password_reset_tokens (id, user_id, token_hash, expires_at, used_at, created_at)
		values ($1::uuid, $2::uuid, $3, $4, $5, $6)
	`, token.ID, token.UserID, token.TokenHash, token.ExpiresAt, token.UsedAt, token.CreatedAt)
	return err
}

func (s *Store) FindPasswordResetToken(ctx context.Context, tokenHash string) (app.PasswordResetToken, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, user_id::text, token_hash, expires_at, used_at, created_at
		from private.password_reset_tokens
		where token_hash = $1
		limit 1
	`, tokenHash)
	return scanPasswordResetToken(row)
}

func (s *Store) MarkPasswordResetTokenUsed(ctx context.Context, tokenHash string, usedAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update private.password_reset_tokens
		set used_at = coalesce(used_at, $2)
		where token_hash = $1
	`, tokenHash, usedAt)
	return err
}

func (s *Store) MarkUnusedPasswordResetTokensUsedForUser(ctx context.Context, userID string, usedAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update private.password_reset_tokens
		set used_at = coalesce(used_at, $2)
		where user_id = $1::uuid
			and used_at is null
	`, userID, usedAt)
	return err
}

func (s *Store) SaveEmailVerificationToken(ctx context.Context, token app.EmailVerificationToken) error {
	_, err := s.pool.Exec(ctx, `
		insert into private.email_verification_tokens (id, user_id, token_hash, expires_at, used_at, created_at)
		values ($1::uuid, $2::uuid, $3, $4, $5, $6)
	`, token.ID, token.UserID, token.TokenHash, token.ExpiresAt, token.UsedAt, token.CreatedAt)
	return err
}

func (s *Store) FindEmailVerificationToken(ctx context.Context, tokenHash string) (app.EmailVerificationToken, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, user_id::text, token_hash, expires_at, used_at, created_at
		from private.email_verification_tokens
		where token_hash = $1
		limit 1
	`, tokenHash)
	return scanEmailVerificationToken(row)
}

func (s *Store) MarkEmailVerificationTokenUsed(ctx context.Context, tokenHash string, usedAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update private.email_verification_tokens
		set used_at = coalesce(used_at, $2)
		where token_hash = $1
	`, tokenHash, usedAt)
	return err
}

func (s *Store) MarkUnusedEmailVerificationTokensUsedForUser(ctx context.Context, userID string, usedAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update private.email_verification_tokens
		set used_at = coalesce(used_at, $2)
		where user_id = $1::uuid
			and used_at is null
	`, userID, usedAt)
	return err
}

func (s *Store) SearchActiveUsers(ctx context.Context, query string, limit int) ([]app.User, error) {
	if limit <= 0 {
		limit = 12
	}
	rows, err := s.pool.Query(ctx, `
		select id::text, email, username, role::text, bio, avatar_url, banner_url,
			email_verified_at, is_active, account_status::text, created_at, profile_visibility::text
		from public.users
		where is_active = true
			and lower(username) like lower($1)
		order by lower(username) asc
		limit $2
	`, "%"+strings.TrimSpace(query)+"%", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanUsers(rows)
}

func (s *Store) ListFollowingUsers(ctx context.Context, userID string, limit int) ([]app.User, error) {
	if limit <= 0 {
		limit = 12
	}
	rows, err := s.pool.Query(ctx, `
		select u.id::text, u.email, u.username, u.role::text, u.bio, u.avatar_url, u.banner_url,
			u.email_verified_at, u.is_active, u.account_status::text, u.created_at, u.profile_visibility::text
		from public.users u
		join public.follows f on f.followee_id = u.id
		where f.follower_id = $1::uuid
			and u.is_active = true
		order by f.created_at desc
		limit $2
	`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanUsers(rows)
}

func (s *Store) ListFollowerUsers(ctx context.Context, userID string, limit int) ([]app.User, error) {
	if limit <= 0 {
		limit = 12
	}
	rows, err := s.pool.Query(ctx, `
		select u.id::text, u.email, u.username, u.role::text, u.bio, u.avatar_url, u.banner_url,
			u.email_verified_at, u.is_active, u.account_status::text, u.created_at, u.profile_visibility::text
		from public.users u
		join public.follows f on f.follower_id = u.id
		where f.followee_id = $1::uuid
			and u.is_active = true
		order by f.created_at desc
		limit $2
	`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanUsers(rows)
}

func (s *Store) CountFollowers(ctx context.Context, userID string) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `
		select count(u.id)
		from public.users u
		join public.follows f on f.follower_id = u.id
		where f.followee_id = $1::uuid
			and u.is_active = true
	`, userID).Scan(&count)
	return count, err
}

func (s *Store) CountFollowing(ctx context.Context, userID string) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `
		select count(u.id)
		from public.users u
		join public.follows f on f.followee_id = u.id
		where f.follower_id = $1::uuid
			and u.is_active = true
	`, userID).Scan(&count)
	return count, err
}

func (s *Store) IsFollowing(ctx context.Context, followerID string, followeeID string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `
		select exists (
			select 1
			from public.follows
			where follower_id = $1::uuid
				and followee_id = $2::uuid
		)
	`, followerID, followeeID).Scan(&exists)
	return exists, err
}

func (s *Store) SaveFollow(ctx context.Context, followerID string, followeeID string) error {
	_, err := s.pool.Exec(ctx, `
		insert into public.follows (follower_id, followee_id)
		values ($1::uuid, $2::uuid)
		on conflict (follower_id, followee_id) do nothing
	`, followerID, followeeID)
	return err
}

func (s *Store) DeleteFollow(ctx context.Context, followerID string, followeeID string) error {
	_, err := s.pool.Exec(ctx, `
		delete from public.follows
		where follower_id = $1::uuid
			and followee_id = $2::uuid
	`, followerID, followeeID)
	return err
}

func (s *Store) ProfileStats(ctx context.Context, userID string) (httpapi.ProfileStatsResponse, error) {
	var stats httpapi.ProfileStatsResponse
	var mean pgtype.Float8
	if err := s.pool.QueryRow(ctx, `
		select
			coalesce(sum(case when m.media_type = 'tv' then 1 else 0 end), 0)::bigint as total_shows,
			coalesce(sum(case when m.media_type = 'movie' then 1 else 0 end), 0)::bigint as total_movies,
			coalesce(sum(case when le.status = 'watching' then 1 else 0 end), 0)::bigint as watching_count,
			coalesce(sum(case when le.status = 'completed' then 1 else 0 end), 0)::bigint as completed_count,
			coalesce(sum(case when le.status = 'planning' then 1 else 0 end), 0)::bigint as planning_count,
			coalesce(sum(case when le.status = 'paused' then 1 else 0 end), 0)::bigint as paused_count,
			coalesce(sum(case when le.status = 'dropped' then 1 else 0 end), 0)::bigint as dropped_count,
			avg(le.score)::float8 as mean_score
		from public.library_entries le
		join public.media m on m.id = le.media_id
		where le.user_id = $1::uuid
	`, userID).Scan(
		&stats.TotalShows,
		&stats.TotalMovies,
		&stats.WatchingCount,
		&stats.CompletedCount,
		&stats.PlanningCount,
		&stats.PausedCount,
		&stats.DroppedCount,
		&mean,
	); err != nil {
		return httpapi.ProfileStatsResponse{}, err
	}
	if mean.Valid {
		stats.MeanScore = &mean.Float64
	}
	var tvMinutes int64
	if err := s.pool.QueryRow(ctx, `
		select coalesce(sum(coalesce(m.runtime_minutes, 0)), 0)::bigint
		from public.episode_progress ep
		join public.library_entries le on le.id = ep.library_entry_id
		join public.media m on m.id = le.media_id
		where le.user_id = $1::uuid
			and ep.watched = true
			and m.media_type = 'tv'
	`, userID).Scan(&tvMinutes); err != nil {
		return httpapi.ProfileStatsResponse{}, err
	}
	var movieMinutes int64
	if err := s.pool.QueryRow(ctx, `
		select coalesce(sum(coalesce(m.runtime_minutes, 0)), 0)::bigint
		from public.library_entries le
		join public.media m on m.id = le.media_id
		where le.user_id = $1::uuid
			and m.media_type = 'movie'
			and le.status = 'completed'
	`, userID).Scan(&movieMinutes); err != nil {
		return httpapi.ProfileStatsResponse{}, err
	}
	stats.DaysWatched = float64(tvMinutes+movieMinutes) / 1440.0
	if err := s.pool.QueryRow(ctx, `
		select count(*)
		from public.episode_progress ep
		join public.library_entries le on le.id = ep.library_entry_id
		where le.user_id = $1::uuid
			and ep.watched = true
	`, userID).Scan(&stats.EpisodesWatched); err != nil {
		return httpapi.ProfileStatsResponse{}, err
	}
	if err := s.pool.QueryRow(ctx, `
		select count(*)
		from public.reviews
		where user_id = $1::uuid
			and deleted_at is null
			and char_length(btrim(body)) > 0
	`, userID).Scan(&stats.ReviewsWritten); err != nil {
		return httpapi.ProfileStatsResponse{}, err
	}
	return stats, nil
}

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

func (s *Store) FindActor(ctx context.Context, userID string) (feed.Actor, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, username, avatar_url, role::text, is_active
		from public.users
		where id = $1::uuid
		limit 1
	`, userID)
	actor, err := scanFeedActor(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return feed.Actor{}, false, nil
	}
	if err != nil {
		return feed.Actor{}, false, err
	}
	return actor, true, nil
}

func (s *Store) PersistPost(ctx context.Context, post feed.Post) (feed.Post, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.posts (id, user_id, media_id, body, created_at)
		values ($1::uuid, $2::uuid, $3::uuid, $4, coalesce($5::timestamptz, now()))
		returning id::text, user_id::text, media_id::text, body, created_at
	`, post.ID, post.UserID, post.MediaID, post.Body, nullableTime(post.CreatedAt))
	return scanPost(row)
}

func (s *Store) ListFeed(ctx context.Context, viewerID *string, following bool, types feed.FeedTypeSet, limit int, offset int) ([]feed.FeedItem, error) {
	rows, err := s.pool.Query(ctx, `
		select
			f.feed_item_id::text, f.feed_item_type, f.actor_id::text,
			u.username as actor_username, u.avatar_url as actor_avatar, u.role::text as actor_role,
			m.media_type::text as m_type, m.tmdb_id as m_tmdb, m.title as m_title, m.poster_path as m_poster,
			m.media_variant::text as m_variant,
			f.body,
			coalesce(f.activity_type, generated_post_activity.activity_type)::text as activity_type,
			ae.review_id::text as review_id,
			case
				when f.activity_type::text = 'review_published'
					and f.metadata ->> 'scope' in ('season', 'episode')
				then nullif(f.metadata ->> 'seasonNumber', '')::integer
				else f.season_number
			end as season_number,
			case
				when f.activity_type::text = 'review_published'
					and f.metadata ->> 'scope' = 'episode'
				then nullif(f.metadata ->> 'episodeNumber', '')::integer
				else f.episode_number
			end as episode_number,
			f.created_at,
			(select count(*) from public.reactions r where r.post_id = f.post_id and r.reaction_type = 'like')::bigint as like_count,
			(
				select count(*)
				from public.comments c
				join public.users ca on ca.id = c.author_id
				where c.post_id = f.post_id
					and c.deleted_at is null
					and ca.is_active = true
			)::bigint as comment_count,
			exists (
				select 1
				from public.reactions vr
				where vr.post_id = f.post_id
					and vr.user_id = $1::uuid
					and vr.reaction_type = 'like'
			) as liked_by_viewer
		from public.feed_items_v f
		join public.users u on u.id = f.actor_id
		left join public.media m on m.id = f.media_id
		left join public.activity_events ae on ae.id = f.activity_event_id
		left join lateral (
			select pae.activity_type
			from public.activity_events pae
			where pae.post_id = f.post_id
				and f.feed_item_type = 'post'
				and pae.activity_type <> 'post_created'::public.activity_type
			order by pae.created_at desc
			limit 1
		) generated_post_activity on true
		left join public.reviews rv on rv.id = ae.review_id
		where (f.feed_item_type = 'post' or f.post_id is null)
			and u.is_active = true
			and (
				f.activity_type::text is distinct from 'review_published'
				or (rv.id is not null and rv.deleted_at is null)
			)
			and (
				$2::boolean = false
				or f.actor_id = $1::uuid
				or f.actor_id in (select followee_id from public.follows where follower_id = $1::uuid)
			)
			and (
				($3::boolean and f.feed_item_type = 'post' and generated_post_activity.activity_type is null)
				or ($4::boolean and coalesce(f.activity_type, generated_post_activity.activity_type)::text = 'review_published')
				or (
					$5::boolean
					and coalesce(f.activity_type, generated_post_activity.activity_type)::text is distinct from 'review_published'
					and not (f.feed_item_type = 'post' and generated_post_activity.activity_type is null)
				)
			)
		order by f.created_at desc
		limit $6 offset $7
	`, viewerID, following, types.Post, types.Review, types.Status, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []feed.FeedItem{}
	for rows.Next() {
		item, err := scanFeedItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) GetPost(ctx context.Context, viewerID *string, postID string) (feed.FeedItem, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select
			p.id::text as feed_item_id, 'post' as feed_item_type, p.user_id::text as actor_id,
			u.username as actor_username, u.avatar_url as actor_avatar, u.role::text as actor_role,
			m.media_type::text as m_type, m.tmdb_id as m_tmdb, m.title as m_title, m.poster_path as m_poster,
			m.media_variant::text as m_variant,
			p.body, generated_post_activity.activity_type::text as activity_type,
			null::text as review_id, null::integer as season_number, null::integer as episode_number,
			p.created_at,
			(select count(*) from public.reactions r where r.post_id = p.id and r.reaction_type = 'like')::bigint as like_count,
			(
				select count(*)
				from public.comments c
				join public.users ca on ca.id = c.author_id
				where c.post_id = p.id
					and c.deleted_at is null
					and ca.is_active = true
			)::bigint as comment_count,
			exists (
				select 1
				from public.reactions vr
				where vr.post_id = p.id
					and vr.user_id = $1::uuid
					and vr.reaction_type = 'like'
			) as liked_by_viewer
		from public.posts p
		join public.users u on u.id = p.user_id
		left join public.media m on m.id = p.media_id
		left join lateral (
			select ae.activity_type
			from public.activity_events ae
			where ae.post_id = p.id
				and ae.activity_type <> 'post_created'::public.activity_type
			order by ae.created_at desc
			limit 1
		) generated_post_activity on true
		where p.id = $2::uuid
			and p.deleted_at is null
			and u.is_active = true
	`, viewerID, postID)
	item, err := scanFeedItem(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return feed.FeedItem{}, false, nil
	}
	if err != nil {
		return feed.FeedItem{}, false, err
	}
	return item, true, nil
}

func (s *Store) FindPostTarget(ctx context.Context, postID string) (feed.PostTarget, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select p.id::text, p.user_id::text, p.body
		from public.posts p
		join public.users u on u.id = p.user_id
		where p.id = $1::uuid
			and p.deleted_at is null
			and u.is_active = true
	`, postID)
	var target feed.PostTarget
	if err := row.Scan(&target.ID, &target.AuthorID, &target.Body); errors.Is(err, pgx.ErrNoRows) {
		return feed.PostTarget{}, false, nil
	} else if err != nil {
		return feed.PostTarget{}, false, err
	}
	return target, true, nil
}

func (s *Store) LikePost(ctx context.Context, userID string, postID string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		insert into public.reactions (user_id, target_type, post_id, reaction_type)
		values ($1::uuid, 'post'::public.content_target_type, $2::uuid, 'like'::public.reaction_type)
		on conflict do nothing
	`, userID, postID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) UnlikePost(ctx context.Context, userID string, postID string) error {
	_, err := s.pool.Exec(ctx, `
		delete from public.reactions
		where user_id = $1::uuid
			and post_id = $2::uuid
			and reaction_type = 'like'::public.reaction_type
	`, userID, postID)
	return err
}

func (s *Store) CountPostComments(ctx context.Context, postID string) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `
		select count(*)::bigint
		from public.comments c
		join public.users a on a.id = c.author_id
		where c.post_id = $1::uuid
			and c.deleted_at is null
			and a.is_active = true
	`, postID).Scan(&count)
	return count, err
}

func (s *Store) ListPostComments(ctx context.Context, postID string, limit int, offset int, recent bool) ([]feed.Comment, error) {
	direction := "asc"
	if recent {
		direction = "desc"
	}
	rows, err := s.pool.Query(ctx, `
		select
			c.id::text, c.parent_comment_id::text, c.body, c.created_at,
			a.id::text as author_id, a.username as author_username, a.avatar_url as author_avatar, a.role::text as author_role,
			r.id::text as reply_to_id, r.username as reply_to_username, r.avatar_url as reply_to_avatar, r.role::text as reply_to_role
		from public.comments c
		join public.users a on a.id = c.author_id
		left join public.users r on r.id = c.reply_to_user_id
		where c.post_id = $1::uuid
			and c.deleted_at is null
			and a.is_active = true
		order by c.created_at `+direction+`, c.id `+direction+`
		limit $2 offset $3
	`, postID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	comments := []feed.Comment{}
	for rows.Next() {
		comment, err := scanFeedComment(rows)
		if err != nil {
			return nil, err
		}
		comments = append(comments, comment)
	}
	return comments, rows.Err()
}

func (s *Store) FindCommentReplyTarget(ctx context.Context, postID string, commentID string) (feed.Actor, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select u.id::text, u.username, u.avatar_url, u.role::text, u.is_active
		from public.comments c
		join public.users u on u.id = c.author_id
		where c.id = $1::uuid
			and c.post_id = $2::uuid
			and c.deleted_at is null
			and u.is_active = true
	`, commentID, postID)
	actor, err := scanFeedActor(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return feed.Actor{}, false, nil
	}
	if err != nil {
		return feed.Actor{}, false, err
	}
	return actor, true, nil
}

func (s *Store) PersistComment(ctx context.Context, comment feed.Comment) (feed.Comment, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.comments (
			id, author_id, target_type, post_id, parent_comment_id, reply_to_user_id, body, created_at
		)
		values ($1::uuid, $2::uuid, 'post'::public.content_target_type, $3::uuid, $4::uuid, $5::uuid, $6, coalesce($7::timestamptz, now()))
		returning id::text, post_id::text, parent_comment_id::text, reply_to_user_id::text, body, created_at
	`, comment.ID, comment.Author.ID, comment.PostID, comment.ParentCommentID, comment.ReplyToUserID, comment.Body, nullableTime(comment.CreatedAt))
	saved := comment
	var createdAt pgtype.Timestamptz
	if err := row.Scan(&saved.ID, &saved.PostID, &saved.ParentCommentID, &saved.ReplyToUserID, &saved.Body, &createdAt); err != nil {
		return feed.Comment{}, err
	}
	if createdAt.Valid {
		saved.CreatedAt = createdAt.Time
	}
	return saved, nil
}

func (s *Store) CreateNotification(ctx context.Context, notification feed.Notification) error {
	if notification.RecipientID == "" || notification.RecipientID == notification.ActorID {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		insert into public.notifications (
			recipient_id, actor_id, notification_type, post_id, comment_id, preview
		)
		values ($1::uuid, $2::uuid, $3::public.notification_type, $4::uuid, $5::uuid, $6)
	`, notification.RecipientID, notification.ActorID, notification.NotificationType, notification.PostID, notification.CommentID, notification.Preview)
	return err
}

func (s *Store) FindPostModerationTarget(ctx context.Context, postID string) (moderation.Target, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select u.id::text, u.email, u.username,
			exists (
				select 1
				from public.activity_events ae
				where ae.post_id = p.id
					and ae.activity_type <> 'post_created'::public.activity_type
			) as generated
		from public.posts p
		join public.users u on u.id = p.user_id
		where p.id = $1::uuid
			and p.deleted_at is null
	`, postID)
	var target moderation.Target
	if err := row.Scan(&target.UserID, &target.Email, &target.Username, &target.Generated); errors.Is(err, pgx.ErrNoRows) {
		return moderation.Target{}, false, nil
	} else if err != nil {
		return moderation.Target{}, false, err
	}
	target.ID = postID
	return target, true, nil
}

func (s *Store) FindReviewModerationTarget(ctx context.Context, reviewID string) (moderation.Target, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select u.id::text, u.email, u.username
		from public.reviews r
		join public.users u on u.id = r.user_id
		where r.id = $1::uuid
			and r.deleted_at is null
	`, reviewID)
	var target moderation.Target
	if err := row.Scan(&target.UserID, &target.Email, &target.Username); errors.Is(err, pgx.ErrNoRows) {
		return moderation.Target{}, false, nil
	} else if err != nil {
		return moderation.Target{}, false, err
	}
	target.ID = reviewID
	return target, true, nil
}

func (s *Store) DeletePost(ctx context.Context, actorID string, postID string, reason *string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		update public.posts
		set deleted_at = now(),
			deleted_by = $1::uuid,
			deletion_reason = $2,
			updated_at = now()
		where id = $3::uuid
			and deleted_at is null
	`, actorID, reason, postID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) DeleteReview(ctx context.Context, actorID string, reviewID string, reason *string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		update public.reviews
		set deleted_at = now(),
			deleted_by = $1::uuid,
			deletion_reason = $2,
			updated_at = now()
		where id = $3::uuid
			and deleted_at is null
	`, actorID, reason, reviewID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) CreateDeletionNotification(ctx context.Context, notification moderation.Notification) error {
	_, err := s.pool.Exec(ctx, `
		insert into public.notifications (
			recipient_id, actor_id, notification_type, post_id, review_id, preview
		)
		values ($1::uuid, null, $2::public.notification_type, $3::uuid, $4::uuid, $5)
	`, notification.RecipientID, notification.NotificationType, notification.PostID, notification.ReviewID, nullableString(notification.Preview))
	return err
}

func (s *Store) CreateModerationWarning(ctx context.Context, warning moderation.Warning) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	if _, err := tx.Exec(ctx, `
		insert into private.moderation_warnings (
			user_id, issued_by, source_type, source_post_id, source_review_id, reason
		)
		values ($1::uuid, $2::uuid, $3, $4::uuid, $5::uuid, $6)
	`, warning.UserID, warning.IssuedBy, warning.SourceType, warning.SourcePostID, warning.SourceReviewID, warning.Reason); err != nil {
		return 0, err
	}
	var count int
	if err := tx.QueryRow(ctx, `
		select count(*)::int
		from private.moderation_warnings
		where user_id = $1::uuid
	`, warning.UserID).Scan(&count); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) SuspendUserForModeration(ctx context.Context, restriction moderation.Restriction) error {
	_, err := s.pool.Exec(ctx, `
		update public.users
		set account_status = 'suspended'::public.account_status,
			suspended_until = $3,
			moderation_reason = $4,
			restriction_started_at = now(),
			restriction_actioned_by = $2::uuid,
			ban_delete_after = null,
			updated_at = now()
		where id = $1::uuid
	`, restriction.UserID, restriction.ActorID, restriction.Until, restriction.Reason)
	return err
}

func (s *Store) BanUserForModeration(ctx context.Context, restriction moderation.Restriction) error {
	_, err := s.pool.Exec(ctx, `
		update public.users
		set account_status = 'banned'::public.account_status,
			suspended_until = null,
			moderation_reason = $4,
			restriction_started_at = now(),
			restriction_actioned_by = $2::uuid,
			ban_delete_after = $3,
			updated_at = now()
		where id = $1::uuid
	`, restriction.UserID, restriction.ActorID, restriction.Until, restriction.Reason)
	return err
}

func (s *Store) RevokeUserSessions(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `
		update private.user_sessions
		set revoked_at = now()
		where user_id = $1::uuid
			and revoked_at is null
			and expires_at > now()
	`, userID)
	return err
}

func (s *Store) AdminStats(ctx context.Context, window admin.StatsWindow) (admin.StatsData, error) {
	counts, err := s.adminMetricCounts(ctx, window)
	if err != nil {
		return admin.StatsData{}, err
	}
	moderation, err := s.adminModerationSummary(ctx, window)
	if err != nil {
		return admin.StatsData{}, err
	}
	mostReviewedShows, err := s.adminTopReviewed(ctx, "tv", window)
	if err != nil {
		return admin.StatsData{}, err
	}
	mostReviewedMovies, err := s.adminTopReviewed(ctx, "movie", window)
	if err != nil {
		return admin.StatsData{}, err
	}
	mostFavoritedShows, err := s.adminTopFavorited(ctx, "tv", window)
	if err != nil {
		return admin.StatsData{}, err
	}
	mostFavoritedMovies, err := s.adminTopFavorited(ctx, "movie", window)
	if err != nil {
		return admin.StatsData{}, err
	}
	mostPostedMedia, err := s.adminTopPostedMedia(ctx, window)
	if err != nil {
		return admin.StatsData{}, err
	}
	mostActiveUsers, err := s.adminTopActiveUsers(ctx, window)
	if err != nil {
		return admin.StatsData{}, err
	}
	highestReportTargets, err := s.adminHighestReportTargets(ctx, window)
	if err != nil {
		return admin.StatsData{}, err
	}
	return admin.StatsData{
		Counts:               counts,
		MostReviewedShows:    mostReviewedShows,
		MostReviewedMovies:   mostReviewedMovies,
		MostFavoritedShows:   mostFavoritedShows,
		MostFavoritedMovies:  mostFavoritedMovies,
		MostPostedMedia:      mostPostedMedia,
		MostActiveUsers:      mostActiveUsers,
		HighestReportTargets: highestReportTargets,
		Moderation:           moderation,
	}, nil
}

func (s *Store) adminMetricCounts(ctx context.Context, window admin.StatsWindow) (admin.MetricCounts, error) {
	counts := admin.MetricCounts{}
	var err error
	if counts.Users, err = s.adminStatsCount(ctx, "public.users", "created_at", window, ""); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.ActiveUsers, err = s.adminStatsCount(ctx, "public.users", "created_at", window, "account_status = 'active'::public.account_status and is_active = true"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.SuspendedUsers, err = s.adminStatsCount(ctx, "public.users", "created_at", window, "account_status = 'suspended'::public.account_status"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.BannedUsers, err = s.adminStatsCount(ctx, "public.users", "created_at", window, "account_status = 'banned'::public.account_status"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.VerifiedUsers, err = s.adminStatsCount(ctx, "public.users", "created_at", window, "email_verified_at is not null"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.Posts, err = s.adminStatsCount(ctx, "public.posts", "created_at", window, "deleted_at is null"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.Reviews, err = s.adminStatsCount(ctx, "public.reviews", "created_at", window, "deleted_at is null"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.Comments, err = s.adminStatsCount(ctx, "public.comments", "created_at", window, "deleted_at is null"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.Reports, err = s.adminStatsCount(ctx, "private.reports", "created_at", window, ""); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.LibraryEntries, err = s.adminStatsCount(ctx, "public.library_entries", "created_at", window, ""); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.Favorites, err = s.adminStatsCount(ctx, "public.library_entries", "favorited_at", window, "favorited_at is not null"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.Collections, err = s.adminStatsCount(ctx, "public.collections", "created_at", window, ""); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.ActiveSessions, err = s.adminStatsCount(ctx, "private.user_sessions", "created_at", window, "revoked_at is null and expires_at > now()"); err != nil {
		return admin.MetricCounts{}, err
	}
	if counts.Announcements, err = s.adminStatsCount(ctx, "public.announcements", "created_at", window, ""); err != nil {
		return admin.MetricCounts{}, err
	}
	return counts, nil
}

func (s *Store) adminModerationSummary(ctx context.Context, window admin.StatsWindow) (admin.ModerationSummary, error) {
	summary := admin.ModerationSummary{}
	var err error
	if summary.OpenReports, err = s.adminStatsCount(ctx, "private.reports", "created_at", window, "status = 'open'"); err != nil {
		return admin.ModerationSummary{}, err
	}
	if summary.ActionedReports, err = s.adminStatsCount(ctx, "private.reports", "created_at", window, "status = 'actioned'"); err != nil {
		return admin.ModerationSummary{}, err
	}
	if summary.DismissedReports, err = s.adminStatsCount(ctx, "private.reports", "created_at", window, "status = 'dismissed'"); err != nil {
		return admin.ModerationSummary{}, err
	}
	if summary.Warnings, err = s.adminStatsCount(ctx, "private.moderation_warnings", "created_at", window, ""); err != nil {
		return admin.ModerationSummary{}, err
	}
	if summary.Suspensions, err = s.adminStatsCount(ctx, "private.admin_audit_log", "created_at", window, "action_type = 'suspend_user'"); err != nil {
		return admin.ModerationSummary{}, err
	}
	if summary.Bans, err = s.adminStatsCount(ctx, "private.admin_audit_log", "created_at", window, "action_type = 'ban_user'"); err != nil {
		return admin.ModerationSummary{}, err
	}
	if summary.Unbans, err = s.adminStatsCount(ctx, "private.admin_audit_log", "created_at", window, "action_type = 'clear_restriction'"); err != nil {
		return admin.ModerationSummary{}, err
	}
	if summary.BannedAccountsPastAppeal, err = s.adminStatsCount(ctx, "public.users", "ban_delete_after", admin.StatsWindow{Period: "lifetime"}, "account_status = 'banned'::public.account_status and ban_delete_after <= now()"); err != nil {
		return admin.ModerationSummary{}, err
	}
	return summary, nil
}

func (s *Store) adminStatsCount(ctx context.Context, table string, column string, window admin.StatsWindow, extraWhere string) (int64, error) {
	where := "where 1 = 1" + adminStatsWindowClause(column, window)
	if strings.TrimSpace(extraWhere) != "" {
		where += " and " + extraWhere
	}
	var count int64
	err := s.pool.QueryRow(ctx, "select count(*) from "+table+" "+where).Scan(&count)
	return count, err
}

func (s *Store) adminTopReviewed(ctx context.Context, mediaType string, window admin.StatsWindow) ([]admin.TopMedia, error) {
	rows, err := s.pool.Query(ctx, `
		select m.media_type::text as media_type, m.tmdb_id, m.title, m.poster_path, count(*)::bigint as count
		from public.reviews r
		join public.media m on m.id = r.media_id
		where r.deleted_at is null
			and m.media_type::text = $1
			`+adminStatsWindowClause("r.created_at", window)+`
		group by m.media_type, m.tmdb_id, m.title, m.poster_path
		order by count(*) desc, m.title asc
		limit 10
	`, mediaType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAdminTopMediaRows(rows)
}

func (s *Store) adminTopFavorited(ctx context.Context, mediaType string, window admin.StatsWindow) ([]admin.TopMedia, error) {
	rows, err := s.pool.Query(ctx, `
		select m.media_type::text as media_type, m.tmdb_id, m.title, m.poster_path, count(*)::bigint as count
		from public.library_entries le
		join public.media m on m.id = le.media_id
		where le.is_favorite = true
			and le.favorited_at is not null
			and m.media_type::text = $1
			`+adminStatsWindowClause("le.favorited_at", window)+`
		group by m.media_type, m.tmdb_id, m.title, m.poster_path
		order by count(*) desc, m.title asc
		limit 10
	`, mediaType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAdminTopMediaRows(rows)
}

func (s *Store) adminTopPostedMedia(ctx context.Context, window admin.StatsWindow) ([]admin.TopMedia, error) {
	rows, err := s.pool.Query(ctx, `
		select m.media_type::text as media_type, m.tmdb_id, m.title, m.poster_path, count(*)::bigint as count
		from public.posts p
		join public.media m on m.id = p.media_id
		where p.deleted_at is null
			`+adminStatsWindowClause("p.created_at", window)+`
		group by m.media_type, m.tmdb_id, m.title, m.poster_path
		order by count(*) desc, m.title asc
		limit 10
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAdminTopMediaRows(rows)
}

func (s *Store) adminTopActiveUsers(ctx context.Context, window admin.StatsWindow) ([]admin.TopUser, error) {
	rows, err := s.pool.Query(ctx, `
		select u.id::text, u.username, u.role::text as role, u.avatar_url, count(*)::bigint as count
		from (
			select user_id, created_at from public.posts where deleted_at is null
			union all
			select user_id, created_at from public.reviews where deleted_at is null
			union all
			select author_id as user_id, created_at from public.comments where deleted_at is null
		) activity
		join public.users u on u.id = activity.user_id
		where u.is_active = true
			`+adminStatsWindowClause("activity.created_at", window)+`
		group by u.id, u.username, u.role, u.avatar_url
		order by count(*) desc, u.username asc
		limit 10
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []admin.TopUser{}
	for rows.Next() {
		user, err := scanAdminTopUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

func (s *Store) adminHighestReportTargets(ctx context.Context, window admin.StatsWindow) ([]admin.TopReportTarget, error) {
	rows, err := s.pool.Query(ctx, `
		select r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id)::text as target_id,
			count(*)::bigint as report_count, max(left(r.reason, 160)) as preview
		from private.reports r
		where 1 = 1
			`+adminStatsWindowClause("r.created_at", window)+`
		group by r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id)
		order by count(*) desc, max(r.created_at) desc
		limit 10
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	targets := []admin.TopReportTarget{}
	for rows.Next() {
		target, err := scanAdminTopReportTarget(rows)
		if err != nil {
			return nil, err
		}
		targets = append(targets, target)
	}
	return targets, rows.Err()
}

func (s *Store) LookupAdminUser(ctx context.Context, identifier string) (*admin.UserDetail, error) {
	row := s.pool.QueryRow(ctx, `
		select
			u.id::text, u.username, u.email, u.role::text as role, u.account_status::text as account_status,
			u.email_verified_at is not null as email_verified,
			u.created_at, u.suspended_until, u.ban_delete_after, u.moderation_reason,
			(select count(*)::bigint from private.moderation_warnings w where w.user_id = u.id) as warning_count,
			(select count(*)::bigint from private.user_sessions s where s.user_id = u.id and s.revoked_at is null and s.expires_at > now()) as active_session_count
		from public.users u
		where lower(u.email) = lower($1)
			or lower(u.username) = lower($1)
		limit 1
	`, identifier)
	user, err := scanAdminUserDetail(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (s *Store) FindAdminTargetUser(ctx context.Context, userID string) (admin.TargetUser, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, email, username, role::text as role, account_status::text as account_status
		from public.users
		where id = $1::uuid
	`, userID)
	user, err := scanAdminTargetUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return admin.TargetUser{}, false, nil
	}
	if err != nil {
		return admin.TargetUser{}, false, err
	}
	return user, true, nil
}

func (s *Store) CreateAdminModerationWarning(ctx context.Context, warning admin.ModerationWarning) error {
	_, err := s.pool.Exec(ctx, `
		insert into private.moderation_warnings (
			user_id, issued_by, source_type, reason
		)
		values ($1::uuid, $2::uuid, $3, $4)
	`, warning.UserID, warning.ActorID, warning.SourceType, warning.Reason)
	return err
}

func (s *Store) CreateAdminAccountNotification(ctx context.Context, recipientID string, notificationType string, preview string) error {
	_, err := s.pool.Exec(ctx, `
		insert into public.notifications (
			recipient_id, actor_id, notification_type, preview
		)
		values ($1::uuid, null, $2::public.notification_type, $3)
	`, recipientID, notificationType, preview)
	return err
}

func (s *Store) SuspendAdminUser(ctx context.Context, restriction admin.UserRestriction) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		update public.users
		set account_status = 'suspended'::public.account_status,
			suspended_until = $3,
			moderation_reason = $4,
			restriction_started_at = now(),
			restriction_actioned_by = $2::uuid,
			ban_delete_after = null,
			updated_at = now()
		where id = $1::uuid
	`, restriction.UserID, restriction.ActorID, restriction.Until, restriction.Reason)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) BanAdminUser(ctx context.Context, restriction admin.UserRestriction) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		update public.users
		set account_status = 'banned'::public.account_status,
			suspended_until = null,
			moderation_reason = $4,
			restriction_started_at = now(),
			restriction_actioned_by = $2::uuid,
			ban_delete_after = $3,
			updated_at = now()
		where id = $1::uuid
	`, restriction.UserID, restriction.ActorID, restriction.Until, restriction.Reason)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) ClearAdminUserRestriction(ctx context.Context, userID string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		update public.users
		set account_status = 'active'::public.account_status,
			suspended_until = null,
			moderation_reason = null,
			restriction_started_at = null,
			restriction_actioned_by = null,
			ban_delete_after = null,
			updated_at = now()
		where id = $1::uuid
	`, userID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) AnonymizeAdminUser(ctx context.Context, userID string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		update public.users
		set username = concat('deleted_', left(replace(id::text, '-', ''), 12)),
			email = concat('deleted-', id::text, '@quacktrack.local'),
			bio = '',
			avatar_url = null,
			banner_url = null,
			is_active = false,
			updated_at = now()
		where id = $1::uuid
	`, userID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) ChangeAdminUserRole(ctx context.Context, userID string, role string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		update public.users
		set role = $2::public.user_role,
			updated_at = now()
		where id = $1::uuid
	`, userID, role)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) RevokeAdminUserSessions(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `
		update private.user_sessions
		set revoked_at = now()
		where user_id = $1::uuid
			and revoked_at is null
			and expires_at > now()
	`, userID)
	return err
}

func (s *Store) ResolveReportedUser(ctx context.Context, targetType string, targetID string) (string, bool, error) {
	sql := ""
	switch targetType {
	case "user":
		sql = `select id::text from public.users where id = $1::uuid`
	case "post":
		sql = `select user_id::text from public.posts where id = $1::uuid`
	case "review":
		sql = `select user_id::text from public.reviews where id = $1::uuid`
	case "comment":
		sql = `select author_id::text from public.comments where id = $1::uuid`
	default:
		return "", false, admin.NewHTTPError(400, "Unsupported target type")
	}
	var userID string
	if err := s.pool.QueryRow(ctx, sql, targetID).Scan(&userID); errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	} else if err != nil {
		return "", false, err
	}
	return userID, true, nil
}

func (s *Store) DeleteAdminTargetContent(ctx context.Context, actorID string, targetType string, targetID string, reason string) (bool, error) {
	sql := ""
	switch targetType {
	case "post":
		sql = `
			update public.posts
			set deleted_at = now(), deleted_by = $1::uuid, deletion_reason = $2, updated_at = now()
			where id = $3::uuid and deleted_at is null
		`
	case "review":
		sql = `
			update public.reviews
			set deleted_at = now(), deleted_by = $1::uuid, deletion_reason = $2, updated_at = now()
			where id = $3::uuid and deleted_at is null
		`
	case "comment":
		sql = `
			update public.comments
			set deleted_at = now(), deleted_by = $1::uuid, deletion_reason = $2, updated_at = now()
			where id = $3::uuid and deleted_at is null
		`
	default:
		return false, admin.NewHTTPError(400, "Target is not content")
	}
	tag, err := s.pool.Exec(ctx, sql, actorID, reason, targetID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) UpdateReportGroupStatus(ctx context.Context, targetType string, targetID string, status string) error {
	_, err := s.pool.Exec(ctx, `
		update private.reports
		set status = $3, updated_at = now()
		where target_type = $1
			and coalesce(post_id, review_id, reported_user_id, comment_id) = $2::uuid
			and status = 'open'
	`, targetType, targetID, status)
	return err
}

func (s *Store) RecordAdminAudit(ctx context.Context, event admin.AuditEvent) error {
	metadata, err := json.Marshal(event.Metadata)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		insert into private.admin_audit_log (
			actor_id, actor_role, action_type, target_type, target_id, reason, metadata
		)
		values ($1::uuid, $2, $3, $4, $5::uuid, $6, $7::jsonb)
	`, event.ActorID, event.ActorRole, event.ActionType, event.TargetType, event.TargetID, event.Reason, string(metadata))
	return err
}

func (s *Store) CountReportGroups(ctx context.Context, status *string, targetType *string) (int64, error) {
	where, args := adminReportFilter(status, targetType)
	var count int64
	err := s.pool.QueryRow(ctx, `
		select count(*)
		from (
			select r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id) as target_id
			from private.reports r
			`+where+`
			group by r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id)
		) grouped
	`, args...).Scan(&count)
	return count, err
}

func (s *Store) ListReportGroups(ctx context.Context, status *string, targetType *string, limit int, offset int) ([]admin.ReportGroup, error) {
	where, args := adminReportFilter(status, targetType)
	args = append(args, limit, offset)
	rows, err := s.pool.Query(ctx, `
		select
			r.target_type,
			coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id)::text as target_id,
			min(r.status) as status,
			count(*)::bigint as report_count,
			min(r.created_at) as first_reported_at,
			max(r.created_at) as latest_reported_at,
			max(left(r.reason, 160)) as target_preview
		from private.reports r
		`+where+`
		group by r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id)
		order by max(r.created_at) desc
		limit $`+strconv.Itoa(len(args)-1)+` offset $`+strconv.Itoa(len(args))+`
	`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []admin.ReportGroup{}
	for rows.Next() {
		group, err := scanAdminReportGroup(rows)
		if err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	return groups, rows.Err()
}

func (s *Store) ResolveReportTarget(ctx context.Context, targetType string, targetID string) (*admin.ReportTarget, error) {
	switch targetType {
	case "post":
		return s.resolvePostReportTarget(ctx, targetID)
	case "review":
		return s.resolveReviewReportTarget(ctx, targetID)
	case "comment":
		return s.resolveCommentReportTarget(ctx, targetID)
	case "user":
		return s.resolveUserReportTarget(ctx, targetID)
	default:
		return nil, nil
	}
}

func (s *Store) resolvePostReportTarget(ctx context.Context, targetID string) (*admin.ReportTarget, error) {
	row := s.pool.QueryRow(ctx, `
		select
			p.id::text, p.body, p.created_at, p.deleted_at,
			u.id::text as author_id, u.username as author_username, u.avatar_url as author_avatar, u.role::text as author_role,
			m.media_type::text as media_type, m.tmdb_id, m.title as media_title, m.poster_path
		from public.posts p
		join public.users u on u.id = p.user_id
		left join public.media m on m.id = p.media_id
		where p.id = $1::uuid
	`, targetID)
	var id string
	var body *string
	var createdAt pgtype.Timestamptz
	var deletedAt pgtype.Timestamptz
	author := admin.ActorSummary{}
	media := admin.MediaSummary{}
	var mediaType *string
	var mediaTMDB pgtype.Int8
	var mediaTitle *string
	if err := row.Scan(&id, &body, &createdAt, &deletedAt, &author.ID, &author.Username, &author.AvatarURL, &author.Role, &mediaType, &mediaTMDB, &mediaTitle, &media.PosterPath); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	title := "Post by " + author.Username
	var mediaPtr *admin.MediaSummary
	if mediaType != nil {
		media.MediaType = *mediaType
		media.TMDBID = mediaTMDB.Int64
		media.Title = pointerString(mediaTitle)
		media.MediaVariant = "main"
		mediaPtr = &media
		if media.Title != "" {
			title = "Post about " + media.Title
		}
	}
	target := admin.ReportTarget{
		TargetType: "post",
		TargetID:   id,
		Title:      title,
		Body:       body,
		Status:     activeDeletedStatus(deletedAt),
		URL:        stringPtr("/posts/" + id),
		Author:     &author,
		Media:      mediaPtr,
		DeletedAt:  timePointer(deletedAt),
	}
	if createdAt.Valid {
		target.CreatedAt = createdAt.Time
	}
	return &target, nil
}

func (s *Store) resolveReviewReportTarget(ctx context.Context, targetID string) (*admin.ReportTarget, error) {
	row := s.pool.QueryRow(ctx, `
		select
			r.id::text, r.body, r.target_type as review_target_type, r.season_number, r.episode_number,
			r.created_at, r.deleted_at,
			u.id::text as author_id, u.username as author_username, u.avatar_url as author_avatar, u.role::text as author_role,
			m.media_type::text as media_type, m.tmdb_id, m.title as media_title, m.poster_path
		from public.reviews r
		join public.users u on u.id = r.user_id
		join public.media m on m.id = r.media_id
		where r.id = $1::uuid
	`, targetID)
	var id string
	var body *string
	var reviewTargetType *string
	var seasonNumber *int
	var episodeNumber *int
	var createdAt pgtype.Timestamptz
	var deletedAt pgtype.Timestamptz
	author := admin.ActorSummary{}
	media := admin.MediaSummary{MediaVariant: "main"}
	if err := row.Scan(&id, &body, &reviewTargetType, &seasonNumber, &episodeNumber, &createdAt, &deletedAt, &author.ID, &author.Username, &author.AvatarURL, &author.Role, &media.MediaType, &media.TMDBID, &media.Title, &media.PosterPath); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	target := admin.ReportTarget{
		TargetType:       "review",
		TargetID:         id,
		Title:            reviewReportTitle(media.Title, reviewTargetType, seasonNumber, episodeNumber),
		Body:             body,
		Status:           activeDeletedStatus(deletedAt),
		URL:              stringPtr("/reviews/" + id),
		Author:           &author,
		Media:            &media,
		ReviewTargetType: reviewTargetType,
		SeasonNumber:     seasonNumber,
		EpisodeNumber:    episodeNumber,
		DeletedAt:        timePointer(deletedAt),
	}
	if createdAt.Valid {
		target.CreatedAt = createdAt.Time
	}
	return &target, nil
}

func (s *Store) resolveCommentReportTarget(ctx context.Context, targetID string) (*admin.ReportTarget, error) {
	row := s.pool.QueryRow(ctx, `
		select
			c.id::text, c.body, c.target_type::text as comment_target_type, c.post_id::text, c.review_id::text,
			c.created_at, c.deleted_at,
			u.id::text as author_id, u.username as author_username, u.avatar_url as author_avatar, u.role::text as author_role,
			coalesce(pm.media_type::text, rm.media_type::text) as media_type,
			coalesce(pm.tmdb_id, rm.tmdb_id) as tmdb_id,
			coalesce(pm.title, rm.title) as media_title,
			coalesce(pm.poster_path, rm.poster_path) as poster_path
		from public.comments c
		join public.users u on u.id = c.author_id
		left join public.posts p on p.id = c.post_id
		left join public.media pm on pm.id = p.media_id
		left join public.reviews rv on rv.id = c.review_id
		left join public.media rm on rm.id = rv.media_id
		where c.id = $1::uuid
	`, targetID)
	var id string
	var body *string
	var commentTargetType string
	var postID *string
	var reviewID *string
	var createdAt pgtype.Timestamptz
	var deletedAt pgtype.Timestamptz
	author := admin.ActorSummary{}
	media := admin.MediaSummary{MediaVariant: "main"}
	var mediaType *string
	var mediaTMDB pgtype.Int8
	var mediaTitle *string
	if err := row.Scan(&id, &body, &commentTargetType, &postID, &reviewID, &createdAt, &deletedAt, &author.ID, &author.Username, &author.AvatarURL, &author.Role, &mediaType, &mediaTMDB, &mediaTitle, &media.PosterPath); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var mediaPtr *admin.MediaSummary
	if mediaType != nil {
		media.MediaType = *mediaType
		media.TMDBID = mediaTMDB.Int64
		media.Title = pointerString(mediaTitle)
		mediaPtr = &media
	}
	target := admin.ReportTarget{
		TargetType: "comment",
		TargetID:   id,
		Title:      commentReportTitle(commentTargetType, pointerString(mediaTitle)),
		Body:       body,
		Status:     activeDeletedStatus(deletedAt),
		URL:        commentReportURL(commentTargetType, postID, reviewID, id),
		Author:     &author,
		Media:      mediaPtr,
		DeletedAt:  timePointer(deletedAt),
	}
	if createdAt.Valid {
		target.CreatedAt = createdAt.Time
	}
	return &target, nil
}

func (s *Store) resolveUserReportTarget(ctx context.Context, targetID string) (*admin.ReportTarget, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, username, avatar_url, role::text, account_status::text, created_at
		from public.users
		where id = $1::uuid
	`, targetID)
	var id string
	var username string
	var avatarURL *string
	var role string
	var accountStatus string
	var createdAt pgtype.Timestamptz
	if err := row.Scan(&id, &username, &avatarURL, &role, &accountStatus, &createdAt); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	target := admin.ReportTarget{
		TargetType: "user",
		TargetID:   id,
		Title:      "User @" + username,
		Status:     accountStatus,
		URL:        stringPtr("/u/" + url.PathEscape(username)),
		Author:     &admin.ActorSummary{ID: id, Username: username, AvatarURL: avatarURL, Role: role},
	}
	if createdAt.Valid {
		target.CreatedAt = createdAt.Time
	}
	return &target, nil
}

func (s *Store) ResolveTargetOwner(ctx context.Context, targetType string, targetID string) (*admin.ActorSummary, error) {
	sql := ""
	switch targetType {
	case "user":
		sql = `select id::text, username, avatar_url, role::text from public.users where id = $1::uuid`
	case "post":
		sql = `select u.id::text, u.username, u.avatar_url, u.role::text from public.posts p join public.users u on u.id = p.user_id where p.id = $1::uuid`
	case "review":
		sql = `select u.id::text, u.username, u.avatar_url, u.role::text from public.reviews r join public.users u on u.id = r.user_id where r.id = $1::uuid`
	case "comment":
		sql = `select u.id::text, u.username, u.avatar_url, u.role::text from public.comments c join public.users u on u.id = c.author_id where c.id = $1::uuid`
	default:
		return nil, nil
	}
	var actor admin.ActorSummary
	if err := s.pool.QueryRow(ctx, sql, targetID).Scan(&actor.ID, &actor.Username, &actor.AvatarURL, &actor.Role); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return &actor, nil
}

func (s *Store) ListReportEntries(ctx context.Context, targetType string, targetID string) ([]admin.ReportEntry, error) {
	rows, err := s.pool.Query(ctx, `
		select
			r.id::text, r.reason, r.status, r.created_at,
			u.id::text as reporter_id, u.username as reporter_username, u.avatar_url as reporter_avatar, u.role::text as reporter_role
		from private.reports r
		join public.users u on u.id = r.reporter_id
		where r.target_type = $1
			and coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id) = $2::uuid
		order by r.created_at desc
	`, targetType, targetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []admin.ReportEntry{}
	for rows.Next() {
		entry, err := scanAdminReportEntry(rows, targetType, targetID)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *Store) CountAuditLog(ctx context.Context, actionType *string, targetType *string) (int64, error) {
	where, args := adminAuditFilter(actionType, targetType)
	var count int64
	err := s.pool.QueryRow(ctx, `
		select count(*)
		from private.admin_audit_log a
		`+where+`
	`, args...).Scan(&count)
	return count, err
}

func (s *Store) ListAuditLog(ctx context.Context, actionType *string, targetType *string, limit int, offset int) ([]admin.AuditLogEntry, error) {
	where, args := adminAuditFilter(actionType, targetType)
	args = append(args, limit, offset)
	rows, err := s.pool.Query(ctx, `
		select a.id::text, a.actor_id::text, actor.username as actor_username, a.actor_role,
			a.action_type, a.target_type, a.target_id::text,
			a.reason, a.metadata::text as metadata, a.ip_address, a.user_agent, a.created_at
		from private.admin_audit_log a
		left join public.users actor on actor.id = a.actor_id
		`+where+`
		order by a.created_at desc, a.id desc
		limit $`+strconv.Itoa(len(args)-1)+` offset $`+strconv.Itoa(len(args))+`
	`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []admin.AuditLogEntry{}
	for rows.Next() {
		entry, err := scanAdminAuditLog(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *Store) FindRecommendationRun(ctx context.Context, userID string) (recommendations.CachedRun, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select generated_at, expires_at, taste_fingerprint, follow_fingerprint
		from public.recommendation_cache_runs
		where user_id = $1::uuid
	`, userID)
	var run recommendations.CachedRun
	var generatedAt pgtype.Timestamptz
	var expiresAt pgtype.Timestamptz
	if err := row.Scan(&generatedAt, &expiresAt, &run.TasteFingerprint, &run.FollowFingerprint); errors.Is(err, pgx.ErrNoRows) {
		return recommendations.CachedRun{}, false, nil
	} else if err != nil {
		return recommendations.CachedRun{}, false, err
	}
	if generatedAt.Valid {
		run.GeneratedAt = generatedAt.Time
	}
	if expiresAt.Valid {
		run.ExpiresAt = expiresAt.Time
	}
	return run, true, nil
}

func (s *Store) FindRecommendationItems(ctx context.Context, userID string, section string) ([]recommendations.RecommendationItem, error) {
	rows, err := s.pool.Query(ctx, `
		select media_type::text as media_type, tmdb_id, title, release_year, poster_path, backdrop_path,
			genre_names, rating_10::float8, community_score_100, vote_count, reason, source_count,
			metadata ->> 'reasonCode' as reason_code,
			coalesce(array(select jsonb_array_elements_text(metadata -> 'sourceTypes')), array[]::text[]) as source_types,
			coalesce((metadata ->> 'exploration')::boolean, false) as exploration
		from public.recommendation_cache_items
		where user_id = $1::uuid and section = $2
		order by rank asc
	`, userID, section)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []recommendations.RecommendationItem{}
	for rows.Next() {
		item, err := scanRecommendationItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) LoadRecentRecommendationEvents(ctx context.Context, userID string, since time.Time) ([]recommendations.RecommendationEventSignal, error) {
	rows, err := s.pool.Query(ctx, `
		select event_type, media_type::text as media_type, tmdb_id, section, rank, reason_code, created_at
		from public.recommendation_events
		where user_id = $1::uuid
			and created_at >= $2
		order by created_at desc, id desc
		limit 500
	`, userID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []recommendations.RecommendationEventSignal{}
	for rows.Next() {
		event, err := scanRecommendationEventSignal(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (s *Store) LoadRecommendationTasteItems(ctx context.Context, userID string) ([]recommendations.TasteItem, error) {
	rows, err := s.pool.Query(ctx, `
		select coalesce(m.genres, array[]::text[]) as genres,
			le.status::text as status,
			le.score::float8,
			le.is_favorite
		from public.library_entries le
		join public.media m on m.id = le.media_id
		where le.user_id = $1::uuid
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []recommendations.TasteItem{}
	for rows.Next() {
		item, err := scanRecommendationTasteItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) LoadRecommendationViewerLibraryKeys(ctx context.Context, userID string) ([]recommendations.MediaKey, error) {
	rows, err := s.pool.Query(ctx, `
		select m.media_type::text as media_type, m.tmdb_id
		from public.library_entries le
		join public.media m on m.id = le.media_id
		where le.user_id = $1::uuid
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := []recommendations.MediaKey{}
	for rows.Next() {
		var key recommendations.MediaKey
		if err := rows.Scan(&key.MediaType, &key.TMDBID); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func (s *Store) LoadRecommendationCatalogCandidates(ctx context.Context, limit int) ([]recommendations.CandidateItem, error) {
	fetchLimit := limit * 4
	if fetchLimit < limit {
		fetchLimit = limit
	}
	rows, err := s.pool.Query(ctx, `
		select m.media_type::text as media_type,
			m.tmdb_id,
			m.title,
			m.release_year,
			m.poster_path,
			m.backdrop_path,
			coalesce(m.genres, array[]::text[]) as genre_names,
			m.rating_10::float8,
			case when m.rating_10 is null then null else round(m.rating_10 * 10)::integer end as community_score_100,
			m.vote_count
		from public.media m
		where m.media_variant = 'main'::public.media_variant
			and coalesce(m.is_adult, false) = false
		order by coalesce(m.vote_count, 0) desc,
			coalesce(m.rating_10, 0) desc,
			m.updated_at desc,
			m.id desc
		limit $1
	`, fetchLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	candidates := []recommendations.CandidateItem{}
	for rows.Next() {
		candidate, err := scanRecommendationCandidate(rows)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, candidate)
	}
	return candidates, rows.Err()
}

func (s *Store) LoadRecommendationGenreCandidates(ctx context.Context, genres []string, limit int) ([]recommendations.CandidateItem, error) {
	if len(genres) == 0 || limit <= 0 {
		return []recommendations.CandidateItem{}, nil
	}
	rows, err := s.pool.Query(ctx, `
		select m.media_type::text as media_type,
			m.tmdb_id,
			m.title,
			m.release_year,
			m.poster_path,
			m.backdrop_path,
			coalesce(m.genres, array[]::text[]) as genre_names,
			m.rating_10::float8,
			case when m.rating_10 is null then null else round(m.rating_10 * 10)::integer end as community_score_100,
			m.vote_count
		from public.media m
		where m.media_variant = 'main'::public.media_variant
			and coalesce(m.is_adult, false) = false
			and m.genres && $1::text[]
		order by coalesce(m.vote_count, 0) desc,
			coalesce(m.rating_10, 0) desc,
			m.updated_at desc,
			m.id desc
		limit $2
	`, genres, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	candidates := []recommendations.CandidateItem{}
	for rows.Next() {
		candidate, err := scanRecommendationCandidate(rows)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, candidate)
	}
	return candidates, rows.Err()
}

func (s *Store) LoadRecommendationCollaborativeCandidates(ctx context.Context, seedKeys []recommendations.MediaKey, excluded map[string]bool, limit int) ([]recommendations.CollaborativeCandidate, error) {
	if len(seedKeys) == 0 || limit <= 0 {
		return []recommendations.CollaborativeCandidate{}, nil
	}
	values := make([]string, 0, len(seedKeys))
	args := make([]any, 0, len(seedKeys)*2+1)
	for index, key := range seedKeys {
		values = append(values, recommendationSeedValueExpression(index))
		args = append(args, key.MediaType, key.TMDBID)
	}
	args = append(args, limit*4)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		with seed(media_type, tmdb_id) as (values %s)
		select m.media_type::text as media_type,
			m.tmdb_id,
			m.title,
			m.release_year,
			m.poster_path,
			m.backdrop_path,
			coalesce(m.genres, array[]::text[]) as genre_names,
			m.rating_10::float8,
			case when m.rating_10 is null then null else round(m.rating_10 * 10)::integer end as community_score_100,
			m.vote_count,
			max(rin.similarity_score)::double precision as similarity_score,
			max(rin.co_user_count) as co_user_count
		from seed s
		join public.media seed_media
			on seed_media.media_type = s.media_type
			and seed_media.tmdb_id = s.tmdb_id
			and seed_media.media_variant = 'main'::public.media_variant
		join public.recommendation_item_neighbors rin on rin.seed_media_id = seed_media.id
		join public.media m on m.id = rin.candidate_media_id
		where m.media_variant = 'main'::public.media_variant
			and coalesce(m.is_adult, false) = false
		group by m.id, m.media_type, m.tmdb_id, m.title, m.release_year,
			m.poster_path, m.backdrop_path, m.genres, m.rating_10, m.vote_count
		order by max(rin.similarity_score) desc,
			max(rin.co_user_count) desc,
			coalesce(m.vote_count, 0) desc
		limit $%d
	`, strings.Join(values, ", "), len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	candidates := []recommendations.CollaborativeCandidate{}
	for rows.Next() {
		candidate, err := scanRecommendationCollaborativeCandidate(rows)
		if err != nil {
			return nil, err
		}
		if excluded[recommendationMediaKey(candidate.Item.MediaType, candidate.Item.TMDBID)] {
			continue
		}
		candidates = append(candidates, candidate)
		if len(candidates) >= limit {
			break
		}
	}
	return candidates, rows.Err()
}

func recommendationSeedValueExpression(index int) string {
	return fmt.Sprintf("($%d::public.media_type, $%d::bigint)", index*2+1, index*2+2)
}

func (s *Store) RecommendationGlobalAverageRating(ctx context.Context) (float64, error) {
	var average *float64
	if err := s.pool.QueryRow(ctx, `
		select coalesce(avg(rating_10), 7.0)::double precision
		from public.media
		where rating_10 is not null
			and media_variant = 'main'::public.media_variant
	`).Scan(&average); err != nil {
		return 0, err
	}
	if average == nil {
		return 7.0, nil
	}
	return *average, nil
}

func (s *Store) LoadRecommendationSocialCandidates(ctx context.Context, userID string) ([]recommendations.SocialCandidate, error) {
	rows, err := s.pool.Query(ctx, `
		select
			m.media_type::text as media_type,
			m.tmdb_id,
			m.title,
			m.release_year,
			m.poster_path,
			m.backdrop_path,
			coalesce(m.genres, array[]::text[]) as genre_names,
			m.rating_10::float8,
			case when m.rating_10 is null then null else round(m.rating_10 * 10)::integer end as community_score_100,
			m.vote_count,
			avg(le.score)::float8 as average_score,
			bool_or(le.is_favorite) as any_favorite,
			max(le.last_interacted_at) as last_interacted_at,
			array_agg(u.id::text order by le.last_interacted_at desc) as source_user_ids,
			array_agg(u.username order by le.last_interacted_at desc) as source_usernames
		from public.follows f
		join public.library_entries le on le.user_id = f.followee_id
		join public.users u on u.id = le.user_id
		join public.media m on m.id = le.media_id
		where f.follower_id = $1::uuid
			and u.is_active = true
			and (
				le.status = 'completed'::public.library_status
				or le.is_favorite = true
				or le.score >= 7
			)
		group by m.id, m.media_type, m.tmdb_id, m.title, m.release_year, m.poster_path,
			m.backdrop_path, m.genres, m.rating_10, m.vote_count
		order by count(distinct le.user_id) desc,
			max(le.last_interacted_at) desc,
			m.id desc
		limit 100
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	candidates := []recommendations.SocialCandidate{}
	for rows.Next() {
		candidate, err := scanRecommendationSocialCandidate(rows)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, candidate)
	}
	return candidates, rows.Err()
}

func (s *Store) RecommendationTasteFingerprint(ctx context.Context, userID string) (string, error) {
	var fingerprint string
	err := s.pool.QueryRow(ctx, `
		select count(*)::text || ':' || coalesce(max(updated_at)::text, 'never')
		from public.library_entries
		where user_id = $1::uuid
	`, userID).Scan(&fingerprint)
	return fingerprint, err
}

func (s *Store) RecommendationFollowFingerprint(ctx context.Context, userID string) (string, error) {
	var fingerprint string
	err := s.pool.QueryRow(ctx, `
		select count(distinct f.followee_id)::text || ':'
			|| coalesce(greatest(max(f.created_at), max(le.updated_at))::text, 'never')
		from public.follows f
		left join public.library_entries le on le.user_id = f.followee_id
		where f.follower_id = $1::uuid
	`, userID).Scan(&fingerprint)
	return fingerprint, err
}

func (s *Store) RefreshRecommendationItemNeighbors(ctx context.Context) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx, `select public.refresh_recommendation_item_neighbors()`).Scan(&count)
	return count, err
}

func (s *Store) ReplaceRecommendationCache(ctx context.Context, userID string, generatedAt time.Time, expiresAt time.Time, tasteFingerprint string, followFingerprint string, items []recommendations.CacheItem) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	if _, err := tx.Exec(ctx, `
		delete from public.recommendation_cache_items
		where user_id = $1::uuid
	`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		insert into public.recommendation_cache_runs
			(user_id, generated_at, expires_at, taste_fingerprint, follow_fingerprint)
		values ($1::uuid, $2, $3, $4, $5)
		on conflict (user_id) do update set
			generated_at = excluded.generated_at,
			expires_at = excluded.expires_at,
			taste_fingerprint = excluded.taste_fingerprint,
			follow_fingerprint = excluded.follow_fingerprint
	`, userID, generatedAt, expiresAt, tasteFingerprint, followFingerprint); err != nil {
		return err
	}
	for _, item := range items {
		metadata, err := recommendationMetadataJSON(item)
		if err != nil {
			return err
		}
		response := item.Response
		if _, err := tx.Exec(ctx, `
			insert into public.recommendation_cache_items (
				user_id, section, rank,
				media_type, tmdb_id, title, release_year, poster_path, backdrop_path,
				genre_names, rating_10, community_score_100, vote_count,
				score, reason, source_count, metadata
			)
			values ($1::uuid, $2, $3, $4::public.media_type, $5, $6, $7, $8, $9, $10::text[], $11, $12, $13, $14, $15, $16, $17::jsonb)
		`, userID, item.Section, item.Rank, response.MediaType, int64(response.ID), response.Title, response.ReleaseYear, response.PosterPath, response.BackdropPath, response.GenreNames, response.Rating10, response.CommunityScore100, response.VoteCount, item.Score, response.Reason, response.SourceCount, metadata); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) DuplicateRecommendationEventExists(ctx context.Context, userID string, event recommendations.RecommendationEvent) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `
		select exists (
			select 1
			from public.recommendation_events
			where user_id = $1::uuid
				and event_type = 'impression'
				and request_id = $2::uuid
				and media_type = $3::public.media_type
				and media_variant = $4::public.media_variant
				and tmdb_id = $5
				and rank = $6
		)
	`, userID, event.RequestID, event.MediaType, event.MediaVariant, event.TMDBID, event.Rank).Scan(&exists)
	return exists, err
}

func (s *Store) SaveRecommendationEvent(ctx context.Context, userID string, event recommendations.RecommendationEvent) error {
	metadata, err := json.Marshal(event.Metadata)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		insert into public.recommendation_events (
			user_id, event_type, media_type, media_variant, tmdb_id,
			section, rank, reason_code, request_id, metadata
		)
		values ($1::uuid, $2, $3::public.media_type, $4::public.media_variant, $5, $6, $7, $8, $9::uuid, $10::jsonb)
	`, userID, event.EventType, event.MediaType, event.MediaVariant, event.TMDBID, event.Section, event.Rank, event.ReasonCode, event.RequestID, string(metadata))
	return err
}

func (s *Store) FindReportPostTarget(ctx context.Context, postID string) (reports.PostTarget, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select p.user_id::text,
			exists (
				select 1
				from public.activity_events ae
				where ae.post_id = p.id
					and ae.activity_type <> 'post_created'::public.activity_type
			) as generated
		from public.posts p
		join public.users u on u.id = p.user_id
		where p.id = $1::uuid
			and p.deleted_at is null
			and u.is_active = true
	`, postID)
	var target reports.PostTarget
	if err := row.Scan(&target.AuthorID, &target.Generated); errors.Is(err, pgx.ErrNoRows) {
		return reports.PostTarget{}, false, nil
	} else if err != nil {
		return reports.PostTarget{}, false, err
	}
	return target, true, nil
}

func (s *Store) FindReviewAuthor(ctx context.Context, reviewID string) (string, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select r.user_id::text
		from public.reviews r
		join public.users u on u.id = r.user_id
		where r.id = $1::uuid
			and r.deleted_at is null
			and u.is_active = true
	`, reviewID)
	var authorID string
	if err := row.Scan(&authorID); errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	} else if err != nil {
		return "", false, err
	}
	return authorID, true, nil
}

func (s *Store) FindCommentAuthor(ctx context.Context, commentID string) (string, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select c.author_id::text
		from public.comments c
		join public.users u on u.id = c.author_id
		where c.id = $1::uuid
			and c.deleted_at is null
			and u.is_active = true
	`, commentID)
	var authorID string
	if err := row.Scan(&authorID); errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	} else if err != nil {
		return "", false, err
	}
	return authorID, true, nil
}

func (s *Store) FindActiveUser(ctx context.Context, userID string) (string, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text
		from public.users
		where id = $1::uuid
			and is_active = true
	`, userID)
	var id string
	if err := row.Scan(&id); errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	} else if err != nil {
		return "", false, err
	}
	return id, true, nil
}

func (s *Store) PersistReport(ctx context.Context, report reports.Report) error {
	switch report.TargetType {
	case "post":
		_, err := s.pool.Exec(ctx, `
			insert into private.reports (reporter_id, target_type, post_id, reason)
			values ($1::uuid, 'post', $2::uuid, $3)
			on conflict do nothing
		`, report.ReporterID, report.TargetID, report.Reason)
		return err
	case "review":
		_, err := s.pool.Exec(ctx, `
			insert into private.reports (reporter_id, target_type, review_id, reason)
			values ($1::uuid, 'review', $2::uuid, $3)
			on conflict do nothing
		`, report.ReporterID, report.TargetID, report.Reason)
		return err
	case "comment":
		_, err := s.pool.Exec(ctx, `
			insert into private.reports (reporter_id, target_type, comment_id, reason)
			values ($1::uuid, 'comment', $2::uuid, $3)
			on conflict do nothing
		`, report.ReporterID, report.TargetID, report.Reason)
		return err
	case "user":
		_, err := s.pool.Exec(ctx, `
			insert into private.reports (reporter_id, target_type, reported_user_id, reason)
			values ($1::uuid, 'user', $2::uuid, $3)
			on conflict do nothing
		`, report.ReporterID, report.TargetID, report.Reason)
		return err
	default:
		return reports.NewHTTPError(400, "Unsupported report target")
	}
}

func (s *Store) CountNotifications(ctx context.Context, viewerID string) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `
		select count(*)
		from public.notifications
		where recipient_id = $1::uuid
	`, viewerID).Scan(&count)
	return count, err
}

func (s *Store) CountUnreadNotifications(ctx context.Context, viewerID string) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `
		select count(*)
		from public.notifications
		where recipient_id = $1::uuid
			and read_at is null
	`, viewerID).Scan(&count)
	return count, err
}

func (s *Store) ListNotifications(ctx context.Context, viewerID string, limit int, offset int) ([]notifications.Notification, error) {
	rows, err := s.pool.Query(ctx, `
		select
			n.id::text, n.recipient_id::text, n.notification_type::text,
			n.post_id::text, n.review_id::text, n.comment_id::text,
			n.preview, n.read_at, n.created_at,
			u.id::text as actor_id, u.username as actor_username,
			u.avatar_url as actor_avatar_url, u.role::text as actor_role
		from public.notifications n
		left join public.users u on u.id = n.actor_id
		where n.recipient_id = $1::uuid
		order by n.created_at desc, n.id desc
		limit $2 offset $3
	`, viewerID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []notifications.Notification{}
	for rows.Next() {
		notification, err := scanNotification(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, notification)
	}
	return items, rows.Err()
}

func (s *Store) MarkNotificationRead(ctx context.Context, viewerID string, notificationID string, now time.Time) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		update public.notifications
		set read_at = coalesce(read_at, $3)
		where id = $1::uuid
			and recipient_id = $2::uuid
	`, notificationID, viewerID, now)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) MarkAllNotificationsRead(ctx context.Context, viewerID string, now time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update public.notifications
		set read_at = coalesce(read_at, $2)
		where recipient_id = $1::uuid
			and read_at is null
	`, viewerID, now)
	return err
}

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

func (s *Store) CountSitemapMedia(mediaType string) (int64, error) {
	var count int64
	err := s.pool.QueryRow(context.Background(), `
		select count(*)
		from public.media
		where media_type::text = $1
	`, mediaType).Scan(&count)
	return count, err
}

func (s *Store) ListSitemapMedia(mediaType string, limit int, offset int) ([]seo.SitemapMedia, error) {
	rows, err := s.pool.Query(context.Background(), `
		select media_type::text, tmdb_id, title, media_variant::text, updated_at
		from public.media
		where media_type::text = $1
		order by updated_at desc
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
		order by u.updated_at desc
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

type rowScanner interface {
	Scan(dest ...any) error
}

func scanUser(row rowScanner) (app.User, error) {
	var user app.User
	var emailVerifiedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	err := row.Scan(
		&user.ID,
		&user.Email,
		&user.Username,
		&user.Role,
		&user.Bio,
		&user.AvatarURL,
		&user.BannerURL,
		&emailVerifiedAt,
		&user.IsActive,
		&user.AccountStatus,
		&createdAt,
		&user.ProfileVisibility,
	)
	if err != nil {
		return app.User{}, err
	}
	if emailVerifiedAt.Valid {
		user.EmailVerifiedAt = &emailVerifiedAt.Time
	}
	if createdAt.Valid {
		user.CreatedAt = createdAt.Time
	}
	return user, nil
}

func scanUserCredential(row rowScanner) (app.User, app.Credential, error) {
	var user app.User
	var credential app.Credential
	var emailVerifiedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	err := row.Scan(
		&user.ID,
		&user.Email,
		&user.Username,
		&user.Role,
		&user.Bio,
		&user.AvatarURL,
		&user.BannerURL,
		&emailVerifiedAt,
		&user.IsActive,
		&user.AccountStatus,
		&createdAt,
		&user.ProfileVisibility,
		&credential.PasswordHash,
	)
	if err != nil {
		return app.User{}, app.Credential{}, err
	}
	if emailVerifiedAt.Valid {
		user.EmailVerifiedAt = &emailVerifiedAt.Time
	}
	if createdAt.Valid {
		user.CreatedAt = createdAt.Time
	}
	credential.UserID = user.ID
	return user, credential, nil
}

func authUserFromApp(user app.User) httpapi.AuthUser {
	return httpapi.AuthUser{
		ID:            user.ID,
		Email:         user.Email,
		Username:      user.Username,
		Role:          defaultString(user.Role, "user"),
		Bio:           user.Bio,
		AvatarURL:     user.AvatarURL,
		BannerURL:     user.BannerURL,
		EmailVerified: user.EmailVerifiedAt != nil,
	}
}

func profileMediaUserFromApp(user app.User) profilemedia.User {
	return profilemedia.User{
		ID:            user.ID,
		Email:         user.Email,
		Username:      user.Username,
		Role:          defaultString(user.Role, "user"),
		Bio:           user.Bio,
		AvatarURL:     user.AvatarURL,
		BannerURL:     user.BannerURL,
		EmailVerified: user.EmailVerifiedAt != nil,
	}
}

func scanPasswordResetToken(row rowScanner) (app.PasswordResetToken, error) {
	var token app.PasswordResetToken
	var expiresAt pgtype.Timestamptz
	var usedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	if err := row.Scan(
		&token.ID,
		&token.UserID,
		&token.TokenHash,
		&expiresAt,
		&usedAt,
		&createdAt,
	); err != nil {
		return app.PasswordResetToken{}, err
	}
	if expiresAt.Valid {
		token.ExpiresAt = expiresAt.Time
	}
	token.UsedAt = timePointer(usedAt)
	if createdAt.Valid {
		token.CreatedAt = createdAt.Time
	}
	return token, nil
}

func scanEmailVerificationToken(row rowScanner) (app.EmailVerificationToken, error) {
	var token app.EmailVerificationToken
	var expiresAt pgtype.Timestamptz
	var usedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	if err := row.Scan(
		&token.ID,
		&token.UserID,
		&token.TokenHash,
		&expiresAt,
		&usedAt,
		&createdAt,
	); err != nil {
		return app.EmailVerificationToken{}, err
	}
	if expiresAt.Valid {
		token.ExpiresAt = expiresAt.Time
	}
	token.UsedAt = timePointer(usedAt)
	if createdAt.Valid {
		token.CreatedAt = createdAt.Time
	}
	return token, nil
}

func scanUsers(rows pgx.Rows) ([]app.User, error) {
	users := []app.User{}
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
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

func scanFeedActor(row rowScanner) (feed.Actor, error) {
	var actor feed.Actor
	if err := row.Scan(
		&actor.ID,
		&actor.Username,
		&actor.AvatarURL,
		&actor.Role,
		&actor.IsActive,
	); err != nil {
		return feed.Actor{}, err
	}
	return actor, nil
}

func scanPost(row rowScanner) (feed.Post, error) {
	var post feed.Post
	var createdAt pgtype.Timestamptz
	if err := row.Scan(
		&post.ID,
		&post.UserID,
		&post.MediaID,
		&post.Body,
		&createdAt,
	); err != nil {
		return feed.Post{}, err
	}
	if createdAt.Valid {
		post.CreatedAt = createdAt.Time
	}
	return post, nil
}

func scanFeedItem(row rowScanner) (feed.FeedItem, error) {
	var item feed.FeedItem
	var mediaType *string
	var mediaTMDB pgtype.Int8
	var mediaTitle *string
	var mediaPoster *string
	var mediaVariant *string
	var createdAt pgtype.Timestamptz
	if err := row.Scan(
		&item.ID,
		&item.FeedItemType,
		&item.Actor.ID,
		&item.Actor.Username,
		&item.Actor.AvatarURL,
		&item.Actor.Role,
		&mediaType,
		&mediaTMDB,
		&mediaTitle,
		&mediaPoster,
		&mediaVariant,
		&item.Body,
		&item.ActivityType,
		&item.ReviewID,
		&item.SeasonNumber,
		&item.EpisodeNumber,
		&createdAt,
		&item.LikeCount,
		&item.CommentCount,
		&item.LikedByViewer,
	); err != nil {
		return feed.FeedItem{}, err
	}
	item.Actor.IsActive = true
	if createdAt.Valid {
		item.CreatedAt = createdAt.Time
	}
	if mediaType != nil {
		variant := defaultString(pointerString(mediaVariant), "main")
		item.Media = &feed.MediaSummary{
			MediaType:    *mediaType,
			TMDBID:       mediaTMDB.Int64,
			Title:        pointerString(mediaTitle),
			PosterPath:   mediaPoster,
			MediaVariant: variant,
			ParentTitle:  feedParentTitle(variant, mediaTitle),
		}
	}
	return item, nil
}

func scanFeedComment(row rowScanner) (feed.Comment, error) {
	var comment feed.Comment
	var createdAt pgtype.Timestamptz
	var replyID *string
	var replyUsername *string
	var replyAvatar *string
	var replyRole *string
	if err := row.Scan(
		&comment.ID,
		&comment.ParentCommentID,
		&comment.Body,
		&createdAt,
		&comment.Author.ID,
		&comment.Author.Username,
		&comment.Author.AvatarURL,
		&comment.Author.Role,
		&replyID,
		&replyUsername,
		&replyAvatar,
		&replyRole,
	); err != nil {
		return feed.Comment{}, err
	}
	comment.Author.IsActive = true
	if createdAt.Valid {
		comment.CreatedAt = createdAt.Time
	}
	if replyID != nil {
		comment.ReplyToUserID = replyID
		comment.ReplyToUser = &feed.Actor{
			ID:        *replyID,
			Username:  pointerString(replyUsername),
			AvatarURL: replyAvatar,
			Role:      defaultString(pointerString(replyRole), "user"),
			IsActive:  true,
		}
	}
	return comment, nil
}

func scanNotification(row rowScanner) (notifications.Notification, error) {
	var notification notifications.Notification
	var readAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	var actorID *string
	var actorUsername *string
	var actorAvatarURL *string
	var actorRole *string
	if err := row.Scan(
		&notification.ID,
		&notification.RecipientID,
		&notification.NotificationType,
		&notification.PostID,
		&notification.ReviewID,
		&notification.CommentID,
		&notification.Preview,
		&readAt,
		&createdAt,
		&actorID,
		&actorUsername,
		&actorAvatarURL,
		&actorRole,
	); err != nil {
		return notifications.Notification{}, err
	}
	notification.ReadAt = timePointer(readAt)
	if createdAt.Valid {
		notification.CreatedAt = createdAt.Time
	}
	if actorID != nil {
		username := ""
		if actorUsername != nil {
			username = *actorUsername
		}
		role := "user"
		if actorRole != nil && strings.TrimSpace(*actorRole) != "" {
			role = *actorRole
		}
		notification.Actor = &notifications.ActorSummary{
			ID:        *actorID,
			Username:  username,
			AvatarURL: actorAvatarURL,
			Role:      role,
		}
	}
	return notification, nil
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

func scanAdminReportGroup(row rowScanner) (admin.ReportGroup, error) {
	var group admin.ReportGroup
	var firstReportedAt pgtype.Timestamptz
	var latestReportedAt pgtype.Timestamptz
	if err := row.Scan(
		&group.TargetType,
		&group.TargetID,
		&group.Status,
		&group.ReportCount,
		&firstReportedAt,
		&latestReportedAt,
		&group.TargetPreview,
	); err != nil {
		return admin.ReportGroup{}, err
	}
	if firstReportedAt.Valid {
		group.FirstReportedAt = firstReportedAt.Time
	}
	if latestReportedAt.Valid {
		group.LatestReportedAt = latestReportedAt.Time
	}
	return group, nil
}

func scanAdminReportEntry(row rowScanner, targetType string, targetID string) (admin.ReportEntry, error) {
	var entry admin.ReportEntry
	var createdAt pgtype.Timestamptz
	if err := row.Scan(
		&entry.ID,
		&entry.Reason,
		&entry.Status,
		&createdAt,
		&entry.Reporter.ID,
		&entry.Reporter.Username,
		&entry.Reporter.AvatarURL,
		&entry.Reporter.Role,
	); err != nil {
		return admin.ReportEntry{}, err
	}
	entry.TargetType = targetType
	entry.TargetID = targetID
	if createdAt.Valid {
		entry.CreatedAt = createdAt.Time
	}
	return entry, nil
}

func scanAdminAuditLog(row rowScanner) (admin.AuditLogEntry, error) {
	var entry admin.AuditLogEntry
	var metadataText *string
	var createdAt pgtype.Timestamptz
	if err := row.Scan(
		&entry.ID,
		&entry.ActorID,
		&entry.ActorUsername,
		&entry.ActorRole,
		&entry.ActionType,
		&entry.TargetType,
		&entry.TargetID,
		&entry.Reason,
		&metadataText,
		&entry.IPAddress,
		&entry.UserAgent,
		&createdAt,
	); err != nil {
		return admin.AuditLogEntry{}, err
	}
	entry.Metadata = map[string]any{}
	if metadataText != nil && strings.TrimSpace(*metadataText) != "" {
		_ = json.Unmarshal([]byte(*metadataText), &entry.Metadata)
	}
	if createdAt.Valid {
		entry.CreatedAt = createdAt.Time
	}
	return entry, nil
}

func scanAdminTopMediaRows(rows pgx.Rows) ([]admin.TopMedia, error) {
	items := []admin.TopMedia{}
	for rows.Next() {
		item, err := scanAdminTopMedia(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func scanAdminTopMedia(row rowScanner) (admin.TopMedia, error) {
	var item admin.TopMedia
	if err := row.Scan(
		&item.MediaType,
		&item.TMDBID,
		&item.Title,
		&item.PosterPath,
		&item.Count,
	); err != nil {
		return admin.TopMedia{}, err
	}
	return item, nil
}

func scanAdminTopUser(row rowScanner) (admin.TopUser, error) {
	var user admin.TopUser
	if err := row.Scan(
		&user.ID,
		&user.Username,
		&user.Role,
		&user.AvatarURL,
		&user.Count,
	); err != nil {
		return admin.TopUser{}, err
	}
	return user, nil
}

func scanAdminTopReportTarget(row rowScanner) (admin.TopReportTarget, error) {
	var target admin.TopReportTarget
	if err := row.Scan(
		&target.TargetType,
		&target.TargetID,
		&target.ReportCount,
		&target.Preview,
	); err != nil {
		return admin.TopReportTarget{}, err
	}
	return target, nil
}

func scanAdminUserDetail(row rowScanner) (admin.UserDetail, error) {
	var user admin.UserDetail
	var createdAt pgtype.Timestamptz
	var suspendedUntil pgtype.Timestamptz
	var banDeleteAfter pgtype.Timestamptz
	if err := row.Scan(
		&user.ID,
		&user.Username,
		&user.Email,
		&user.Role,
		&user.AccountStatus,
		&user.EmailVerified,
		&createdAt,
		&suspendedUntil,
		&banDeleteAfter,
		&user.ModerationReason,
		&user.WarningCount,
		&user.ActiveSessionCount,
	); err != nil {
		return admin.UserDetail{}, err
	}
	if createdAt.Valid {
		user.CreatedAt = createdAt.Time
	}
	user.SuspendedUntil = timePointer(suspendedUntil)
	user.BanDeleteAfter = timePointer(banDeleteAfter)
	return user, nil
}

func scanAdminTargetUser(row rowScanner) (admin.TargetUser, error) {
	var user admin.TargetUser
	if err := row.Scan(
		&user.ID,
		&user.Email,
		&user.Username,
		&user.Role,
		&user.AccountStatus,
	); err != nil {
		return admin.TargetUser{}, err
	}
	return user, nil
}

func scanRecommendationItem(row rowScanner) (recommendations.RecommendationItem, error) {
	var item recommendations.RecommendationItem
	var tmdbID int64
	var releaseYear pgtype.Int4
	var rating10 pgtype.Float8
	var communityScore pgtype.Int4
	var voteCount pgtype.Int4
	if err := row.Scan(
		&item.MediaType,
		&tmdbID,
		&item.Title,
		&releaseYear,
		&item.PosterPath,
		&item.BackdropPath,
		&item.GenreNames,
		&rating10,
		&communityScore,
		&voteCount,
		&item.Reason,
		&item.SourceCount,
		&item.ReasonCode,
		&item.SourceTypes,
		&item.Exploration,
	); err != nil {
		return recommendations.RecommendationItem{}, err
	}
	item.ID = int(tmdbID)
	item.ReleaseYear = int4Pointer(releaseYear)
	item.Rating10 = float8Pointer(rating10)
	item.CommunityScore100 = int4Pointer(communityScore)
	item.VoteCount = int4Pointer(voteCount)
	if item.GenreNames == nil {
		item.GenreNames = []string{}
	}
	if item.SourceTypes == nil {
		item.SourceTypes = []string{}
	}
	return item, nil
}

func scanRecommendationEventSignal(row rowScanner) (recommendations.RecommendationEventSignal, error) {
	var event recommendations.RecommendationEventSignal
	var createdAt pgtype.Timestamptz
	if err := row.Scan(
		&event.EventType,
		&event.MediaType,
		&event.TMDBID,
		&event.Section,
		&event.Rank,
		&event.ReasonCode,
		&createdAt,
	); err != nil {
		return recommendations.RecommendationEventSignal{}, err
	}
	if createdAt.Valid {
		event.CreatedAt = createdAt.Time
	}
	return event, nil
}

func scanRecommendationTasteItem(row rowScanner) (recommendations.TasteItem, error) {
	var item recommendations.TasteItem
	var score pgtype.Float8
	if err := row.Scan(&item.Genres, &item.Status, &score, &item.Favorite); err != nil {
		return recommendations.TasteItem{}, err
	}
	item.Score = float8Pointer(score)
	if item.Genres == nil {
		item.Genres = []string{}
	}
	return item, nil
}

func scanRecommendationCandidate(row rowScanner) (recommendations.CandidateItem, error) {
	var candidate recommendations.CandidateItem
	var releaseYear pgtype.Int4
	var rating10 pgtype.Float8
	var communityScore pgtype.Int4
	var voteCount pgtype.Int4
	if err := row.Scan(
		&candidate.MediaType,
		&candidate.TMDBID,
		&candidate.Title,
		&releaseYear,
		&candidate.PosterPath,
		&candidate.BackdropPath,
		&candidate.GenreNames,
		&rating10,
		&communityScore,
		&voteCount,
	); err != nil {
		return recommendations.CandidateItem{}, err
	}
	candidate.ReleaseYear = int4Pointer(releaseYear)
	candidate.Rating10 = float8Pointer(rating10)
	candidate.CommunityScore100 = int4Pointer(communityScore)
	candidate.VoteCount = int4Pointer(voteCount)
	if candidate.GenreNames == nil {
		candidate.GenreNames = []string{}
	}
	return candidate, nil
}

func scanRecommendationCollaborativeCandidate(row rowScanner) (recommendations.CollaborativeCandidate, error) {
	var candidate recommendations.CollaborativeCandidate
	var item recommendations.CandidateItem
	var releaseYear pgtype.Int4
	var rating10 pgtype.Float8
	var communityScore pgtype.Int4
	var voteCount pgtype.Int4
	var similarity pgtype.Float8
	var coUsers pgtype.Int4
	if err := row.Scan(
		&item.MediaType,
		&item.TMDBID,
		&item.Title,
		&releaseYear,
		&item.PosterPath,
		&item.BackdropPath,
		&item.GenreNames,
		&rating10,
		&communityScore,
		&voteCount,
		&similarity,
		&coUsers,
	); err != nil {
		return recommendations.CollaborativeCandidate{}, err
	}
	item.ReleaseYear = int4Pointer(releaseYear)
	item.Rating10 = float8Pointer(rating10)
	item.CommunityScore100 = int4Pointer(communityScore)
	item.VoteCount = int4Pointer(voteCount)
	if item.GenreNames == nil {
		item.GenreNames = []string{}
	}
	candidate.Item = item
	if similarity.Valid {
		candidate.SimilarityScore = similarity.Float64
	}
	if coUsers.Valid {
		candidate.CoUserCount = int(coUsers.Int32)
	}
	return candidate, nil
}

func scanRecommendationSocialCandidate(row rowScanner) (recommendations.SocialCandidate, error) {
	candidate := recommendations.SocialCandidate{}
	var averageScore pgtype.Float8
	var lastInteractedAt pgtype.Timestamptz
	var sourceUserIDs []string
	var sourceUsernames []string
	var releaseYear pgtype.Int4
	var rating10 pgtype.Float8
	var communityScore pgtype.Int4
	var voteCount pgtype.Int4
	if err := row.Scan(
		&candidate.Item.MediaType,
		&candidate.Item.TMDBID,
		&candidate.Item.Title,
		&releaseYear,
		&candidate.Item.PosterPath,
		&candidate.Item.BackdropPath,
		&candidate.Item.GenreNames,
		&rating10,
		&communityScore,
		&voteCount,
		&averageScore,
		&candidate.AnyFavorite,
		&lastInteractedAt,
		&sourceUserIDs,
		&sourceUsernames,
	); err != nil {
		return recommendations.SocialCandidate{}, err
	}
	candidate.Item.ReleaseYear = int4Pointer(releaseYear)
	candidate.Item.Rating10 = float8Pointer(rating10)
	candidate.Item.CommunityScore100 = int4Pointer(communityScore)
	candidate.Item.VoteCount = int4Pointer(voteCount)
	candidate.AverageScore = float8Pointer(averageScore)
	candidate.LastInteractedAt = timePointer(lastInteractedAt)
	if candidate.Item.GenreNames == nil {
		candidate.Item.GenreNames = []string{}
	}
	for i, id := range sourceUserIDs {
		username := ""
		if i < len(sourceUsernames) {
			username = sourceUsernames[i]
		}
		candidate.Sources = append(candidate.Sources, recommendations.SocialSource{UserID: id, Username: username})
	}
	if candidate.Sources == nil {
		candidate.Sources = []recommendations.SocialSource{}
	}
	return candidate, nil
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

func scanLibraryEntry(row rowScanner) (library.Entry, error) {
	var entry library.Entry
	var favoritedAt pgtype.Timestamptz
	var startedAt pgtype.Timestamptz
	var completedAt pgtype.Timestamptz
	var lastInteractedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	var updatedAt pgtype.Timestamptz
	err := row.Scan(
		&entry.ID,
		&entry.UserID,
		&entry.MediaID,
		&entry.Status,
		&entry.Score,
		&entry.Favorite,
		&favoritedAt,
		&startedAt,
		&completedAt,
		&lastInteractedAt,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return library.Entry{}, err
	}
	entry.FavoritedAt = timePointer(favoritedAt)
	entry.StartedAt = timePointer(startedAt)
	entry.CompletedAt = timePointer(completedAt)
	if lastInteractedAt.Valid {
		entry.LastInteractedAt = lastInteractedAt.Time
	}
	if createdAt.Valid {
		entry.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		entry.UpdatedAt = updatedAt.Time
	}
	return entry, nil
}

func scanEpisodeProgress(row rowScanner) (library.EpisodeProgress, error) {
	var progress library.EpisodeProgress
	var firstWatchedAt pgtype.Timestamptz
	var lastWatchedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	var updatedAt pgtype.Timestamptz
	err := row.Scan(
		&progress.ID,
		&progress.LibraryEntryID,
		&progress.SeasonNumber,
		&progress.EpisodeNumber,
		&progress.Watched,
		&progress.WatchCount,
		&firstWatchedAt,
		&lastWatchedAt,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return library.EpisodeProgress{}, err
	}
	progress.FirstWatchedAt = timePointer(firstWatchedAt)
	progress.LastWatchedAt = timePointer(lastWatchedAt)
	if createdAt.Valid {
		progress.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		progress.UpdatedAt = updatedAt.Time
	}
	return progress, nil
}

func scanSeasonProgress(row rowScanner) (library.SeasonProgress, error) {
	var season library.SeasonProgress
	var firstWatchedAt pgtype.Timestamptz
	var lastWatchedAt pgtype.Timestamptz
	var startedAtOverride pgtype.Timestamptz
	var completedAtOverride pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	var updatedAt pgtype.Timestamptz
	var status *string
	err := row.Scan(
		&season.ID,
		&season.LibraryEntryID,
		&season.SeasonNumber,
		&season.WatchedEpisodeCount,
		&season.TotalEpisodeCount,
		&season.Completed,
		&season.LastWatchedEpisodeNumber,
		&firstWatchedAt,
		&lastWatchedAt,
		&startedAtOverride,
		&completedAtOverride,
		&status,
		&season.Score,
		&season.Rewatches,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return library.SeasonProgress{}, err
	}
	season.FirstWatchedAt = timePointer(firstWatchedAt)
	season.LastWatchedAt = timePointer(lastWatchedAt)
	season.StartedAtOverride = timePointer(startedAtOverride)
	season.CompletedAtOverride = timePointer(completedAtOverride)
	if status != nil {
		season.Status = *status
	}
	if createdAt.Valid {
		season.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		season.UpdatedAt = updatedAt.Time
	}
	return season, nil
}

func scanRewatchPass(row rowScanner) (library.RewatchPass, error) {
	var pass library.RewatchPass
	var startedAt pgtype.Timestamptz
	var completedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	var updatedAt pgtype.Timestamptz
	err := row.Scan(
		&pass.ID,
		&pass.LibraryEntryID,
		&pass.MediaType,
		&pass.Scope,
		&pass.SeasonNumber,
		&pass.Status,
		&startedAt,
		&completedAt,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return library.RewatchPass{}, err
	}
	if startedAt.Valid {
		pass.StartedAt = startedAt.Time
	}
	pass.CompletedAt = timePointer(completedAt)
	if createdAt.Valid {
		pass.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		pass.UpdatedAt = updatedAt.Time
	}
	return pass, nil
}

func scanRewatchEpisodeProgress(row rowScanner) (library.RewatchEpisodeProgress, error) {
	var progress library.RewatchEpisodeProgress
	var watchedAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	var updatedAt pgtype.Timestamptz
	err := row.Scan(
		&progress.ID,
		&progress.RewatchPassID,
		&progress.SeasonNumber,
		&progress.EpisodeNumber,
		&progress.Watched,
		&watchedAt,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return library.RewatchEpisodeProgress{}, err
	}
	progress.WatchedAt = timePointer(watchedAt)
	if createdAt.Valid {
		progress.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		progress.UpdatedAt = updatedAt.Time
	}
	return progress, nil
}

func scanReviewUser(row rowScanner) (reviews.User, error) {
	var user reviews.User
	err := row.Scan(
		&user.ID,
		&user.Username,
		&user.AvatarURL,
		&user.Role,
		&user.IsActive,
	)
	if err != nil {
		return reviews.User{}, err
	}
	return user, nil
}

func scanReview(row rowScanner) (reviews.Review, error) {
	var review reviews.Review
	var createdAt pgtype.Timestamptz
	var updatedAt pgtype.Timestamptz
	err := row.Scan(
		&review.ID,
		&review.UserID,
		&review.MediaID,
		&review.TargetType,
		&review.SeasonNumber,
		&review.EpisodeNumber,
		&review.Sentiment,
		&review.Body,
		&createdAt,
		&updatedAt,
		&review.Visibility,
	)
	if err != nil {
		return reviews.Review{}, err
	}
	if createdAt.Valid {
		review.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		review.UpdatedAt = updatedAt.Time
	}
	if review.Visibility == "" {
		review.Visibility = "public"
	}
	return review, nil
}

func scanReviews(rows pgx.Rows) ([]reviews.Review, error) {
	reviewsList := []reviews.Review{}
	for rows.Next() {
		review, err := scanReview(rows)
		if err != nil {
			return nil, err
		}
		reviewsList = append(reviewsList, review)
	}
	return reviewsList, rows.Err()
}

func reviewSelectSQL() string {
	return `
		select r.id::text, r.user_id::text, r.media_id::text, r.target_type,
			r.season_number, r.episode_number, r.sentiment, r.body,
			r.created_at, r.updated_at, coalesce(r.visibility::text, 'public') as visibility
		from public.reviews r
	`
}

func timePointer(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	t := value.Time
	return &t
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

func nullableString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func nullableTime(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	return &value
}

func defaultString(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func pointerString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func feedParentTitle(variant string, title *string) *string {
	if variant != "specials" || title == nil {
		return nil
	}
	const suffix = ": Specials"
	if !strings.HasSuffix(*title, suffix) {
		return nil
	}
	parent := strings.TrimSuffix(*title, suffix)
	return &parent
}

func adminReportFilter(status *string, targetType *string) (string, []any) {
	where := "where 1 = 1"
	args := []any{}
	if status != nil {
		args = append(args, *status)
		where += " and r.status = $" + strconv.Itoa(len(args))
	}
	if targetType != nil {
		args = append(args, *targetType)
		where += " and r.target_type = $" + strconv.Itoa(len(args))
	}
	return where, args
}

func adminAuditFilter(actionType *string, targetType *string) (string, []any) {
	where := "where 1 = 1"
	args := []any{}
	if actionType != nil {
		args = append(args, *actionType)
		where += " and a.action_type = $" + strconv.Itoa(len(args))
	}
	if targetType != nil {
		args = append(args, *targetType)
		where += " and a.target_type = $" + strconv.Itoa(len(args))
	}
	return where, args
}

func adminStatsWindowClause(column string, window admin.StatsWindow) string {
	switch window.Period {
	case "365d":
		return " and " + column + " >= now() - interval '365 days' "
	case "30d":
		return " and " + column + " >= now() - interval '30 days' "
	case "7d":
		return " and " + column + " >= now() - interval '7 days' "
	default:
		return ""
	}
}

func activeDeletedStatus(deletedAt pgtype.Timestamptz) string {
	if deletedAt.Valid {
		return "deleted"
	}
	return "active"
}

func reviewReportTitle(mediaTitle string, reviewTargetType *string, seasonNumber *int, episodeNumber *int) string {
	if reviewTargetType != nil && *reviewTargetType == "episode" && seasonNumber != nil && episodeNumber != nil {
		return "Episode review of " + mediaTitle + " S" + strconv.Itoa(*seasonNumber) + "E" + strconv.Itoa(*episodeNumber)
	}
	if reviewTargetType != nil && *reviewTargetType == "season" && seasonNumber != nil {
		return "Season review of " + mediaTitle + " S" + strconv.Itoa(*seasonNumber)
	}
	return "Review of " + mediaTitle
}

func commentReportTitle(commentTargetType string, mediaTitle string) string {
	targetLabel := "post"
	if commentTargetType == "review" {
		targetLabel = "review"
	}
	if mediaTitle == "" {
		return "Comment on " + targetLabel
	}
	return "Comment on " + targetLabel + " about " + mediaTitle
}

func commentReportURL(commentTargetType string, postID *string, reviewID *string, commentID string) *string {
	if commentTargetType == "review" && reviewID != nil {
		return stringPtr("/reviews/" + *reviewID + "#comment-" + commentID)
	}
	if postID != nil {
		return stringPtr("/posts/" + *postID + "#comment-" + commentID)
	}
	return nil
}

func stringPtr(value string) *string {
	return &value
}

func recommendationMetadataJSON(item recommendations.CacheItem) (string, error) {
	if item.Metadata != nil {
		bytes, err := json.Marshal(item.Metadata)
		if err != nil {
			return "", err
		}
		return string(bytes), nil
	}
	metadata := map[string]any{}
	if item.Response.ReasonCode != nil {
		metadata["reasonCode"] = *item.Response.ReasonCode
	}
	if len(item.Response.SourceTypes) > 0 {
		metadata["sourceTypes"] = item.Response.SourceTypes
	}
	if item.Response.Exploration {
		metadata["exploration"] = item.Response.Exploration
	}
	bytes, err := json.Marshal(metadata)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

func recommendationMediaKey(mediaType string, tmdbID int64) string {
	return mediaType + ":" + strconv.FormatInt(tmdbID, 10)
}

func int4Pointer(value pgtype.Int4) *int {
	if !value.Valid {
		return nil
	}
	converted := int(value.Int32)
	return &converted
}

func float8Pointer(value pgtype.Float8) *float64 {
	if !value.Valid {
		return nil
	}
	converted := value.Float64
	return &converted
}

func intPointerValue(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func mapCreateUserError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "users_email_lower_unique_idx":
			return httpapi.NewHTTPError(409, "Email is already in use")
		case "users_username_lower_unique_idx":
			return httpapi.NewHTTPError(409, "Username is already taken")
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return err
}
