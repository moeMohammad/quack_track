package com.quacktrack.repository;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.UUID;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Repository;

@Repository
public class CommunityRatingRepository {

    private final JdbcTemplate jdbc;

    public CommunityRatingRepository(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    public RatingStats forMedia(UUID mediaId) {
        return jdbc.query(
                """
                select avg(score) as rating_10, count(score) as rating_count
                from public.library_entries
                where media_id = ?
                """,
                rs -> {
                    if (!rs.next()) {
                        return RatingStats.empty();
                    }
                    return new RatingStats(
                            roundedRating(rs.getObject("rating_10")),
                            rs.getLong("rating_count")
                    );
                },
                mediaId
        );
    }

    public Map<Integer, RatingStats> forSeasons(UUID mediaId) {
        return jdbc.query(
                """
                select sp.season_number, avg(sp.score) as rating_10, count(sp.score) as rating_count
                from public.season_progress sp
                join public.library_entries le on le.id = sp.library_entry_id
                where le.media_id = ?
                  and sp.score is not null
                group by sp.season_number
                order by sp.season_number
                """,
                rs -> {
                    Map<Integer, RatingStats> out = new LinkedHashMap<>();
                    while (rs.next()) {
                        out.put(
                                rs.getInt("season_number"),
                                new RatingStats(
                                        roundedRating(rs.getObject("rating_10")),
                                        rs.getLong("rating_count")
                                )
                        );
                    }
                    return out;
                },
                mediaId
        );
    }

    private static Double roundedRating(Object value) {
        if (value == null) {
            return null;
        }
        BigDecimal decimal = value instanceof BigDecimal bigDecimal
                ? bigDecimal
                : BigDecimal.valueOf(((Number) value).doubleValue());
        return decimal.setScale(1, RoundingMode.HALF_UP).doubleValue();
    }

    public record RatingStats(Double rating10, long ratingCount) {
        public static RatingStats empty() {
            return new RatingStats(null, 0);
        }
    }
}
