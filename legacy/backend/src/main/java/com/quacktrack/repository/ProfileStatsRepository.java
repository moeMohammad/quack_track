package com.quacktrack.repository;

import com.quacktrack.dto.response.ProfileStatsResponse;
import java.util.UUID;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Repository;

/**
 * Aggregated profile stats sourced from {@code library_entries} and
 * {@code episode_progress}. We query directly rather than through
 * {@code profile_stats_v} so we can also split by media_type (shows vs
 * movies) and count watched episodes.
 */
@Repository
public class ProfileStatsRepository {

    private final JdbcTemplate jdbc;

    @Autowired
    public ProfileStatsRepository(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    public ProfileStatsResponse statsFor(UUID userId) {
        String sql = """
            select
              coalesce(sum(case when m.media_type = 'tv'    then 1 else 0 end), 0)         as total_shows,
              coalesce(sum(case when m.media_type = 'movie' then 1 else 0 end), 0)         as total_movies,
              coalesce(sum(case when le.status = 'watching'  then 1 else 0 end), 0)        as watching_count,
              coalesce(sum(case when le.status = 'completed' then 1 else 0 end), 0)        as completed_count,
              coalesce(sum(case when le.status = 'planning'  then 1 else 0 end), 0)        as planning_count,
              coalesce(sum(case when le.status = 'paused'    then 1 else 0 end), 0)        as paused_count,
              coalesce(sum(case when le.status = 'dropped'   then 1 else 0 end), 0)        as dropped_count,
              avg(le.score)                                                                as mean_score
            from public.library_entries le
            join public.media m on m.id = le.media_id
            where le.user_id = ?
            """;
        ProfileStatsResponse partial = jdbc.query(sql, rs -> {
            if (!rs.next()) {
                return ProfileStatsResponse.empty();
            }
            Object meanValue = rs.getObject("mean_score");
            Double mean = meanValue instanceof Number n ? n.doubleValue() : null;
            return new ProfileStatsResponse(
                    rs.getLong("total_shows"),
                    rs.getLong("total_movies"),
                    0,
                    mean,
                    0.0,
                    rs.getLong("watching_count"),
                    rs.getLong("completed_count"),
                    rs.getLong("planning_count"),
                    rs.getLong("paused_count"),
                    rs.getLong("dropped_count"),
                    0
            );
        }, userId);

        Long episodesWatched = jdbc.queryForObject(
                """
                select count(*)
                from public.episode_progress ep
                join public.library_entries le on le.id = ep.library_entry_id
                where le.user_id = ? and ep.watched = true
                """,
                Long.class,
                userId
        );

        Long tvMinutes = jdbc.queryForObject(
                """
                select coalesce(sum(coalesce(m.runtime_minutes, 0)), 0)
                from public.episode_progress ep
                join public.library_entries le on le.id = ep.library_entry_id
                join public.media m on m.id = le.media_id
                where le.user_id = ? and ep.watched = true and m.media_type = 'tv'
                """,
                Long.class,
                userId
        );
        Long movieMinutes = jdbc.queryForObject(
                """
                select coalesce(sum(coalesce(m.runtime_minutes, 0)), 0)
                from public.library_entries le
                join public.media m on m.id = le.media_id
                where le.user_id = ?
                  and m.media_type = 'movie'
                  and le.status = 'completed'
                """,
                Long.class,
                userId
        );
        long totalMinutes = (tvMinutes == null ? 0 : tvMinutes) + (movieMinutes == null ? 0 : movieMinutes);
        double daysWatched = totalMinutes / 1440.0;
        Long reviewsWritten = jdbc.queryForObject(
                """
                select count(*)
                from public.reviews
                where user_id = ?
                  and deleted_at is null
                  and char_length(btrim(body)) > 0
                """,
                Long.class,
                userId
        );

        return new ProfileStatsResponse(
                partial.totalShows(),
                partial.totalMovies(),
                episodesWatched == null ? 0L : episodesWatched,
                partial.meanScore(),
                daysWatched,
                partial.watchingCount(),
                partial.completedCount(),
                partial.planningCount(),
                partial.pausedCount(),
                partial.droppedCount(),
                reviewsWritten == null ? 0L : reviewsWritten
        );
    }
}
