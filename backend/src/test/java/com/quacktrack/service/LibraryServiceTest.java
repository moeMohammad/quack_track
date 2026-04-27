package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertDoesNotThrow;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import com.quacktrack.dto.request.EpisodeProgressRequest;
import com.quacktrack.dto.request.LibraryItemRequest;
import com.quacktrack.dto.response.AiringSoonResponse;
import com.quacktrack.dto.response.SeasonEpisodeResponse;
import com.quacktrack.entity.LibraryEntryEntity;
import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.SeasonProgressEntity;
import com.quacktrack.entity.enums.LibraryStatus;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.repository.EpisodeProgressRepository;
import com.quacktrack.repository.LibraryEntryRepository;
import com.quacktrack.repository.MediaRepository;
import com.quacktrack.repository.SeasonProgressRepository;
import java.time.LocalDate;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.dao.DataIntegrityViolationException;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.test.util.ReflectionTestUtils;
import tools.jackson.databind.ObjectMapper;

class LibraryServiceTest {

    @Test
    void scoreOnlyUpdateRatesExistingCompletedMovie() {
        MediaCatalogService mediaCatalogService = mock(MediaCatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        LibraryEntryRepository libraryEntryRepository = mock(LibraryEntryRepository.class);
        EpisodeProgressRepository episodeProgressRepository = mock(EpisodeProgressRepository.class);
        SeasonProgressRepository seasonProgressRepository = mock(SeasonProgressRepository.class);
        ActivityPostService activityPostService = mock(ActivityPostService.class);
        CatalogService catalogService = mock(CatalogService.class);
        TmdbGateway tmdbGateway = mock(TmdbGateway.class);
        JdbcTemplate jdbcTemplate = mock(JdbcTemplate.class);

        LibraryService service = new LibraryService(
                mediaCatalogService,
                mediaRepository,
                libraryEntryRepository,
                episodeProgressRepository,
                seasonProgressRepository,
                activityPostService,
                catalogService,
                tmdbGateway,
                jdbcTemplate
        );

        UUID userId = UUID.randomUUID();
        UUID mediaId = UUID.randomUUID();
        MediaEntity media = new MediaEntity(MediaKind.movie, 101, "The Quiet Hour");
        ReflectionTestUtils.setField(media, "id", mediaId);
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.completed);
        entry.setCompletedAt(OffsetDateTime.parse("2026-01-18T22:05:00Z"));

        when(mediaCatalogService.resolveOrCreate(MediaKind.movie, 101)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(libraryEntryRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        var response = service.upsertLibraryItem(
                userId,
                "movie",
                101,
                new LibraryItemRequest(null, 8.0, null, null)
        );

        assertEquals("movie", response.mediaType());
        assertEquals("completed", response.status());
        assertEquals(8.0, response.score());
        assertEquals(LibraryStatus.completed, entry.getStatus());
    }

    @Test
    void scoreOnlyUpdateCreatesTvShowAsWatching() {
        MediaCatalogService mediaCatalogService = mock(MediaCatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        LibraryEntryRepository libraryEntryRepository = mock(LibraryEntryRepository.class);
        EpisodeProgressRepository episodeProgressRepository = mock(EpisodeProgressRepository.class);
        SeasonProgressRepository seasonProgressRepository = mock(SeasonProgressRepository.class);
        ActivityPostService activityPostService = mock(ActivityPostService.class);
        CatalogService catalogService = mock(CatalogService.class);
        TmdbGateway tmdbGateway = mock(TmdbGateway.class);
        JdbcTemplate jdbcTemplate = mock(JdbcTemplate.class);

        LibraryService service = new LibraryService(
                mediaCatalogService,
                mediaRepository,
                libraryEntryRepository,
                episodeProgressRepository,
                seasonProgressRepository,
                activityPostService,
                catalogService,
                tmdbGateway,
                jdbcTemplate
        );

        UUID userId = UUID.randomUUID();
        UUID mediaId = UUID.randomUUID();
        MediaEntity media = new MediaEntity(MediaKind.tv, 202, "Northwind");
        ReflectionTestUtils.setField(media, "id", mediaId);

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.empty());
        when(libraryEntryRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        var response = service.upsertLibraryItem(
                userId,
                "tv",
                202,
                new LibraryItemRequest(null, 7.0, null, null)
        );

        assertEquals("tv", response.mediaType());
        assertEquals("watching", response.status());
        assertEquals(7.0, response.score());
    }

    @Test
    void getLibraryItemIncludesCompletedAtForMovies() {
        MediaCatalogService mediaCatalogService = mock(MediaCatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        LibraryEntryRepository libraryEntryRepository = mock(LibraryEntryRepository.class);
        EpisodeProgressRepository episodeProgressRepository = mock(EpisodeProgressRepository.class);
        SeasonProgressRepository seasonProgressRepository = mock(SeasonProgressRepository.class);
        ActivityPostService activityPostService = mock(ActivityPostService.class);
        CatalogService catalogService = mock(CatalogService.class);
        TmdbGateway tmdbGateway = mock(TmdbGateway.class);
        JdbcTemplate jdbcTemplate = mock(JdbcTemplate.class);

        LibraryService service = new LibraryService(
                mediaCatalogService,
                mediaRepository,
                libraryEntryRepository,
                episodeProgressRepository,
                seasonProgressRepository,
                activityPostService,
                catalogService,
                tmdbGateway,
                jdbcTemplate
        );

        UUID userId = UUID.randomUUID();
        UUID mediaId = UUID.randomUUID();
        MediaEntity media = new MediaEntity(MediaKind.movie, 101, "The Quiet Hour");
        ReflectionTestUtils.setField(media, "id", mediaId);
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.completed);
        entry.setCompletedAt(OffsetDateTime.parse("2026-01-18T22:05:00Z"));

        when(mediaRepository.findByMediaTypeAndTmdbId(MediaKind.movie, 101)).thenReturn(Optional.of(media));
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));

        var response = service.getLibraryItem(userId, "movie", 101);

        assertEquals("movie", response.mediaType());
        assertEquals("completed", response.status());
        assertEquals("2026-01-18T22:05Z", response.completedAt());
    }

    @Test
    void listForUserIncludesSeasonStartAndFinishDates() {
        MediaCatalogService mediaCatalogService = mock(MediaCatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        LibraryEntryRepository libraryEntryRepository = mock(LibraryEntryRepository.class);
        EpisodeProgressRepository episodeProgressRepository = mock(EpisodeProgressRepository.class);
        SeasonProgressRepository seasonProgressRepository = mock(SeasonProgressRepository.class);
        ActivityPostService activityPostService = mock(ActivityPostService.class);
        CatalogService catalogService = mock(CatalogService.class);
        TmdbGateway tmdbGateway = mock(TmdbGateway.class);
        JdbcTemplate jdbcTemplate = mock(JdbcTemplate.class);

        LibraryService service = new LibraryService(
                mediaCatalogService,
                mediaRepository,
                libraryEntryRepository,
                episodeProgressRepository,
                seasonProgressRepository,
                activityPostService,
                catalogService,
                tmdbGateway,
                jdbcTemplate
        );

        UUID userId = UUID.randomUUID();
        UUID mediaId = UUID.randomUUID();
        UUID entryId = UUID.randomUUID();
        MediaEntity media = new MediaEntity(MediaKind.tv, 202, "Northwind");
        ReflectionTestUtils.setField(media, "id", mediaId);
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.completed);
        ReflectionTestUtils.setField(entry, "id", entryId);
        entry.setLastInteractedAt(OffsetDateTime.parse("2026-02-01T00:00:00Z"));

        SeasonProgressEntity season = new SeasonProgressEntity(entryId, 1);
        season.setStatus(LibraryStatus.completed);
        season.setCompleted(true);
        season.setWatchedEpisodeCount(8);
        season.setTotalEpisodeCount(8);
        season.setFirstWatchedAt(OffsetDateTime.parse("2026-01-04T10:15:30Z"));
        season.setLastWatchedAt(OffsetDateTime.parse("2026-01-18T22:05:00Z"));

        when(libraryEntryRepository.findByUserId(userId)).thenReturn(List.of(entry));
        when(mediaRepository.findAllById(List.of(mediaId))).thenReturn(List.of(media));
        when(seasonProgressRepository.findByLibraryEntryIdInOrderBySeasonNumberAsc(List.of(entryId)))
                .thenReturn(List.of(season));
        when(episodeProgressRepository.countWatchedByLibraryEntryIds(List.of(entryId)))
                .thenReturn(List.<Object[]>of(new Object[] { entryId, 8L }));

        var response = service.listForUser(userId, MediaKind.tv, null);

        assertEquals(1, response.size());
        var seasonSummary = response.getFirst().seasons().getFirst();
        assertEquals("2026-01-04T10:15:30Z", seasonSummary.startedAt());
        assertEquals("2026-01-18T22:05Z", seasonSummary.completedAt());
    }

    @Test
    void checkingEpisodePromotesAnyNonWatchingShowAndSeasonToWatching() {
        MediaCatalogService mediaCatalogService = mock(MediaCatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        LibraryEntryRepository libraryEntryRepository = mock(LibraryEntryRepository.class);
        EpisodeProgressRepository episodeProgressRepository = mock(EpisodeProgressRepository.class);
        SeasonProgressRepository seasonProgressRepository = mock(SeasonProgressRepository.class);
        ActivityPostService activityPostService = mock(ActivityPostService.class);
        CatalogService catalogService = mock(CatalogService.class);
        TmdbGateway tmdbGateway = mock(TmdbGateway.class);
        JdbcTemplate jdbcTemplate = mock(JdbcTemplate.class);

        LibraryService service = new LibraryService(
                mediaCatalogService,
                mediaRepository,
                libraryEntryRepository,
                episodeProgressRepository,
                seasonProgressRepository,
                activityPostService,
                catalogService,
                tmdbGateway,
                jdbcTemplate
        );

        UUID userId = UUID.randomUUID();
        UUID mediaId = UUID.randomUUID();
        UUID entryId = UUID.randomUUID();
        MediaEntity media = new MediaEntity(MediaKind.tv, 202, "Northwind");
        ReflectionTestUtils.setField(media, "id", mediaId);
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.completed);
        ReflectionTestUtils.setField(entry, "id", entryId);

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(episodeProgressRepository.findByLibraryEntryIdAndSeasonNumberAndEpisodeNumber(entryId, 1, 1))
                .thenReturn(Optional.empty());
        when(episodeProgressRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(catalogService.getSeasonEpisodes("tv", 202, 1)).thenReturn(List.of(
                new SeasonEpisodeResponse(101, 1, "Pilot", LocalDate.now().minusDays(2).toString(), 52, 7.4, null),
                new SeasonEpisodeResponse(102, 2, "The Follow-Up", LocalDate.now().minusDays(1).toString(), 50, 7.5, null)
        ));
        when(episodeProgressRepository.countByLibraryEntryIdAndSeasonNumberAndWatchedTrue(entryId, 1))
                .thenReturn(1L);

        var response = service.setEpisodeWatched(
                userId, "tv", 202, 1, 1, new EpisodeProgressRequest(true));

        assertTrue(response.watched());
        assertEquals(LibraryStatus.watching, entry.getStatus());
        verify(jdbcTemplate).update(any(String.class), any(), any(), any());
    }

    @Test
    void checkingEpisodeDoesNotRaceSeasonProgressTriggerWhenSeasonRowIsCreatedByDatabase() {
        MediaCatalogService mediaCatalogService = mock(MediaCatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        LibraryEntryRepository libraryEntryRepository = mock(LibraryEntryRepository.class);
        EpisodeProgressRepository episodeProgressRepository = mock(EpisodeProgressRepository.class);
        SeasonProgressRepository seasonProgressRepository = mock(SeasonProgressRepository.class);
        ActivityPostService activityPostService = mock(ActivityPostService.class);
        CatalogService catalogService = mock(CatalogService.class);
        TmdbGateway tmdbGateway = mock(TmdbGateway.class);
        JdbcTemplate jdbcTemplate = mock(JdbcTemplate.class);

        LibraryService service = new LibraryService(
                mediaCatalogService,
                mediaRepository,
                libraryEntryRepository,
                episodeProgressRepository,
                seasonProgressRepository,
                activityPostService,
                catalogService,
                tmdbGateway,
                jdbcTemplate
        );

        UUID userId = UUID.randomUUID();
        UUID mediaId = UUID.randomUUID();
        UUID entryId = UUID.randomUUID();
        MediaEntity media = new MediaEntity(MediaKind.tv, 202, "Northwind");
        ReflectionTestUtils.setField(media, "id", mediaId);
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.planning);
        ReflectionTestUtils.setField(entry, "id", entryId);

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(episodeProgressRepository.findByLibraryEntryIdAndSeasonNumberAndEpisodeNumber(entryId, 1, 1))
                .thenReturn(Optional.empty());
        when(episodeProgressRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(seasonProgressRepository.findByLibraryEntryIdAndSeasonNumber(entryId, 1))
                .thenReturn(Optional.empty());
        when(seasonProgressRepository.save(any())).thenThrow(new DataIntegrityViolationException(
                "duplicate key value violates unique constraint \"season_progress_unique_season\""));
        when(catalogService.getSeasonEpisodes("tv", 202, 1)).thenReturn(List.of(
                new SeasonEpisodeResponse(101, 1, "Pilot", LocalDate.now().minusDays(2).toString(), 52, 7.4, null),
                new SeasonEpisodeResponse(102, 2, "The Follow-Up", LocalDate.now().minusDays(1).toString(), 50, 7.5, null)
        ));
        when(episodeProgressRepository.countByLibraryEntryIdAndSeasonNumberAndWatchedTrue(entryId, 1))
                .thenReturn(1L);

        assertDoesNotThrow(() -> service.setEpisodeWatched(
                userId, "tv", 202, 1, 1, new EpisodeProgressRequest(true)));

        assertEquals(LibraryStatus.watching, entry.getStatus());
        verify(jdbcTemplate).update(any(String.class), any(), any(), any());
    }

    @Test
    void airingSoonKeepsTmdbsImmediateUpcomingEpisode() throws Exception {
        MediaCatalogService mediaCatalogService = mock(MediaCatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        LibraryEntryRepository libraryEntryRepository = mock(LibraryEntryRepository.class);
        EpisodeProgressRepository episodeProgressRepository = mock(EpisodeProgressRepository.class);
        SeasonProgressRepository seasonProgressRepository = mock(SeasonProgressRepository.class);
        ActivityPostService activityPostService = mock(ActivityPostService.class);
        CatalogService catalogService = mock(CatalogService.class);
        TmdbGateway tmdbGateway = mock(TmdbGateway.class);
        JdbcTemplate jdbcTemplate = mock(JdbcTemplate.class);

        LibraryService service = new LibraryService(
                mediaCatalogService,
                mediaRepository,
                libraryEntryRepository,
                episodeProgressRepository,
                seasonProgressRepository,
                activityPostService,
                catalogService,
                tmdbGateway,
                jdbcTemplate
        );

        UUID userId = UUID.randomUUID();
        UUID mediaId = UUID.randomUUID();

        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.watching);
        MediaEntity media = new MediaEntity(MediaKind.tv, 202, "Northwind");
        ReflectionTestUtils.setField(media, "id", mediaId);
        media.setPosterPath("/northwind.jpg");

        when(libraryEntryRepository.findByUserIdAndStatus(userId, LibraryStatus.watching))
                .thenReturn(List.of(entry));
        when(mediaRepository.findAllById(List.of(mediaId))).thenReturn(List.of(media));
        when(tmdbGateway.getMediaDetail("tv", 202)).thenReturn(new ObjectMapper().readTree("""
                {
                  "next_episode_to_air": {
                    "season_number": 5,
                    "episode_number": 5
                  },
                  "seasons": [
                    { "season_number": 5 }
                  ]
                }
                """));

        LocalDate today = LocalDate.now();
        when(catalogService.getSeasonEpisodes("tv", 202, 5)).thenReturn(List.of(
                new SeasonEpisodeResponse(504, 4, "King of Hell", today.toString(), 63, 7.0, "/ep4.jpg"),
                new SeasonEpisodeResponse(505, 5, "One-Shots", today.plusDays(7).toString(), 58, 0.0, "/ep5.jpg"),
                new SeasonEpisodeResponse(506, 6, "Episode 6", today.plusDays(14).toString(), 60, 0.0, "/ep6.jpg")
        ));

        List<AiringSoonResponse> items = service.airingSoon(userId);

        assertEquals(1, items.size());

        AiringSoonResponse item = items.getFirst();
        assertNotNull(item);
        assertEquals(202, item.tmdbId());
        assertEquals(5, item.seasonNumber());
        assertEquals(5, item.episodeNumber());
        assertEquals(today.plusDays(7).toString(), item.airDate());
    }

    @Test
    void airingSoonKeepsExactEpisodeTimestampWhenProvided() throws Exception {
        MediaCatalogService mediaCatalogService = mock(MediaCatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        LibraryEntryRepository libraryEntryRepository = mock(LibraryEntryRepository.class);
        EpisodeProgressRepository episodeProgressRepository = mock(EpisodeProgressRepository.class);
        SeasonProgressRepository seasonProgressRepository = mock(SeasonProgressRepository.class);
        ActivityPostService activityPostService = mock(ActivityPostService.class);
        CatalogService catalogService = mock(CatalogService.class);
        TmdbGateway tmdbGateway = mock(TmdbGateway.class);
        JdbcTemplate jdbcTemplate = mock(JdbcTemplate.class);

        LibraryService service = new LibraryService(
                mediaCatalogService,
                mediaRepository,
                libraryEntryRepository,
                episodeProgressRepository,
                seasonProgressRepository,
                activityPostService,
                catalogService,
                tmdbGateway,
                jdbcTemplate
        );

        UUID userId = UUID.randomUUID();
        UUID mediaId = UUID.randomUUID();

        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.watching);
        MediaEntity media = new MediaEntity(MediaKind.tv, 202, "Northwind");
        ReflectionTestUtils.setField(media, "id", mediaId);
        media.setPosterPath("/northwind.jpg");

        when(libraryEntryRepository.findByUserIdAndStatus(userId, LibraryStatus.watching))
                .thenReturn(List.of(entry));
        when(mediaRepository.findAllById(List.of(mediaId))).thenReturn(List.of(media));
        when(tmdbGateway.getMediaDetail("tv", 202)).thenReturn(new ObjectMapper().readTree("""
                {
                  "next_episode_to_air": {
                    "season_number": 5,
                    "episode_number": 5
                  },
                  "seasons": [
                    { "season_number": 5 }
                  ]
                }
                """));

        String exactAirDate = OffsetDateTime.now().plusMinutes(90).toString();
        when(catalogService.getSeasonEpisodes("tv", 202, 5)).thenReturn(List.of(
                new SeasonEpisodeResponse(505, 5, "One-Shots", exactAirDate, 58, 0.0, "/ep5.jpg")
        ));

        List<AiringSoonResponse> items = service.airingSoon(userId);

        assertEquals(1, items.size());
        assertEquals(exactAirDate, items.getFirst().airDate());
    }
}
