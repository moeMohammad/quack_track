package postgres

import (
	"context"
	"encoding/json"
	"maps"
	"quacktrack/backend/internal/recommendations"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *Store) FindRecommendationRun(ctx context.Context, userID string) (recommendations.CachedRun, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select generated_at, expires_at, taste_fingerprint, follow_fingerprint
		from public.recommendation_cache_runs
		where user_id = $1::uuid
	`, userID)
	var run recommendations.CachedRun
	err := row.Scan(&run.GeneratedAt, &run.ExpiresAt, &run.TasteFingerprint, &run.FollowFingerprint)
	return found(run, err)
}

func (s *Store) FindAllRecommendationItems(ctx context.Context, userID string) ([]recommendations.RecommendationItem, []recommendations.RecommendationItem, error) {
	rows, err := s.pool.Query(ctx, `
		select section, media_type::text as media_type, tmdb_id, title, release_year, poster_path, backdrop_path,
			genre_names, rating_10::float8, community_score_100, vote_count, reason,
			metadata ->> 'reasonCode' as reason_code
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

// LoadRecentRecommendationEvents caps only impressions: every Browse visit logs
// a page of them, which would otherwise push out the user's rejections.
func (s *Store) LoadRecentRecommendationEvents(ctx context.Context, userID string, since time.Time) ([]recommendations.RecommendationEventSignal, error) {
	rows, err := s.pool.Query(ctx, `
		select event_type, media_type::text as media_type, tmdb_id, created_at
		from public.recommendation_events
		where user_id = $1::uuid
			and created_at >= $2
			and event_type <> 'impression'
		union all
		(
			select event_type, media_type::text, tmdb_id, created_at
			from public.recommendation_events
			where user_id = $1::uuid
				and created_at >= $2
				and event_type = 'impression'
			order by created_at desc, id desc
			limit 500
		)
	`, userID, since)
	return collect(rows, err, scanRecommendationEventSignal)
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
		if err := rows.Scan(&key.MediaType, &key.TMDBID, &item.Genres, &item.Status, &item.Score, &item.Favorite); err != nil {
			return nil, nil, err
		}
		tasteItems = append(tasteItems, item)
		libraryKeys = append(libraryKeys, key)
	}
	return tasteItems, libraryKeys, rows.Err()
}

// recommendationCandidateColumns lists the columns scanRecommendationCandidate reads.
const recommendationCandidateColumns = `m.media_type::text as media_type,
			m.tmdb_id,
			m.title,
			m.release_year,
			m.poster_path,
			m.backdrop_path,
			coalesce(m.genres, array[]::text[]) as genre_names,
			m.rating_10::float8,
			case when m.rating_10 is null then null else round(m.rating_10 * 10)::integer end as community_score_100,
			m.vote_count`

func (s *Store) LoadRecommendationCatalogCandidates(ctx context.Context, limit int) ([]recommendations.CandidateItem, error) {
	rows, err := s.pool.Query(ctx, `
		select `+recommendationCandidateColumns+`
		from public.media m
		where m.media_variant = 'main'::public.media_variant
			and m.is_adult = false
		order by coalesce(m.vote_count, 0) desc,
			coalesce(m.rating_10, 0) desc,
			m.updated_at desc,
			m.id desc
		limit $1
	`, limit*4)
	return collect(rows, err, func(row pgx.Row) (recommendations.CandidateItem, error) {
		return scanRecommendationCandidate(row)
	})
}

func (s *Store) LoadRecommendationGenreCandidates(ctx context.Context, genres []string, limit int) ([]recommendations.CandidateItem, error) {
	rows, err := s.pool.Query(ctx, `
		select `+recommendationCandidateColumns+`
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
	return collect(rows, err, func(row pgx.Row) (recommendations.CandidateItem, error) {
		return scanRecommendationCandidate(row)
	})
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
		select `+recommendationCandidateColumns+`,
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
			and m.media_type::text || ':' || m.tmdb_id <> all($4::text[])
		group by m.id, m.media_type, m.tmdb_id, m.title, m.release_year,
			m.poster_path, m.backdrop_path, m.genres, m.rating_10, m.vote_count
		order by max(rin.similarity_score) desc,
			max(rin.co_user_count) desc,
			coalesce(m.vote_count, 0) desc
		limit $3
	`, mediaTypes, tmdbIDs, limit, slices.AppendSeq([]string{}, maps.Keys(excluded)))
	return collect(rows, err, scanRecommendationCollaborativeCandidate)
}

func (s *Store) RecommendationGlobalAverageRating(ctx context.Context) (float64, error) {
	var average float64
	err := s.pool.QueryRow(ctx, `
		select coalesce(avg(rating_10), 7.0)::double precision
		from public.media
		where rating_10 is not null
			and media_variant = 'main'::public.media_variant
	`).Scan(&average)
	return average, err
}

func (s *Store) LoadRecommendationSocialCandidates(ctx context.Context, userID string) ([]recommendations.SocialCandidate, error) {
	rows, err := s.pool.Query(ctx, `
		select `+recommendationCandidateColumns+`,
			avg(le.score)::float8 as average_score,
			bool_or(le.is_favorite) as any_favorite,
			max(le.last_interacted_at) as last_interacted_at,
			array_agg(u.username order by le.last_interacted_at desc) as source_usernames
		from public.follows f
		join public.library_entries le on le.user_id = f.followee_id
		join public.users u on u.id = le.user_id
		join public.media m on m.id = le.media_id
		where f.follower_id = $1::uuid
			and u.is_active = true
			and m.media_variant = 'main'::public.media_variant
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
	return collect(rows, err, scanRecommendationSocialCandidate)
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

	// The run row goes first so that concurrent rebuilds for one user wait here
	// and then delete the items the earlier one saved.
	var batch pgx.Batch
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
	batch.Queue(`
		delete from public.recommendation_cache_items
		where user_id = $1::uuid
	`, userID)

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
			metadata, err := json.Marshal(item.Metadata)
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
			sourceCounts[i] = item.SourceCount
			metadatas[i] = string(metadata)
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

	if err := tx.SendBatch(ctx, &batch).Close(); err != nil {
		return err
	}
	return tx.Commit(ctx)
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

func scanSectionedRecommendationItem(row pgx.Row) (string, recommendations.RecommendationItem, error) {
	var section string
	var item recommendations.RecommendationItem
	if err := row.Scan(
		&section,
		&item.MediaType,
		&item.ID,
		&item.Title,
		&item.ReleaseYear,
		&item.PosterPath,
		&item.BackdropPath,
		&item.GenreNames,
		&item.Rating10,
		&item.CommunityScore100,
		&item.VoteCount,
		&item.Reason,
		&item.ReasonCode,
	); err != nil {
		return "", recommendations.RecommendationItem{}, err
	}
	return section, item, nil
}

func scanRecommendationEventSignal(row pgx.Row) (recommendations.RecommendationEventSignal, error) {
	var event recommendations.RecommendationEventSignal
	if err := row.Scan(
		&event.EventType,
		&event.MediaType,
		&event.TMDBID,
		&event.CreatedAt,
	); err != nil {
		return recommendations.RecommendationEventSignal{}, err
	}
	return event, nil
}

// scanRecommendationCandidate reads the shared candidate columns; extra receives
// any columns the query selects after them.
func scanRecommendationCandidate(row pgx.Row, extra ...any) (recommendations.CandidateItem, error) {
	var candidate recommendations.CandidateItem
	dest := append([]any{
		&candidate.MediaType,
		&candidate.TMDBID,
		&candidate.Title,
		&candidate.ReleaseYear,
		&candidate.PosterPath,
		&candidate.BackdropPath,
		&candidate.GenreNames,
		&candidate.Rating10,
		&candidate.CommunityScore100,
		&candidate.VoteCount,
	}, extra...)
	if err := row.Scan(dest...); err != nil {
		return recommendations.CandidateItem{}, err
	}
	return candidate, nil
}

func scanRecommendationCollaborativeCandidate(row pgx.Row) (recommendations.CollaborativeCandidate, error) {
	var candidate recommendations.CollaborativeCandidate
	var err error
	candidate.Item, err = scanRecommendationCandidate(row, &candidate.SimilarityScore, &candidate.CoUserCount)
	return candidate, err
}

func scanRecommendationSocialCandidate(row pgx.Row) (recommendations.SocialCandidate, error) {
	candidate := recommendations.SocialCandidate{}
	var sourceUsernames []string
	item, err := scanRecommendationCandidate(row,
		&candidate.AverageScore,
		&candidate.AnyFavorite,
		&candidate.LastInteractedAt,
		&sourceUsernames,
	)
	if err != nil {
		return recommendations.SocialCandidate{}, err
	}
	candidate.Item = item
	for _, username := range sourceUsernames {
		candidate.Sources = append(candidate.Sources, recommendations.SocialSource{Username: username})
	}
	return candidate, nil
}
