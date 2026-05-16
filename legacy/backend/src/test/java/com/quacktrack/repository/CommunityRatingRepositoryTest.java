package com.quacktrack.repository;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;

import java.math.BigDecimal;
import java.util.Map;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.datasource.DriverManagerDataSource;

class CommunityRatingRepositoryTest {

    @Test
    void forMediaAveragesNonNullTitleScores() {
        JdbcTemplate jdbc = testJdbc();
        createRatingTables(jdbc);
        CommunityRatingRepository repository = new CommunityRatingRepository(jdbc);

        UUID mediaId = UUID.randomUUID();
        UUID otherMediaId = UUID.randomUUID();
        insertLibraryEntry(jdbc, UUID.randomUUID(), mediaId, BigDecimal.valueOf(8.0));
        insertLibraryEntry(jdbc, UUID.randomUUID(), mediaId, BigDecimal.valueOf(9.0));
        insertLibraryEntry(jdbc, UUID.randomUUID(), mediaId, null);
        insertLibraryEntry(jdbc, UUID.randomUUID(), otherMediaId, BigDecimal.valueOf(1.0));

        CommunityRatingRepository.RatingStats stats = repository.forMedia(mediaId);

        assertEquals(8.5, stats.rating10());
        assertEquals(2, stats.ratingCount());
    }

    @Test
    void forSeasonsAveragesScoresPerSeason() {
        JdbcTemplate jdbc = testJdbc();
        createRatingTables(jdbc);
        CommunityRatingRepository repository = new CommunityRatingRepository(jdbc);

        UUID mediaId = UUID.randomUUID();
        UUID otherMediaId = UUID.randomUUID();
        UUID seasonOneEntryA = insertLibraryEntry(jdbc, UUID.randomUUID(), mediaId, null);
        UUID seasonOneEntryB = insertLibraryEntry(jdbc, UUID.randomUUID(), mediaId, null);
        UUID seasonTwoEntry = insertLibraryEntry(jdbc, UUID.randomUUID(), mediaId, null);
        UUID otherEntry = insertLibraryEntry(jdbc, UUID.randomUUID(), otherMediaId, null);
        insertSeasonProgress(jdbc, seasonOneEntryA, 1, BigDecimal.valueOf(9.0));
        insertSeasonProgress(jdbc, seasonOneEntryB, 1, BigDecimal.valueOf(10.0));
        insertSeasonProgress(jdbc, seasonTwoEntry, 2, BigDecimal.valueOf(7.0));
        insertSeasonProgress(jdbc, otherEntry, 1, BigDecimal.valueOf(1.0));

        Map<Integer, CommunityRatingRepository.RatingStats> stats = repository.forSeasons(mediaId);

        assertEquals(9.5, stats.get(1).rating10());
        assertEquals(2, stats.get(1).ratingCount());
        assertEquals(7.0, stats.get(2).rating10());
        assertEquals(1, stats.get(2).ratingCount());
    }

    @Test
    void emptyRatingsReturnNullAverageAndZeroCount() {
        JdbcTemplate jdbc = testJdbc();
        createRatingTables(jdbc);
        CommunityRatingRepository repository = new CommunityRatingRepository(jdbc);

        CommunityRatingRepository.RatingStats stats = repository.forMedia(UUID.randomUUID());

        assertNull(stats.rating10());
        assertEquals(0, stats.ratingCount());
        assertEquals(Map.of(), repository.forSeasons(UUID.randomUUID()));
    }

    private JdbcTemplate testJdbc() {
        DriverManagerDataSource dataSource = new DriverManagerDataSource();
        dataSource.setDriverClassName("org.h2.Driver");
        dataSource.setUrl("jdbc:h2:mem:" + UUID.randomUUID() + ";MODE=PostgreSQL;DB_CLOSE_DELAY=-1");
        dataSource.setUsername("sa");
        dataSource.setPassword("");
        return new JdbcTemplate(dataSource);
    }

    private void createRatingTables(JdbcTemplate jdbc) {
        jdbc.execute("create schema if not exists public");
        jdbc.execute("""
                create table public.library_entries (
                  id uuid primary key,
                  user_id uuid not null,
                  media_id uuid not null,
                  score numeric(3,1)
                )
                """);
        jdbc.execute("""
                create table public.season_progress (
                  id uuid primary key,
                  library_entry_id uuid not null,
                  season_number integer not null,
                  score numeric(3,1)
                )
                """);
    }

    private UUID insertLibraryEntry(JdbcTemplate jdbc, UUID userId, UUID mediaId, BigDecimal score) {
        UUID id = UUID.randomUUID();
        jdbc.update(
                """
                insert into public.library_entries (id, user_id, media_id, score)
                values (?, ?, ?, ?)
                """,
                id,
                userId,
                mediaId,
                score
        );
        return id;
    }

    private void insertSeasonProgress(
            JdbcTemplate jdbc,
            UUID libraryEntryId,
            int seasonNumber,
            BigDecimal score
    ) {
        jdbc.update(
                """
                insert into public.season_progress (id, library_entry_id, season_number, score)
                values (?, ?, ?, ?)
                """,
                UUID.randomUUID(),
                libraryEntryId,
                seasonNumber,
                score
        );
    }
}
