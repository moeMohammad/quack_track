package com.quacktrack.repository;

import static org.junit.jupiter.api.Assertions.assertEquals;

import java.math.BigDecimal;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.datasource.DriverManagerDataSource;

class ProfileStatsRepositoryTest {

    @Test
    void statsForIncludesScoredTvLibraryEntries() {
        JdbcTemplate jdbc = testJdbc();
        createStatsTables(jdbc);
        ProfileStatsRepository profileStatsRepository = new ProfileStatsRepository(jdbc);

        UUID userId = UUID.randomUUID();
        UUID mediaId = UUID.randomUUID();
        UUID libraryEntryId = UUID.randomUUID();
        Timestamp now = Timestamp.from(Instant.parse("2026-04-27T10:00:00Z"));

        jdbc.update(
                """
                insert into public.users
                  (id, email, username, bio, is_active, created_at, updated_at)
                values (?, ?, ?, ?, true, ?, ?)
                """,
                userId,
                "profile-stats-show@example.com",
                "Profile Stats Show",
                "",
                now,
                now
        );
        jdbc.update(
                """
                insert into public.media
                  (id, media_type, tmdb_id, title, runtime_minutes, created_at, updated_at)
                values (?, 'tv', 202, 'Northwind', 52, ?, ?)
                """,
                mediaId,
                now,
                now
        );
        jdbc.update(
                """
                insert into public.library_entries
                  (id, user_id, media_id, status, score, is_favorite, last_interacted_at, created_at, updated_at)
                values (?, ?, ?, 'watching', ?, false, ?, ?, ?)
                """,
                libraryEntryId,
                userId,
                mediaId,
                BigDecimal.valueOf(8.0),
                now,
                now,
                now
        );
        jdbc.update(
                """
                insert into public.reviews
                  (id, user_id, media_id, body, deleted_at, created_at, updated_at)
                values (?, ?, ?, 'Thoughtful review.', null, ?, ?)
                """,
                UUID.randomUUID(),
                userId,
                mediaId,
                now,
                now
        );

        var stats = profileStatsRepository.statsFor(userId);

        assertEquals(1, stats.totalShows());
        assertEquals(0, stats.totalMovies());
        assertEquals(0, stats.episodesWatched());
        assertEquals(8.0, stats.meanScore());
        assertEquals(1, stats.watchingCount());
        assertEquals(1, stats.reviewsWritten());
    }

    private JdbcTemplate testJdbc() {
        DriverManagerDataSource dataSource = new DriverManagerDataSource();
        dataSource.setDriverClassName("org.h2.Driver");
        dataSource.setUrl("jdbc:h2:mem:" + UUID.randomUUID() + ";MODE=PostgreSQL;DB_CLOSE_DELAY=-1");
        dataSource.setUsername("sa");
        dataSource.setPassword("");
        return new JdbcTemplate(dataSource);
    }

    private void createStatsTables(JdbcTemplate jdbc) {
        jdbc.execute("create schema if not exists public");
        jdbc.execute("""
                create table public.users (
                  id uuid primary key,
                  email varchar(255) not null,
                  username varchar(255) not null,
                  bio varchar(255) not null,
                  is_active boolean not null,
                  created_at timestamp not null,
                  updated_at timestamp not null
                )
                """);
        jdbc.execute("""
                create table public.media (
                  id uuid primary key,
                  media_type varchar(8) not null,
                  tmdb_id bigint not null,
                  title varchar(255) not null,
                  runtime_minutes integer,
                  created_at timestamp not null,
                  updated_at timestamp not null
                )
                """);
        jdbc.execute("""
                create table public.library_entries (
                  id uuid primary key,
                  user_id uuid not null,
                  media_id uuid not null,
                  status varchar(16) not null,
                  score numeric(3,1),
                  is_favorite boolean not null,
                  last_interacted_at timestamp not null,
                  created_at timestamp not null,
                  updated_at timestamp not null
                )
                """);
        jdbc.execute("""
                create table public.episode_progress (
                  id uuid primary key,
                  library_entry_id uuid not null,
                  season_number integer not null,
                  episode_number integer not null,
                  watched boolean not null
                )
                """);
        jdbc.execute("""
                create table public.reviews (
                  id uuid primary key,
                  user_id uuid not null,
                  media_id uuid not null,
                  body text not null,
                  deleted_at timestamp,
                  created_at timestamp not null,
                  updated_at timestamp not null
                )
                """);
    }
}
