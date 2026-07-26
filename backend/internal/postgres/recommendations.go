package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"quacktrack/backend/internal/recommendations"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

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
