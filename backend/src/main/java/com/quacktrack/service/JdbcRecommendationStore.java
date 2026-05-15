package com.quacktrack.service;

import com.quacktrack.dto.response.RecommendationItemResponse;
import java.sql.Array;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Component;
import org.springframework.transaction.annotation.Transactional;

@Component
class JdbcRecommendationStore implements RecommendationStore {

    private final JdbcTemplate jdbc;

    JdbcRecommendationStore(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    @Override
    public Optional<CachedRecommendationRun> findRun(UUID userId) {
        return jdbc.query("""
                select generated_at, expires_at, taste_fingerprint, follow_fingerprint
                from public.recommendation_cache_runs
                where user_id = ?
                """, rs -> {
                    if (!rs.next()) {
                        return Optional.empty();
                    }
                    return Optional.of(new CachedRecommendationRun(
                            offset(rs, "generated_at"),
                            offset(rs, "expires_at"),
                            rs.getString("taste_fingerprint"),
                            rs.getString("follow_fingerprint")
                    ));
                }, userId);
    }

    @Override
    public List<RecommendationItemResponse> findItems(UUID userId, String section) {
        return jdbc.query("""
                select media_type::text as media_type, tmdb_id, title, release_year, poster_path, backdrop_path,
                       genre_names, rating_10, community_score_100, vote_count, reason, source_count,
                       metadata ->> 'reasonCode' as reason_code,
                       coalesce(
                         array(select jsonb_array_elements_text(metadata -> 'sourceTypes')),
                         array[]::text[]
                       ) as source_types,
                       coalesce((metadata ->> 'exploration')::boolean, false) as exploration
                from public.recommendation_cache_items
                where user_id = ? and section = ?
                order by rank asc
                """, (rs, rowNum) -> itemResponse(rs), userId, section);
    }

    @Override
    public List<TasteItem> loadTasteItems(UUID userId) {
        return jdbc.query("""
                select coalesce(m.genres, array[]::text[]) as genres,
                       le.status::text as status,
                       le.score,
                       le.is_favorite
                from public.library_entries le
                join public.media m on m.id = le.media_id
                where le.user_id = ?
                """, (rs, rowNum) -> new TasteItem(
                textArray(rs, "genres"),
                rs.getString("status"),
                nullableDouble(rs, "score"),
                rs.getBoolean("is_favorite")
        ), userId);
    }

    @Override
    public Set<MediaKey> loadViewerLibraryKeys(UUID userId) {
        return new LinkedHashSet<>(jdbc.query("""
                select m.media_type::text as media_type, m.tmdb_id
                from public.library_entries le
                join public.media m on m.id = le.media_id
                where le.user_id = ?
                """, (rs, rowNum) -> new MediaKey(rs.getString("media_type"), rs.getLong("tmdb_id")), userId));
    }

    @Override
    public List<SocialCandidate> loadSocialCandidates(UUID userId) {
        return jdbc.query("""
                select
                  m.media_type::text as media_type,
                  m.tmdb_id,
                  m.title,
                  m.release_year,
                  m.poster_path,
                  m.backdrop_path,
                  coalesce(m.genres, array[]::text[]) as genre_names,
                  m.rating_10,
                  case when m.rating_10 is null then null else round(m.rating_10 * 10)::integer end as community_score_100,
                  m.vote_count,
                  avg(le.score) as average_score,
                  bool_or(le.is_favorite) as any_favorite,
                  max(le.last_interacted_at) as last_interacted_at,
                  array_agg(u.id order by le.last_interacted_at desc) as source_user_ids,
                  array_agg(u.username order by le.last_interacted_at desc) as source_usernames
                from public.follows f
                join public.library_entries le on le.user_id = f.followee_id
                join public.users u on u.id = le.user_id
                join public.media m on m.id = le.media_id
                where f.follower_id = ?
                  and u.is_active = true
                  and (
                    le.status = 'completed'::public.library_status
                    or le.is_favorite = true
                    or le.score >= 7
                  )
                group by m.id, m.media_type, m.tmdb_id, m.title, m.release_year, m.poster_path,
                         m.backdrop_path, m.genres, m.rating_10, m.vote_count
                limit 100
                """, (rs, rowNum) -> new SocialCandidate(
                new CandidateItem(
                        rs.getString("media_type"),
                        rs.getLong("tmdb_id"),
                        rs.getString("title"),
                        nullableInteger(rs, "release_year"),
                        rs.getString("poster_path"),
                        rs.getString("backdrop_path"),
                        textArray(rs, "genre_names"),
                        nullableDouble(rs, "rating_10"),
                        nullableInteger(rs, "community_score_100"),
                        nullableInteger(rs, "vote_count")
                ),
                socialSources(rs),
                nullableDouble(rs, "average_score"),
                rs.getBoolean("any_favorite"),
                offset(rs, "last_interacted_at")
        ), userId);
    }

    @Override
    public List<CandidateItem> loadLocalCatalogCandidates(Set<MediaKey> excluded, int limit) {
        int fetchLimit = Math.max(limit * 4, limit);
        return jdbc.query("""
                select m.media_type::text as media_type,
                       m.tmdb_id,
                       m.title,
                       m.release_year,
                       m.poster_path,
                       m.backdrop_path,
                       coalesce(m.genres, array[]::text[]) as genre_names,
                       m.rating_10,
                       case when m.rating_10 is null then null else round(m.rating_10 * 10)::integer end as community_score_100,
                       m.vote_count
                from public.media m
                where m.media_variant = 'main'::public.media_variant
                  and coalesce(m.is_adult, false) = false
                order by coalesce(m.vote_count, 0) desc,
                         coalesce(m.rating_10, 0) desc,
                         m.updated_at desc,
                         m.id desc
                limit ?
                """, (rs, rowNum) -> candidateItem(rs), fetchLimit).stream()
                .filter(candidate -> !excluded.contains(candidate.key()))
                .limit(limit)
                .toList();
    }

    @Override
    public List<CollaborativeCandidate> loadCollaborativeCandidates(
            List<MediaKey> seedKeys,
            Set<MediaKey> excluded,
            int limit
    ) {
        if (seedKeys.isEmpty() || limit <= 0) {
            return List.of();
        }
        String valuesSql = String.join(", ", java.util.Collections.nCopies(seedKeys.size(), "(?::public.media_type, ?)"));
        List<Object> args = new ArrayList<>();
        seedKeys.forEach(key -> {
            args.add(key.mediaType());
            args.add(key.tmdbId());
        });
        args.add(Math.max(limit * 4, limit));
        return jdbc.query("""
                with seed(media_type, tmdb_id) as (values %s)
                select m.media_type::text as media_type,
                       m.tmdb_id,
                       m.title,
                       m.release_year,
                       m.poster_path,
                       m.backdrop_path,
                       coalesce(m.genres, array[]::text[]) as genre_names,
                       m.rating_10,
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
                limit ?
                """.formatted(valuesSql), (rs, rowNum) -> new CollaborativeCandidate(
                candidateItem(rs),
                nullableDouble(rs, "similarity_score") == null ? 0.0 : nullableDouble(rs, "similarity_score"),
                nullableInteger(rs, "co_user_count") == null ? 0 : nullableInteger(rs, "co_user_count")
        ), args.toArray()).stream()
                .filter(candidate -> !excluded.contains(candidate.item().key()))
                .limit(limit)
                .toList();
    }

    @Override
    public List<RecommendationEventSignal> loadRecentRecommendationEvents(UUID userId, OffsetDateTime since) {
        return jdbc.query("""
                select event_type,
                       media_type::text as media_type,
                       tmdb_id,
                       section,
                       rank,
                       reason_code,
                       created_at
                from public.recommendation_events
                where user_id = ?
                  and created_at >= ?
                order by created_at desc, id desc
                limit 500
                """, (rs, rowNum) -> new RecommendationEventSignal(
                rs.getString("event_type"),
                new MediaKey(rs.getString("media_type"), rs.getLong("tmdb_id")),
                rs.getString("section"),
                nullableInteger(rs, "rank"),
                rs.getString("reason_code"),
                offset(rs, "created_at")
        ), userId, Timestamp.from(since.toInstant()));
    }

    @Override
    public double globalAverageRating() {
        Double average = jdbc.queryForObject("""
                select coalesce(avg(rating_10), 7.0)::double precision
                from public.media
                where rating_10 is not null
                  and media_variant = 'main'::public.media_variant
                """, Double.class);
        return average == null ? 7.0 : average;
    }

    @Override
    public boolean duplicateRecommendationEventExists(UUID userId, RecommendationFeedbackEvent event) {
        Boolean exists = jdbc.queryForObject("""
                select exists (
                  select 1
                  from public.recommendation_events
                  where user_id = ?
                    and event_type = 'impression'
                    and request_id = ?
                    and media_type = ?::public.media_type
                    and media_variant = ?::public.media_variant
                    and tmdb_id = ?
                    and rank = ?
                )
                """, Boolean.class,
                userId,
                event.requestId(),
                event.mediaType(),
                event.mediaVariant() == null ? "main" : event.mediaVariant(),
                event.tmdbId(),
                event.rank()
        );
        return Boolean.TRUE.equals(exists);
    }

    @Override
    public void saveRecommendationEvent(UUID userId, RecommendationFeedbackEvent rawEvent) {
        RecommendationFeedbackEvent event = RecommendationFeedbackService.normalize(rawEvent);
        jdbc.update("""
                insert into public.recommendation_events (
                    user_id, event_type, media_type, media_variant, tmdb_id,
                    section, rank, reason_code, request_id, metadata
                )
                values (?, ?, ?::public.media_type, ?::public.media_variant, ?, ?, ?, ?, ?, '{}'::jsonb)
                """,
                userId,
                event.eventType(),
                event.mediaType(),
                event.mediaVariant(),
                event.tmdbId(),
                event.section(),
                event.rank(),
                event.reasonCode(),
                event.requestId()
        );
    }

    @Override
    public String tasteFingerprint(UUID userId) {
        return jdbc.queryForObject("""
                select count(*)::text || ':' || coalesce(max(updated_at)::text, 'never')
                from public.library_entries
                where user_id = ?
                """, String.class, userId);
    }

    @Override
    public String followFingerprint(UUID userId) {
        return jdbc.queryForObject("""
                select count(distinct f.followee_id)::text || ':'
                       || coalesce(greatest(max(f.created_at), max(le.updated_at))::text, 'never')
                from public.follows f
                left join public.library_entries le on le.user_id = f.followee_id
                where f.follower_id = ?
                """, String.class, userId);
    }

    @Override
    @Transactional
    public void replaceCache(
            UUID userId,
            OffsetDateTime generatedAt,
            OffsetDateTime expiresAt,
            String tasteFingerprint,
            String followFingerprint,
            List<CacheRecommendationItem> items
    ) {
        jdbc.update("delete from public.recommendation_cache_items where user_id = ?", userId);
        jdbc.update("""
                insert into public.recommendation_cache_runs
                    (user_id, generated_at, expires_at, taste_fingerprint, follow_fingerprint)
                values (?, ?, ?, ?, ?)
                on conflict (user_id) do update set
                    generated_at = excluded.generated_at,
                    expires_at = excluded.expires_at,
                    taste_fingerprint = excluded.taste_fingerprint,
                    follow_fingerprint = excluded.follow_fingerprint
                """, userId, Timestamp.from(generatedAt.toInstant()), Timestamp.from(expiresAt.toInstant()),
                tasteFingerprint, followFingerprint);
        for (CacheRecommendationItem item : items) {
            RecommendationItemResponse response = item.response();
            jdbc.update("""
                    insert into public.recommendation_cache_items (
                        user_id, section, rank,
                        media_type, tmdb_id, title, release_year, poster_path, backdrop_path,
                        genre_names, rating_10, community_score_100, vote_count,
                        score, reason, source_count, metadata
                    )
                    values (?, ?, ?, ?::public.media_type, ?, ?, ?, ?, ?, ?::text[], ?, ?, ?, ?, ?, ?, ?::jsonb)
                    """,
                    userId,
                    item.section(),
                    item.rank(),
                    response.mediaType(),
                    response.id().longValue(),
                    response.title(),
                    response.releaseYear(),
                    response.posterPath(),
                    response.backdropPath(),
                    response.genreNames().toArray(String[]::new),
                    response.rating10(),
                    response.communityScore100(),
                    response.voteCount(),
                    item.score(),
                    response.reason(),
                    response.sourceCount(),
                    metadataJson(item)
            );
        }
    }

    private RecommendationItemResponse itemResponse(ResultSet rs) throws SQLException {
        long tmdbId = rs.getLong("tmdb_id");
        return new RecommendationItemResponse(
                Math.toIntExact(tmdbId),
                rs.getString("media_type"),
                rs.getString("title"),
                nullableInteger(rs, "release_year"),
                rs.getString("poster_path"),
                rs.getString("backdrop_path"),
                textArray(rs, "genre_names"),
                nullableDouble(rs, "rating_10"),
                nullableInteger(rs, "community_score_100"),
                nullableInteger(rs, "vote_count"),
                rs.getString("reason"),
                rs.getInt("source_count"),
                rs.getString("reason_code"),
                textArray(rs, "source_types"),
                rs.getBoolean("exploration")
        );
    }

    private String metadataJson(CacheRecommendationItem item) {
        RecommendationItemResponse response = item.response();
        if (response.reasonCode() == null && response.sourceTypes().isEmpty() && !response.exploration()) {
            return "{}";
        }
        String sourceTypes = response.sourceTypes().stream()
                .map(this::jsonString)
                .collect(java.util.stream.Collectors.joining(","));
        return """
                {"reasonCode":%s,"sourceTypes":[%s],"exploration":%s}
                """.formatted(
                response.reasonCode() == null ? "null" : jsonString(response.reasonCode()),
                sourceTypes,
                response.exploration()
        ).strip();
    }

    private String jsonString(String value) {
        return "\"" + value
                .replace("\\", "\\\\")
                .replace("\"", "\\\"")
                .replace("\n", "\\n")
                .replace("\r", "\\r")
                .replace("\t", "\\t")
                + "\"";
    }

    private CandidateItem candidateItem(ResultSet rs) throws SQLException {
        return new CandidateItem(
                rs.getString("media_type"),
                rs.getLong("tmdb_id"),
                rs.getString("title"),
                nullableInteger(rs, "release_year"),
                rs.getString("poster_path"),
                rs.getString("backdrop_path"),
                textArray(rs, "genre_names"),
                nullableDouble(rs, "rating_10"),
                nullableInteger(rs, "community_score_100"),
                nullableInteger(rs, "vote_count")
        );
    }

    private List<SocialSource> socialSources(ResultSet rs) throws SQLException {
        List<UUID> ids = uuidArray(rs, "source_user_ids");
        List<String> usernames = textArray(rs, "source_usernames");
        java.util.ArrayList<SocialSource> sources = new java.util.ArrayList<>();
        for (int i = 0; i < usernames.size(); i++) {
            UUID id = i < ids.size() ? ids.get(i) : null;
            sources.add(new SocialSource(id, usernames.get(i)));
        }
        return sources;
    }

    private static List<String> textArray(ResultSet rs, String column) throws SQLException {
        Array array = rs.getArray(column);
        if (array == null) {
            return List.of();
        }
        Object raw = array.getArray();
        if (raw instanceof String[] strings) {
            return Arrays.stream(strings).filter(value -> value != null && !value.isBlank()).toList();
        }
        if (raw instanceof Object[] values) {
            return Arrays.stream(values)
                    .filter(value -> value != null)
                    .map(String::valueOf)
                    .filter(value -> !value.isBlank())
                    .toList();
        }
        return List.of();
    }

    private static List<UUID> uuidArray(ResultSet rs, String column) throws SQLException {
        Array array = rs.getArray(column);
        if (array == null) {
            return List.of();
        }
        Object raw = array.getArray();
        if (raw instanceof UUID[] uuids) {
            return Arrays.stream(uuids).toList();
        }
        if (raw instanceof Object[] values) {
            return Arrays.stream(values)
                    .filter(value -> value != null)
                    .map(value -> UUID.fromString(String.valueOf(value)))
                    .toList();
        }
        return List.of();
    }

    private static Double nullableDouble(ResultSet rs, String column) throws SQLException {
        double value = rs.getDouble(column);
        return rs.wasNull() ? null : value;
    }

    private static Integer nullableInteger(ResultSet rs, String column) throws SQLException {
        int value = rs.getInt(column);
        return rs.wasNull() ? null : value;
    }

    private static OffsetDateTime offset(ResultSet rs, String column) throws SQLException {
        Timestamp value = rs.getTimestamp(column);
        return value == null ? null : value.toInstant().atOffset(ZoneOffset.UTC);
    }
}
