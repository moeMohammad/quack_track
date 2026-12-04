package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"quacktrack/backend/internal/recommendations"
	"strconv"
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

func (s *Store) FindAllRecommendationItems(ctx context.Context, userID string) ([]recommendations.RecommendationItem, []recommendations.RecommendationItem, error) {
	rows, err := s.pool.Query(ctx, `
		select section, media_type::text as media_type, tmdb_id, title, release_year, poster_path, backdrop_path,
			genre_names, rating_10::float8, community_score_100, vote_count, reason, source_count,
			metadata ->> 'reasonCode' as reason_code,
			coalesce(array(select jsonb_array_elements_text(metadata -> 'sourceTypes')), array[]::text[]) as source_types,
			coalesce((metadata ->> 'exploration')::boolean, false) as exploration
		from public.recommendation_cache_items
		where user_id = $1::uuid
		order by section asc, rank asc
	`, userID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	personal := []recommendations.RecommendationItem{}
	social := []recommendations.RecommendationItem{}
	for rows.Next() {
		section, item, err := scanSectionedRecommendationItem(rows)
		if err != nil {
			return nil, nil, err
		}
		switch section {
		case "personal":
			personal = append(personal, item)
		case "followed_watched":
			social = append(social, item)
		}
	}
	return personal, social, rows.Err()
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

func (s *Store) LoadRecommendationTasteAndLibrary(ctx context.Context, userID string) ([]recommendations.TasteItem, []recommendations.MediaKey, error) {
	rows, err := s.pool.Query(ctx, `
		select m.media_type::text as media_type,
			m.tmdb_id,
			coalesce(m.genres, array[]::text[]) as genres,
			le.status::text as status,
			le.score::float8,
			le.is_favorite
		from public.library_entries le
		join public.media m on m.id = le.media_id
		where le.user_id = $1::uuid
	`, userID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	tasteItems := []recommendations.TasteItem{}
	libraryKeys := []recommendations.MediaKey{}
	for rows.Next() {
		var key recommendations.MediaKey
		var item recommendations.TasteItem
		var score pgtype.Float8
		if err := rows.Scan(&key.MediaType, &key.TMDBID, &item.Genres, &item.Status, &score, &item.Favorite); err != nil {
			return nil, nil, err
		}
		item.Score = float8Pointer(score)
		if item.Genres == nil {
			item.Genres = []string{}
		}
		tasteItems = append(tasteItems, item)
		libraryKeys = append(libraryKeys, key)
	}
	return tasteItems, libraryKeys, rows.Err()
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
			and m.is_adult = false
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
			and m.is_adult = false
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
	mediaTypes := make([]string, len(seedKeys))
	tmdbIDs := make([]int64, len(seedKeys))
	for index, key := range seedKeys {
		mediaTypes[index] = key.MediaType
		tmdbIDs[index] = key.TMDBID
	}
	rows, err := s.pool.Query(ctx, `
		with seed(media_type, tmdb_id) as (
			select s_type::public.media_type, s_id
			from unnest($1::text[], $2::bigint[]) as t(s_type, s_id)
		)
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
			and m.is_adult = false
		group by m.id, m.media_type, m.tmdb_id, m.title, m.release_year,
			m.poster_path, m.backdrop_path, m.genres, m.rating_10, m.vote_count
		order by max(rin.similarity_score) desc,
			max(rin.co_user_count) desc,
			coalesce(m.vote_count, 0) desc
		limit $3
	`, mediaTypes, tmdbIDs, limit*4)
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
		select count(f.followee_id)::text || ':'
			|| coalesce(greatest(max(f.created_at), max(le.max_updated_at))::text, 'never')
		from public.follows f
		left join lateral (
			select max(le.updated_at) as max_updated_at
			from public.library_entries le
			where le.user_id = f.followee_id
		) le on true
		where f.follower_id = $1::uuid
	`, userID).Scan(&fingerprint)
	return fingerprint, err
}

func (s *Store) RefreshRecommendationItemNeighbors(ctx context.Context) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	if _, err := tx.Exec(ctx, `set local statement_timeout = '120s'`); err != nil {
		return 0, err
	}
	var count int
	if err := tx.QueryRow(ctx, `select public.refresh_recommendation_item_neighbors()`).Scan(&count); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) ReplaceRecommendationCache(ctx context.Context, userID string, generatedAt time.Time, expiresAt time.Time, tasteFingerprint string, followFingerprint string, items []recommendations.CacheItem) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var batch pgx.Batch
	batch.Queue(`
		delete from public.recommendation_cache_items
		where user_id = $1::uuid
	`, userID)
	batch.Queue(`
		insert into public.recommendation_cache_runs
			(user_id, generated_at, expires_at, taste_fingerprint, follow_fingerprint)
		values ($1::uuid, $2, $3, $4, $5)
		on conflict (user_id) do update set
			generated_at = excluded.generated_at,
			expires_at = excluded.expires_at,
			taste_fingerprint = excluded.taste_fingerprint,
			follow_fingerprint = excluded.follow_fingerprint
	`, userID, generatedAt, expiresAt, tasteFingerprint, followFingerprint)

	if len(items) > 0 {
		sections := make([]string, len(items))
		ranks := make([]int, len(items))
		mediaTypes := make([]string, len(items))
		tmdbIDs := make([]int64, len(items))
		titles := make([]string, len(items))
		releaseYears := make([]*int, len(items))
		posterPaths := make([]*string, len(items))
		backdropPaths := make([]*string, len(items))
		genresJSON := make([]string, len(items))
		ratings := make([]*float64, len(items))
		communityScores := make([]*int, len(items))
		voteCounts := make([]*int, len(items))
		scores := make([]float64, len(items))
		reasons := make([]string, len(items))
		sourceCounts := make([]int, len(items))
		metadatas := make([]string, len(items))

		for i, item := range items {
			metadata, err := recommendationMetadataJSON(item)
			if err != nil {
				return err
			}
			genreNames := item.Response.GenreNames
			if genreNames == nil {
				genreNames = []string{}
			}
			genreBytes, err := json.Marshal(genreNames)
			if err != nil {
				return err
			}
			response := item.Response
			sections[i] = item.Section
			ranks[i] = item.Rank
			mediaTypes[i] = response.MediaType
			tmdbIDs[i] = int64(response.ID)
			titles[i] = response.Title
			releaseYears[i] = response.ReleaseYear
			posterPaths[i] = response.PosterPath
			backdropPaths[i] = response.BackdropPath
			genresJSON[i] = string(genreBytes)
			ratings[i] = response.Rating10
			communityScores[i] = response.CommunityScore100
			voteCounts[i] = response.VoteCount
			scores[i] = item.Score
			reasons[i] = response.Reason
			sourceCounts[i] = response.SourceCount
			metadatas[i] = metadata
		}

		batch.Queue(`
			insert into public.recommendation_cache_items (
				user_id, section, rank,
				media_type, tmdb_id, title, release_year, poster_path, backdrop_path,
				genre_names, rating_10, community_score_100, vote_count,
				score, reason, source_count, metadata
			)
			select
				$1::uuid,
				u.section,
				u.rank,
				u.media_type::public.media_type,
				u.tmdb_id,
				u.title,
				u.release_year,
				u.poster_path,
				u.backdrop_path,
				coalesce(array(select jsonb_array_elements_text(u.genres_json::jsonb)), array[]::text[]),
				u.rating_10,
				u.community_score_100,
				u.vote_count,
				u.score,
				u.reason,
				u.source_count,
				u.metadata::jsonb
			from unnest(
				$2::text[], $3::int[], $4::text[], $5::bigint[], $6::text[],
				$7::int[], $8::text[], $9::text[], $10::text[], $11::float8[],
				$12::int[], $13::int[], $14::float8[], $15::text[], $16::int[], $17::text[]
			) as u(
				section, rank, media_type, tmdb_id, title,
				release_year, poster_path, backdrop_path, genres_json, rating_10,
				community_score_100, vote_count, score, reason, source_count, metadata
			)
		`, userID, sections, ranks, mediaTypes, tmdbIDs, titles,
			releaseYears, posterPaths, backdropPaths, genresJSON, ratings,
			communityScores, voteCounts, scores, reasons, sourceCounts, metadatas)
	}

	br := tx.SendBatch(ctx, &batch)
	totalStmts := 2
	if len(items) > 0 {
		totalStmts = 3
	}
	for i := 0; i < totalStmts; i++ {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return err
		}
	}
	if err := br.Close(); err != nil {
		return err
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

func (s *Store) SaveRecommendationEventsBatch(ctx context.Context, userID string, events []recommendations.RecommendationEvent) error {
	if len(events) == 0 {
		return nil
	}
	eventTypes := make([]string, len(events))
	mediaTypes := make([]string, len(events))
	mediaVariants := make([]string, len(events))
	tmdbIDs := make([]int64, len(events))
	sections := make([]*string, len(events))
	ranks := make([]*int, len(events))
	reasonCodes := make([]*string, len(events))
	requestIDs := make([]*string, len(events))
	metadatas := make([]string, len(events))

	for i, event := range events {
		metadata, err := json.Marshal(event.Metadata)
		if err != nil {
			return err
		}
		eventTypes[i] = event.EventType
		mediaTypes[i] = event.MediaType
		mediaVariants[i] = event.MediaVariant
		tmdbIDs[i] = event.TMDBID
		sections[i] = event.Section
		ranks[i] = event.Rank
		reasonCodes[i] = event.ReasonCode
		requestIDs[i] = event.RequestID
		metadatas[i] = string(metadata)
	}

	_, err := s.pool.Exec(ctx, `
		insert into public.recommendation_events (
			user_id, event_type, media_type, media_variant, tmdb_id,
			section, rank, reason_code, request_id, metadata
		)
		select
			$1::uuid,
			u.event_type,
			u.media_type::public.media_type,
			u.media_variant::public.media_variant,
			u.tmdb_id,
			u.section,
			u.rank,
			u.reason_code,
			u.request_id::uuid,
			u.metadata::jsonb
		from unnest(
			$2::text[], $3::text[], $4::text[], $5::bigint[],
			$6::text[], $7::int[], $8::text[], $9::text[], $10::text[]
		) as u(
			event_type, media_type, media_variant, tmdb_id,
			section, rank, reason_code, request_id, metadata
		)
		where not (
			u.event_type = 'impression'
			and u.request_id is not null
			and u.rank is not null
			and exists (
				select 1
				from public.recommendation_events existing
				where existing.user_id = $1::uuid
					and existing.event_type = 'impression'
					and existing.request_id = u.request_id::uuid
					and existing.media_type = u.media_type::public.media_type
					and existing.media_variant = u.media_variant::public.media_variant
					and existing.tmdb_id = u.tmdb_id
					and existing.rank = u.rank
			)
		)
	`, userID, eventTypes, mediaTypes, mediaVariants, tmdbIDs, sections, ranks, reasonCodes, requestIDs, metadatas)
	return err
}

func scanSectionedRecommendationItem(row rowScanner) (string, recommendations.RecommendationItem, error) {
	var section string
	var item recommendations.RecommendationItem
	var tmdbID int64
	var releaseYear pgtype.Int4
	var rating10 pgtype.Float8
	var communityScore pgtype.Int4
	var voteCount pgtype.Int4
	if err := row.Scan(
		&section,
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
		return "", recommendations.RecommendationItem{}, err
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
	return section, item, nil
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
