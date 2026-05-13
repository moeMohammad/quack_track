package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertDoesNotThrow;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import com.quacktrack.dto.request.EpisodeProgressBatchRequest;
import com.quacktrack.dto.request.EpisodeProgressRequest;
import com.quacktrack.dto.request.LibraryItemRequest;
import com.quacktrack.dto.request.SeasonEntryRequest;
import com.quacktrack.dto.response.AiringSoonResponse;
import com.quacktrack.dto.response.MediaDetailResponse;
import com.quacktrack.dto.response.MediaSeasonResponse;
import com.quacktrack.dto.response.SeasonEpisodeResponse;
import com.quacktrack.entity.LibraryEntryEntity;
import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.SeasonProgressEntity;
import com.quacktrack.entity.enums.LibraryStatus;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.entity.enums.MediaVariant;
import com.quacktrack.repository.EpisodeProgressRepository;
import com.quacktrack.repository.LibraryEntryRepository;
import com.quacktrack.repository.MediaRepository;
import com.quacktrack.repository.RewatchEpisodeProgressRepository;
import com.quacktrack.repository.RewatchPassRepository;
import com.quacktrack.repository.SeasonProgressRepository;
import java.time.LocalDate;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpStatus;
import org.springframework.dao.DataIntegrityViolationException;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.test.util.ReflectionTestUtils;
import org.springframework.web.server.ResponseStatusException;
import org.mockito.ArgumentCaptor;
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
        when(catalogService.getMediaDetail("movie", 101)).thenReturn(mediaDetail(
                "movie",
                "The Quiet Hour",
                "Released",
                LocalDate.now().minusDays(1).toString(),
                List.of()
        ));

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
        when(catalogService.getMediaDetail("tv", 202)).thenReturn(mediaDetail(
                "tv",
                "Northwind",
                "Returning Series",
                LocalDate.now().minusDays(1).toString(),
                List.of()
        ));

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
    void movieScoreWritesAreBlockedBeforeReleaseDate() {
        LibraryHarness harness = libraryHarness(MediaKind.movie, 101, "Future Film");
        when(harness.catalogService().getMediaDetail("movie", 101))
                .thenReturn(mediaDetail("movie", "Future Film", "Released", "2099-01-10", List.of()));

        ResponseStatusException exception = assertThrows(ResponseStatusException.class, () ->
                harness.service().upsertLibraryItem(
                        harness.userId(),
                        "movie",
                        101,
                        new LibraryItemRequest(null, 8.0, null, null)
                )
        );

        assertEquals(HttpStatus.BAD_REQUEST, exception.getStatusCode());
        assertEquals("Cannot rate this movie before it has been released", exception.getReason());
    }

    @Test
    void showScoreWritesAreBlockedBeforePremiereDate() {
        LibraryHarness harness = libraryHarness(MediaKind.tv, 202, "Future Show");
        when(harness.catalogService().getMediaDetail("tv", 202))
                .thenReturn(mediaDetail("tv", "Future Show", "Returning Series", "2099-01-10", List.of()));

        ResponseStatusException exception = assertThrows(ResponseStatusException.class, () ->
                harness.service().upsertLibraryItem(
                        harness.userId(),
                        "tv",
                        202,
                        new LibraryItemRequest(null, 7.0, null, null)
                )
        );

        assertEquals(HttpStatus.BAD_REQUEST, exception.getStatusCode());
        assertEquals("Cannot rate this show before it has premiered", exception.getReason());
    }

    @Test
    void seasonScoreWritesAreBlockedUntilFirstEpisodeAirs() {
        LibraryHarness harness = libraryHarness(MediaKind.tv, 202, "Future Show");
        when(harness.catalogService().getMediaDetail("tv", 202)).thenReturn(mediaDetail(
                "tv",
                "Future Show",
                "Returning Series",
                "2026-01-10",
                List.of(new MediaSeasonResponse(1, "Season 1", 2, null, null, null, null, "2099-01-10"))
        ));

        ResponseStatusException exception = assertThrows(ResponseStatusException.class, () ->
                harness.service().upsertSeasonEntry(
                        harness.userId(),
                        "tv",
                        202,
                        1,
                        new SeasonEntryRequest(null, 7.0, null)
                )
        );

        assertEquals(HttpStatus.BAD_REQUEST, exception.getStatusCode());
        assertEquals("Cannot rate this season before it has premiered", exception.getReason());
    }

    @Test
    void specialsLibraryItemUsesSeparateMediaVariantRow() {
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
        UUID specialsMediaId = UUID.randomUUID();
        MediaEntity specials = new MediaEntity(MediaKind.tv, 202, "Northwind: Specials", MediaVariant.specials);
        ReflectionTestUtils.setField(specials, "id", specialsMediaId);

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202, MediaVariant.specials)).thenReturn(specials);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, specialsMediaId)).thenReturn(Optional.empty());
        when(libraryEntryRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        var response = service.upsertLibraryItem(
                userId,
                "tv",
                202,
                new LibraryItemRequest("watching", null, null, null),
                "specials"
        );

        assertEquals("tv", response.mediaType());
        assertEquals("specials", response.mediaVariant());
        assertEquals("watching", response.status());
        verify(libraryEntryRepository).findByUserIdAndMediaId(userId, specialsMediaId);
    }

    @Test
    void movingCompletedTvShowBackToWatchingClearsCompletionDateBeforeCompletingAgain() {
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
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.completed);
        entry.setCompletedAt(OffsetDateTime.parse("2026-01-18T22:05:00Z"));

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(libraryEntryRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(catalogService.getMediaDetail("tv", 202)).thenReturn(new com.quacktrack.dto.response.MediaDetailResponse(
                202, "tv", "Northwind", null, "", "Ended", List.of(), 45, 0, 0,
                null, null, null, null, null, null, null, null, null, null, List.of(), List.of(), List.of()
        ));

        var watching = service.upsertLibraryItem(
                userId,
                "tv",
                202,
                new LibraryItemRequest("watching", null, null, null)
        );

        assertEquals("watching", watching.status());
        assertNull(watching.completedAt());
        assertNull(entry.getCompletedAt());

        var completed = service.upsertLibraryItem(
                userId,
                "tv",
                202,
                new LibraryItemRequest("completed", null, null, null)
        );

        assertEquals("completed", completed.status());
        assertNotNull(completed.completedAt());
        assertEquals(LibraryStatus.completed, entry.getStatus());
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
    void completedMovieWatchedDateCanBeUpdatedThroughCompletedAt() {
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
        entry.setStartedAt(OffsetDateTime.parse("2026-01-04T10:15:30Z"));
        entry.setCompletedAt(OffsetDateTime.parse("2026-01-18T22:05:00Z"));

        when(mediaCatalogService.resolveOrCreate(MediaKind.movie, 101)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(libraryEntryRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        var response = service.upsertLibraryItem(
                userId,
                "movie",
                101,
                new LibraryItemRequest(null, null, null, "2026-01-10T00:00:00Z", null)
        );

        assertEquals("completed", response.status());
        assertEquals("2026-01-10T00:00Z", response.completedAt());
        assertEquals(OffsetDateTime.parse("2026-01-10T00:00:00Z"), entry.getCompletedAt());
    }

    @Test
    void completedShowCompletionBeforeStartClampsStartedDate() {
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
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.completed);
        entry.setStartedAt(OffsetDateTime.parse("2026-02-01T09:00:00Z"));
        entry.setCompletedAt(OffsetDateTime.parse("2026-02-10T09:00:00Z"));

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(libraryEntryRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(catalogService.getMediaDetail("tv", 202)).thenReturn(mediaDetail(
                "tv",
                "Northwind",
                "Ended",
                LocalDate.now().minusDays(1).toString(),
                List.of()
        ));

        var response = service.upsertLibraryItem(
                userId,
                "tv",
                202,
                new LibraryItemRequest(null, null, null, "2026-01-10T00:00:00Z", null)
        );

        assertEquals("completed", response.status());
        assertEquals("2026-01-10T00:00Z", response.startedAt());
        assertEquals("2026-01-10T00:00Z", response.completedAt());
        assertEquals(OffsetDateTime.parse("2026-01-10T00:00:00Z"), entry.getStartedAt());
        assertEquals(OffsetDateTime.parse("2026-01-10T00:00:00Z"), entry.getCompletedAt());
    }

    @Test
    void nonCompletedLibraryEntryIgnoresCompletedAt() {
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
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.watching);
        entry.setStartedAt(OffsetDateTime.parse("2026-02-01T09:00:00Z"));

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(libraryEntryRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        var response = service.upsertLibraryItem(
                userId,
                "tv",
                202,
                new LibraryItemRequest(null, null, null, "2026-01-10T00:00:00Z", null)
        );

        assertEquals("watching", response.status());
        assertNull(response.completedAt());
        assertNull(entry.getCompletedAt());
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
        media.setReleaseDate(LocalDate.parse("2026-01-11"));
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
        assertEquals("2026-01-11", response.getFirst().releaseDate());
        var seasonSummary = response.getFirst().seasons().getFirst();
        assertEquals("2026-01-04T10:15:30Z", seasonSummary.startedAt());
        assertEquals("2026-01-18T22:05Z", seasonSummary.completedAt());
    }

    @Test
    void listForUserRefreshesMissingReleaseMetadataBeforeMapping() {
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
        MediaEntity media = new MediaEntity(MediaKind.movie, 550, "Fight Club");
        ReflectionTestUtils.setField(media, "id", mediaId);
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.completed);
        ReflectionTestUtils.setField(entry, "id", entryId);
        entry.setLastInteractedAt(OffsetDateTime.parse("2026-02-01T00:00:00Z"));

        when(libraryEntryRepository.findByUserId(userId)).thenReturn(List.of(entry));
        when(mediaRepository.findAllById(List.of(mediaId))).thenReturn(List.of(media));
        when(seasonProgressRepository.findByLibraryEntryIdInOrderBySeasonNumberAsc(List.of(entryId)))
                .thenReturn(List.of());
        when(episodeProgressRepository.countWatchedByLibraryEntryIds(List.of(entryId)))
                .thenReturn(List.of());
        when(mediaCatalogService.refreshMissingReleaseMetadata(media)).thenAnswer(invocation -> {
            media.setReleaseDate(LocalDate.parse("1999-10-15"));
            media.setReleaseYear(1999);
            return media;
        });

        var response = service.listForUser(userId, MediaKind.movie, null);

        assertEquals(1, response.size());
        assertEquals(1999, response.getFirst().releaseYear());
        assertEquals("1999-10-15", response.getFirst().releaseDate());
        verify(mediaCatalogService).refreshMissingReleaseMetadata(media);
    }

    @Test
    void listForUserKeepsReturningLibraryWhenReleaseMetadataRefreshFails() {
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
        MediaEntity media = new MediaEntity(MediaKind.movie, 9552, "The Exorcist");
        media.setReleaseYear(1973);
        ReflectionTestUtils.setField(media, "id", mediaId);
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.completed);
        ReflectionTestUtils.setField(entry, "id", entryId);
        entry.setLastInteractedAt(OffsetDateTime.parse("2026-02-01T00:00:00Z"));

        when(libraryEntryRepository.findByUserId(userId)).thenReturn(List.of(entry));
        when(mediaRepository.findAllById(List.of(mediaId))).thenReturn(List.of(media));
        when(seasonProgressRepository.findByLibraryEntryIdInOrderBySeasonNumberAsc(List.of(entryId)))
                .thenReturn(List.of());
        when(episodeProgressRepository.countWatchedByLibraryEntryIds(List.of(entryId)))
                .thenReturn(List.of());
        when(mediaCatalogService.refreshMissingReleaseMetadata(media)).thenThrow(new RuntimeException("TMDB unavailable"));

        var response = assertDoesNotThrow(() -> service.listForUser(userId, MediaKind.movie, null));

        assertEquals(1, response.size());
        assertEquals(1973, response.getFirst().releaseYear());
        assertNull(response.getFirst().releaseDate());
        verify(mediaCatalogService).refreshMissingReleaseMetadata(media);
    }

    @Test
    void getSeasonEntryIncludesCompletedAt() {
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
        SeasonProgressEntity season = new SeasonProgressEntity(entryId, 1);
        season.setStatus(LibraryStatus.completed);
        season.setCompleted(true);
        season.setFirstWatchedAt(OffsetDateTime.parse("2026-01-04T10:15:30Z"));
        season.setLastWatchedAt(OffsetDateTime.parse("2026-01-18T22:05:00Z"));

        when(mediaRepository.findByMediaTypeAndTmdbId(MediaKind.tv, 202)).thenReturn(Optional.of(media));
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(seasonProgressRepository.findByLibraryEntryIdAndSeasonNumber(entryId, 1))
                .thenReturn(Optional.of(season));

        var response = service.getSeasonEntry(userId, "tv", 202, 1);

        assertEquals("2026-01-04T10:15:30Z", response.startedAt());
        assertEquals("2026-01-18T22:05Z", response.completedAt());
    }

    @Test
    void watchingSeasonStartedDateWritesOverride() {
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
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.watching);
        ReflectionTestUtils.setField(entry, "id", entryId);
        SeasonProgressEntity season = new SeasonProgressEntity(entryId, 1);
        season.setStatus(LibraryStatus.watching);

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(seasonProgressRepository.findByLibraryEntryIdAndSeasonNumber(entryId, 1))
                .thenReturn(Optional.of(season));
        when(seasonProgressRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(libraryEntryRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        var response = service.upsertSeasonEntry(
                userId,
                "tv",
                202,
                1,
                new SeasonEntryRequest(null, null, null, "2026-01-04T00:00:00Z", null)
        );

        assertEquals("2026-01-04T00:00Z", response.startedAt());
        assertEquals(OffsetDateTime.parse("2026-01-04T00:00:00Z"), season.getStartedAtOverride());
        assertNull(season.getCompletedAtOverride());
    }

    @Test
    void completedSeasonCompletedDateWritesOverride() {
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
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.watching);
        ReflectionTestUtils.setField(entry, "id", entryId);
        SeasonProgressEntity season = new SeasonProgressEntity(entryId, 1);
        season.setStatus(LibraryStatus.completed);
        season.setCompleted(true);
        season.setFirstWatchedAt(OffsetDateTime.parse("2026-01-04T00:00:00Z"));
        season.setLastWatchedAt(OffsetDateTime.parse("2026-01-18T00:00:00Z"));

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(seasonProgressRepository.findByLibraryEntryIdAndSeasonNumber(entryId, 1))
                .thenReturn(Optional.of(season));
        when(seasonProgressRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(libraryEntryRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(catalogService.getSeasonEpisodes("tv", 202, 1)).thenReturn(List.of(
                new SeasonEpisodeResponse(101, 1, "Pilot", LocalDate.now().minusDays(2).toString(), 52, 7.4, null)
        ));

        var response = service.upsertSeasonEntry(
                userId,
                "tv",
                202,
                1,
                new SeasonEntryRequest(null, null, null, null, "2026-01-10T00:00:00Z")
        );

        assertEquals("2026-01-10T00:00Z", response.completedAt());
        assertEquals(OffsetDateTime.parse("2026-01-10T00:00:00Z"), season.getCompletedAtOverride());
    }

    @Test
    void completedSeasonCompletionBeforeStartClampsStartedOverride() {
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
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.watching);
        ReflectionTestUtils.setField(entry, "id", entryId);
        SeasonProgressEntity season = new SeasonProgressEntity(entryId, 1);
        season.setStatus(LibraryStatus.completed);
        season.setCompleted(true);
        season.setStartedAtOverride(OffsetDateTime.parse("2026-02-01T00:00:00Z"));
        season.setCompletedAtOverride(OffsetDateTime.parse("2026-02-10T00:00:00Z"));

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(seasonProgressRepository.findByLibraryEntryIdAndSeasonNumber(entryId, 1))
                .thenReturn(Optional.of(season));
        when(seasonProgressRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(libraryEntryRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(catalogService.getSeasonEpisodes("tv", 202, 1)).thenReturn(List.of());

        var response = service.upsertSeasonEntry(
                userId,
                "tv",
                202,
                1,
                new SeasonEntryRequest(null, null, null, null, "2026-01-10T00:00:00Z")
        );

        assertEquals("2026-01-10T00:00Z", response.startedAt());
        assertEquals("2026-01-10T00:00Z", response.completedAt());
        assertEquals(OffsetDateTime.parse("2026-01-10T00:00:00Z"), season.getStartedAtOverride());
        assertEquals(OffsetDateTime.parse("2026-01-10T00:00:00Z"), season.getCompletedAtOverride());
    }

    @Test
    void movingSeasonAwayFromCompletedClearsCompletedOverride() {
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
        SeasonProgressEntity season = new SeasonProgressEntity(entryId, 1);
        season.setStatus(LibraryStatus.completed);
        season.setCompleted(true);
        season.setStartedAtOverride(OffsetDateTime.parse("2026-01-04T00:00:00Z"));
        season.setCompletedAtOverride(OffsetDateTime.parse("2026-01-18T00:00:00Z"));

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(seasonProgressRepository.findByLibraryEntryIdAndSeasonNumber(entryId, 1))
                .thenReturn(Optional.of(season));
        when(seasonProgressRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(libraryEntryRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        var response = service.upsertSeasonEntry(
                userId,
                "tv",
                202,
                1,
                new SeasonEntryRequest("watching", null, null)
        );

        assertEquals("watching", response.status());
        assertNull(response.completedAt());
        assertNull(season.getCompletedAtOverride());
    }

    @Test
    void listForUserIncludesCatalogAndAiredSeasonCountsForTvShows() throws Exception {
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
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.paused);
        ReflectionTestUtils.setField(entry, "id", entryId);
        entry.setLastInteractedAt(OffsetDateTime.parse("2026-02-01T00:00:00Z"));

        SeasonProgressEntity seasonOne = new SeasonProgressEntity(entryId, 1);
        seasonOne.setStatus(LibraryStatus.completed);
        seasonOne.setCompleted(true);
        seasonOne.setWatchedEpisodeCount(8);
        seasonOne.setTotalEpisodeCount(8);
        SeasonProgressEntity seasonTwo = new SeasonProgressEntity(entryId, 2);
        seasonTwo.setStatus(LibraryStatus.watching);
        seasonTwo.setWatchedEpisodeCount(2);
        seasonTwo.setTotalEpisodeCount(8);

        when(libraryEntryRepository.findByUserId(userId)).thenReturn(List.of(entry));
        when(mediaRepository.findAllById(List.of(mediaId))).thenReturn(List.of(media));
        when(seasonProgressRepository.findByLibraryEntryIdInOrderBySeasonNumberAsc(List.of(entryId)))
                .thenReturn(List.of(seasonOne, seasonTwo));
        when(episodeProgressRepository.countWatchedByLibraryEntryIds(List.of(entryId)))
                .thenReturn(List.<Object[]>of(new Object[] { entryId, 10L }));
        when(catalogService.getMediaDetail("tv", 202)).thenReturn(new com.quacktrack.dto.response.MediaDetailResponse(
                202, "tv", "Northwind", null, "", "Returning Series", List.of(), 45, 6, 134,
                null, null, null, null, null, null, null, null, null, null, List.of(), List.of(),
                List.of(
                        new com.quacktrack.dto.response.MediaSeasonResponse(
                                1, "Season 1", 8, null, null, null, 0L, LocalDate.now().minusYears(5).toString()),
                        new com.quacktrack.dto.response.MediaSeasonResponse(
                                2, "Season 2", 8, null, null, null, 0L, LocalDate.now().minusYears(4).toString()),
                        new com.quacktrack.dto.response.MediaSeasonResponse(
                                3, "Season 3", 8, null, null, null, 0L, LocalDate.now().minusYears(3).toString()),
                        new com.quacktrack.dto.response.MediaSeasonResponse(
                                4, "Season 4", 8, null, null, null, 0L, LocalDate.now().toString()),
                        new com.quacktrack.dto.response.MediaSeasonResponse(
                                5, "Season 5", 8, null, null, null, 0L, LocalDate.now().plusMonths(6).toString()),
                        new com.quacktrack.dto.response.MediaSeasonResponse(
                                6, "Season 6", 8, null, null, null, 0L, null)
                )
        ));

        var response = service.listForUser(userId, MediaKind.tv, null);

        assertEquals(1, response.size());
        var seasonCount = java.util.Arrays.stream(response.getFirst().getClass().getRecordComponents())
                .filter(component -> component.getName().equals("seasonCount"))
                .findFirst();
        assertTrue(seasonCount.isPresent());
        assertEquals(6, seasonCount.get().getAccessor().invoke(response.getFirst()));
        var airedSeasonCount = java.util.Arrays.stream(response.getFirst().getClass().getRecordComponents())
                .filter(component -> component.getName().equals("airedSeasonCount"))
                .findFirst();
        assertTrue(airedSeasonCount.isPresent());
        assertEquals(4, airedSeasonCount.get().getAccessor().invoke(response.getFirst()));
    }

    @Test
    void listForUserDerivesSeasonRewatchesFromCompletedRewatchPasses() {
        MediaCatalogService mediaCatalogService = mock(MediaCatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        LibraryEntryRepository libraryEntryRepository = mock(LibraryEntryRepository.class);
        EpisodeProgressRepository episodeProgressRepository = mock(EpisodeProgressRepository.class);
        SeasonProgressRepository seasonProgressRepository = mock(SeasonProgressRepository.class);
        RewatchPassRepository rewatchPassRepository = mock(RewatchPassRepository.class);
        RewatchEpisodeProgressRepository rewatchEpisodeProgressRepository =
                mock(RewatchEpisodeProgressRepository.class);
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
                rewatchPassRepository,
                rewatchEpisodeProgressRepository,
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

        SeasonProgressEntity seasonOne = new SeasonProgressEntity(entryId, 1);
        seasonOne.setStatus(LibraryStatus.completed);
        seasonOne.setCompleted(true);
        seasonOne.setWatchedEpisodeCount(10);
        seasonOne.setTotalEpisodeCount(10);
        seasonOne.setRewatches(0);
        SeasonProgressEntity seasonTwo = new SeasonProgressEntity(entryId, 2);
        seasonTwo.setStatus(LibraryStatus.completed);
        seasonTwo.setCompleted(true);
        seasonTwo.setWatchedEpisodeCount(12);
        seasonTwo.setTotalEpisodeCount(12);
        seasonTwo.setRewatches(0);

        when(libraryEntryRepository.findByUserId(userId)).thenReturn(List.of(entry));
        when(mediaRepository.findAllById(List.of(mediaId))).thenReturn(List.of(media));
        when(seasonProgressRepository.findByLibraryEntryIdInOrderBySeasonNumberAsc(List.of(entryId)))
                .thenReturn(List.of(seasonOne, seasonTwo));
        when(episodeProgressRepository.countWatchedByLibraryEntryIds(List.of(entryId)))
                .thenReturn(List.<Object[]>of(new Object[] { entryId, 22L }));
        when(rewatchPassRepository.countCompletedSeasonRewatchesByLibraryEntryIds(List.of(entryId)))
                .thenReturn(List.of(
                        new Object[] { entryId, 1, 2L },
                        new Object[] { entryId, 2, 1L }
                ));
        when(rewatchPassRepository.findFirstByLibraryEntryIdAndScopeAndStatusOrderByStartedAtDesc(
                entryId,
                com.quacktrack.entity.enums.RewatchScope.season,
                com.quacktrack.entity.enums.RewatchStatus.active
        )).thenReturn(Optional.empty());
        when(catalogService.getMediaDetail("tv", 202)).thenReturn(new com.quacktrack.dto.response.MediaDetailResponse(
                202, "tv", "Northwind", null, "", "Ended", List.of(), 45, 2, 22,
                null, null, null, null, null, null, null, null, null, null, List.of(), List.of(),
                List.of(
                        new com.quacktrack.dto.response.MediaSeasonResponse(1, "Season 1", 10, null, null, null, 0L),
                        new com.quacktrack.dto.response.MediaSeasonResponse(2, "Season 2", 12, null, null, null, 0L)
                )
        ));
        when(rewatchPassRepository.countCompletedSeasonRewatchesByLibraryEntryId(entryId))
                .thenReturn(List.of(new Object[] { 1, 2L }, new Object[] { 2, 1L }));

        var response = service.listForUser(userId, MediaKind.tv, null);

        assertEquals(1, response.size());
        assertEquals(1, response.getFirst().rewatches());
        assertEquals(2, response.getFirst().seasons().get(0).rewatches());
        assertEquals(1, response.getFirst().seasons().get(1).rewatches());
    }

    @Test
    void listForUserShowsFirstEpisodeAsNextForNewActiveRewatchPass() {
        MediaCatalogService mediaCatalogService = mock(MediaCatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        LibraryEntryRepository libraryEntryRepository = mock(LibraryEntryRepository.class);
        EpisodeProgressRepository episodeProgressRepository = mock(EpisodeProgressRepository.class);
        SeasonProgressRepository seasonProgressRepository = mock(SeasonProgressRepository.class);
        RewatchPassRepository rewatchPassRepository = mock(RewatchPassRepository.class);
        RewatchEpisodeProgressRepository rewatchEpisodeProgressRepository =
                mock(RewatchEpisodeProgressRepository.class);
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
                rewatchPassRepository,
                rewatchEpisodeProgressRepository,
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
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.watching);
        ReflectionTestUtils.setField(entry, "id", entryId);

        SeasonProgressEntity season = new SeasonProgressEntity(entryId, 1);
        season.setStatus(LibraryStatus.completed);
        season.setCompleted(true);
        season.setWatchedEpisodeCount(2);

        com.quacktrack.entity.RewatchPassEntity active =
                com.quacktrack.entity.RewatchPassEntity.activeSeason(entryId, 1);
        ReflectionTestUtils.setField(active, "id", UUID.randomUUID());

        when(libraryEntryRepository.findByUserId(userId)).thenReturn(List.of(entry));
        when(mediaRepository.findAllById(List.of(mediaId))).thenReturn(List.of(media));
        when(seasonProgressRepository.findByLibraryEntryIdInOrderBySeasonNumberAsc(List.of(entryId)))
                .thenReturn(List.of(season));
        when(episodeProgressRepository.countWatchedByLibraryEntryIds(List.of(entryId)))
                .thenReturn(List.<Object[]>of(new Object[] { entryId, 2L }));
        when(rewatchPassRepository.findFirstByLibraryEntryIdAndScopeAndStatusOrderByStartedAtDesc(
                entryId,
                com.quacktrack.entity.enums.RewatchScope.season,
                com.quacktrack.entity.enums.RewatchStatus.active
        )).thenReturn(Optional.of(active));
        when(rewatchEpisodeProgressRepository.findByRewatchPassIdAndSeasonNumber(active.getId(), 1))
                .thenReturn(List.of());
        when(catalogService.getSeasonEpisodes("tv", 202, 1)).thenReturn(List.of(
                new SeasonEpisodeResponse(101, 1, "Pilot", LocalDate.now().minusDays(2).toString(), 52, 7.4, null),
                new SeasonEpisodeResponse(102, 2, "The Follow-Up", LocalDate.now().minusDays(1).toString(), 50, 7.5, null)
        ));

        var response = service.listForUser(userId, MediaKind.tv, null);

        assertEquals(1, response.size());
        assertNotNull(response.getFirst().activeRewatch());
        assertEquals(1, response.getFirst().activeRewatch().seasonNumber());
        assertEquals(1, response.getFirst().activeRewatch().nextEpisodeNumber());
        assertEquals(0, response.getFirst().activeRewatch().watchedEpisodeCount());
        assertEquals(2, response.getFirst().activeRewatch().totalEpisodeCount());
    }

    @Test
    void listForUserMarksWatchingTvWithAiredUnwatchedEpisodeAsAvailable() {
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
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.watching);
        ReflectionTestUtils.setField(entry, "id", entryId);

        when(libraryEntryRepository.findByUserId(userId)).thenReturn(List.of(entry));
        when(mediaRepository.findAllById(List.of(mediaId))).thenReturn(List.of(media));
        when(seasonProgressRepository.findByLibraryEntryIdInOrderBySeasonNumberAsc(List.of(entryId)))
                .thenReturn(List.of());
        when(episodeProgressRepository.countWatchedByLibraryEntryIds(List.of(entryId)))
                .thenReturn(List.of());
        when(catalogService.getMediaDetail("tv", 202)).thenReturn(new com.quacktrack.dto.response.MediaDetailResponse(
                202, "tv", "Northwind", null, "", "Returning Series", List.of(), 45, 1, 2,
                null, null, null, null, null, null, null, null, null, null, List.of(), List.of(),
                List.of(new com.quacktrack.dto.response.MediaSeasonResponse(1, "Season 1", 2, null, null, null, 0L))
        ));
        when(episodeProgressRepository.findByLibraryEntryIdAndSeasonNumber(entryId, 1))
                .thenReturn(List.of());
        when(catalogService.getSeasonEpisodes("tv", 202, 1)).thenReturn(List.of(
                new SeasonEpisodeResponse(101, 1, "Pilot", LocalDate.now().minusDays(2).toString(), 52, 7.4, null),
                new SeasonEpisodeResponse(102, 2, "The Follow-Up", LocalDate.now().plusDays(7).toString(), 50, 0.0, null)
        ));

        var response = service.listForUser(userId, MediaKind.tv, null);

        assertEquals(1, response.size());
        assertEquals(Boolean.TRUE, response.getFirst().hasUnwatchedAiredEpisode());
    }

    @Test
    void listForUserMarksCaughtUpWatchingTvAsUnavailable() {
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
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.watching);
        ReflectionTestUtils.setField(entry, "id", entryId);
        com.quacktrack.entity.EpisodeProgressEntity watched =
                new com.quacktrack.entity.EpisodeProgressEntity(entryId, 1, 1);
        watched.setWatched(true);

        when(libraryEntryRepository.findByUserId(userId)).thenReturn(List.of(entry));
        when(mediaRepository.findAllById(List.of(mediaId))).thenReturn(List.of(media));
        when(seasonProgressRepository.findByLibraryEntryIdInOrderBySeasonNumberAsc(List.of(entryId)))
                .thenReturn(List.of());
        when(episodeProgressRepository.countWatchedByLibraryEntryIds(List.of(entryId)))
                .thenReturn(List.<Object[]>of(new Object[] { entryId, 1L }));
        when(catalogService.getMediaDetail("tv", 202)).thenReturn(new com.quacktrack.dto.response.MediaDetailResponse(
                202, "tv", "Northwind", null, "", "Returning Series", List.of(), 45, 1, 2,
                null, null, null, null, null, null, null, null, null, null, List.of(), List.of(),
                List.of(new com.quacktrack.dto.response.MediaSeasonResponse(1, "Season 1", 2, null, null, null, 0L))
        ));
        when(episodeProgressRepository.findByLibraryEntryIdAndSeasonNumber(entryId, 1))
                .thenReturn(List.of(watched));
        when(catalogService.getSeasonEpisodes("tv", 202, 1)).thenReturn(List.of(
                new SeasonEpisodeResponse(101, 1, "Pilot", LocalDate.now().minusDays(2).toString(), 52, 7.4, null),
                new SeasonEpisodeResponse(102, 2, "The Follow-Up", LocalDate.now().plusDays(7).toString(), 50, 0.0, null)
        ));

        var response = service.listForUser(userId, MediaKind.tv, null);

        assertEquals(1, response.size());
        assertEquals(Boolean.FALSE, response.getFirst().hasUnwatchedAiredEpisode());
    }

    @Test
    void listForUserMarksFutureOnlyWatchingTvAsUnavailable() {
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
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.watching);
        ReflectionTestUtils.setField(entry, "id", entryId);

        when(libraryEntryRepository.findByUserId(userId)).thenReturn(List.of(entry));
        when(mediaRepository.findAllById(List.of(mediaId))).thenReturn(List.of(media));
        when(seasonProgressRepository.findByLibraryEntryIdInOrderBySeasonNumberAsc(List.of(entryId)))
                .thenReturn(List.of());
        when(episodeProgressRepository.countWatchedByLibraryEntryIds(List.of(entryId)))
                .thenReturn(List.of());
        when(catalogService.getMediaDetail("tv", 202)).thenReturn(new com.quacktrack.dto.response.MediaDetailResponse(
                202, "tv", "Northwind", null, "", "Returning Series", List.of(), 45, 1, 2,
                null, null, null, null, null, null, null, null, null, null, List.of(), List.of(),
                List.of(new com.quacktrack.dto.response.MediaSeasonResponse(1, "Season 1", 2, null, null, null, 0L))
        ));
        when(episodeProgressRepository.findByLibraryEntryIdAndSeasonNumber(entryId, 1))
                .thenReturn(List.of());
        when(catalogService.getSeasonEpisodes("tv", 202, 1)).thenReturn(List.of(
                new SeasonEpisodeResponse(101, 1, "Premiere", LocalDate.now().plusDays(7).toString(), 52, 0.0, null),
                new SeasonEpisodeResponse(102, 2, "TBD", null, 50, 0.0, null)
        ));

        var response = service.listForUser(userId, MediaKind.tv, null);

        assertEquals(1, response.size());
        assertEquals(Boolean.FALSE, response.getFirst().hasUnwatchedAiredEpisode());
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
    void batchEpisodeChangesValidatesSeasonOnceAndEmitsSingleGroupedActivity() {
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
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.watching);
        ReflectionTestUtils.setField(entry, "id", entryId);

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(episodeProgressRepository.findByLibraryEntryIdAndSeasonNumberAndEpisodeNumber(
                eq(entryId), eq(1), anyInt()
        )).thenReturn(Optional.empty());
        when(episodeProgressRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(seasonProgressRepository.findByLibraryEntryIdAndSeasonNumber(entryId, 1))
                .thenReturn(Optional.empty());
        when(episodeProgressRepository.countByLibraryEntryIdAndSeasonNumberAndWatchedTrue(entryId, 1))
                .thenReturn(2L);
        when(catalogService.getSeasonEpisodes("tv", 202, 1)).thenReturn(List.of(
                new SeasonEpisodeResponse(101, 1, "Pilot", LocalDate.now().minusDays(5).toString(), 52, 7.4, null),
                new SeasonEpisodeResponse(102, 2, "A Turn", LocalDate.now().minusDays(4).toString(), 50, 7.5, null),
                new SeasonEpisodeResponse(103, 3, "The Wind", LocalDate.now().minusDays(3).toString(), 48, 7.6, null),
                new SeasonEpisodeResponse(104, 4, "The Follow-Up", LocalDate.now().minusDays(2).toString(), 50, 7.5, null),
                new SeasonEpisodeResponse(105, 5, "Tomorrow", LocalDate.now().plusDays(2).toString(), 51, 0.0, null)
        ));
        when(activityPostService.postEpisodesWatched(userId, media, entry, 1, List.of(3, 4)))
                .thenReturn("Watched Season 1 Episodes 3-4 of Northwind");

        var response = service.setEpisodeWatchedBatch(
                userId,
                "tv",
                202,
                1,
                new EpisodeProgressBatchRequest(List.of(
                        new EpisodeProgressBatchRequest.Change(2, false),
                        new EpisodeProgressBatchRequest.Change(3, true),
                        new EpisodeProgressBatchRequest.Change(4, true),
                        new EpisodeProgressBatchRequest.Change(5, true)
                ))
        );

        assertEquals(3, response.accepted().size());
        assertEquals(List.of(5), response.rejectedEpisodeNumbers());
        assertFalse(response.seasonCompleted());
        assertEquals("Watched Season 1 Episodes 3-4 of Northwind", response.activitySummary());
        verify(catalogService).getSeasonEpisodes("tv", 202, 1);
        verify(activityPostService).postEpisodesWatched(userId, media, entry, 1, List.of(3, 4));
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

    @Test
    void pausingSeasonPausesShowWithoutDuplicateShowActivity() {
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
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.watching);
        ReflectionTestUtils.setField(entry, "id", entryId);
        SeasonProgressEntity season = new SeasonProgressEntity(entryId, 1);
        season.setStatus(LibraryStatus.watching);

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(seasonProgressRepository.findByLibraryEntryIdAndSeasonNumber(entryId, 1))
                .thenReturn(Optional.of(season));
        when(seasonProgressRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(libraryEntryRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        service.upsertSeasonEntry(userId, "tv", 202, 1, new SeasonEntryRequest("paused", null, null));

        assertEquals(LibraryStatus.paused, season.getStatus());
        assertEquals(LibraryStatus.paused, entry.getStatus());
        verify(activityPostService).postSeasonStatusChange(
                userId, media, entry, 1, LibraryStatus.watching, LibraryStatus.paused);
        verify(activityPostService, never()).postLibraryStatusChange(any(), any(), any(), any(), any());
    }

    @Test
    void droppingSeasonDropsShowWithoutDuplicateShowActivity() {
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
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.watching);
        ReflectionTestUtils.setField(entry, "id", entryId);
        SeasonProgressEntity season = new SeasonProgressEntity(entryId, 2);
        season.setStatus(LibraryStatus.paused);

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(seasonProgressRepository.findByLibraryEntryIdAndSeasonNumber(entryId, 2))
                .thenReturn(Optional.of(season));
        when(seasonProgressRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(libraryEntryRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        service.upsertSeasonEntry(userId, "tv", 202, 2, new SeasonEntryRequest("dropped", null, null));

        assertEquals(LibraryStatus.dropped, season.getStatus());
        assertEquals(LibraryStatus.dropped, entry.getStatus());
        verify(activityPostService).postSeasonStatusChange(
                userId, media, entry, 2, LibraryStatus.paused, LibraryStatus.dropped);
        verify(activityPostService, never()).postLibraryStatusChange(any(), any(), any(), any(), any());
    }

    @Test
    void settingSeasonWatchingRestoresPausedShowWithoutDuplicateShowActivity() {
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
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.paused);
        ReflectionTestUtils.setField(entry, "id", entryId);
        SeasonProgressEntity season = new SeasonProgressEntity(entryId, 1);
        season.setStatus(LibraryStatus.paused);

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(seasonProgressRepository.findByLibraryEntryIdAndSeasonNumber(entryId, 1))
                .thenReturn(Optional.of(season));
        when(seasonProgressRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(libraryEntryRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        service.upsertSeasonEntry(userId, "tv", 202, 1, new SeasonEntryRequest("watching", null, null));

        assertEquals(LibraryStatus.watching, season.getStatus());
        assertEquals(LibraryStatus.watching, entry.getStatus());
        assertNotNull(entry.getStartedAt());
        verify(activityPostService).postSeasonStatusChange(
                userId, media, entry, 1, LibraryStatus.paused, LibraryStatus.watching);
        verify(activityPostService, never()).postLibraryStatusChange(any(), any(), any(), any(), any());
    }

    @Test
    void completedMovieCanLogRewatchAndReturnDerivedCount() {
        MediaCatalogService mediaCatalogService = mock(MediaCatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        LibraryEntryRepository libraryEntryRepository = mock(LibraryEntryRepository.class);
        EpisodeProgressRepository episodeProgressRepository = mock(EpisodeProgressRepository.class);
        SeasonProgressRepository seasonProgressRepository = mock(SeasonProgressRepository.class);
        RewatchPassRepository rewatchPassRepository = mock(RewatchPassRepository.class);
        RewatchEpisodeProgressRepository rewatchEpisodeProgressRepository =
                mock(RewatchEpisodeProgressRepository.class);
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
                rewatchPassRepository,
                rewatchEpisodeProgressRepository,
                activityPostService,
                catalogService,
                tmdbGateway,
                jdbcTemplate
        );

        UUID userId = UUID.randomUUID();
        UUID mediaId = UUID.randomUUID();
        UUID entryId = UUID.randomUUID();
        MediaEntity media = new MediaEntity(MediaKind.movie, 101, "The Quiet Hour");
        ReflectionTestUtils.setField(media, "id", mediaId);
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.completed);
        ReflectionTestUtils.setField(entry, "id", entryId);

        when(mediaCatalogService.resolveOrCreate(MediaKind.movie, 101)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(rewatchPassRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(rewatchPassRepository.countByLibraryEntryIdAndScopeAndStatus(
                entryId,
                com.quacktrack.entity.enums.RewatchScope.movie,
                com.quacktrack.entity.enums.RewatchStatus.completed
        )).thenReturn(2L);

        var response = service.logMovieRewatch(userId, "movie", 101);

        assertEquals("movie", response.mediaType());
        assertEquals(101, response.tmdbId());
        assertEquals("movie", response.scope());
        assertEquals("completed", response.status());
        assertEquals(2, response.rewatches());
        verify(activityPostService).postMovieRewatched(userId, media, entry);
    }

    @Test
    void seasonRewatchStartResumesExistingActivePass() {
        MediaCatalogService mediaCatalogService = mock(MediaCatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        LibraryEntryRepository libraryEntryRepository = mock(LibraryEntryRepository.class);
        EpisodeProgressRepository episodeProgressRepository = mock(EpisodeProgressRepository.class);
        SeasonProgressRepository seasonProgressRepository = mock(SeasonProgressRepository.class);
        RewatchPassRepository rewatchPassRepository = mock(RewatchPassRepository.class);
        RewatchEpisodeProgressRepository rewatchEpisodeProgressRepository =
                mock(RewatchEpisodeProgressRepository.class);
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
                rewatchPassRepository,
                rewatchEpisodeProgressRepository,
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
        SeasonProgressEntity season = new SeasonProgressEntity(entryId, 1);
        season.setStatus(LibraryStatus.completed);
        season.setCompleted(true);
        season.setTotalEpisodeCount(2);
        com.quacktrack.entity.RewatchPassEntity active =
                com.quacktrack.entity.RewatchPassEntity.activeSeason(entryId, 1);

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(seasonProgressRepository.findByLibraryEntryIdAndSeasonNumber(entryId, 1))
                .thenReturn(Optional.of(season));
        when(rewatchPassRepository.findFirstByLibraryEntryIdAndScopeAndSeasonNumberAndStatus(
                entryId,
                com.quacktrack.entity.enums.RewatchScope.season,
                1,
                com.quacktrack.entity.enums.RewatchStatus.active
        )).thenReturn(Optional.of(active));
        when(rewatchEpisodeProgressRepository.findByRewatchPassIdAndSeasonNumber(active.getId(), 1))
                .thenReturn(List.of());
        when(rewatchPassRepository.countByLibraryEntryIdAndScopeAndSeasonNumberAndStatus(
                entryId,
                com.quacktrack.entity.enums.RewatchScope.season,
                1,
                com.quacktrack.entity.enums.RewatchStatus.completed
        )).thenReturn(0L);

        var response = service.startSeasonRewatch(userId, "tv", 202, 1);

        assertEquals("active", response.status());
        assertEquals(1, response.seasonNumber());
        assertEquals(0, response.seasonRewatches());
        verify(rewatchPassRepository, org.mockito.Mockito.never()).save(any());
    }

    @Test
    void seasonRewatchCanStartForFullyWatchedSeasonBeforeShowIsCompleted() {
        MediaCatalogService mediaCatalogService = mock(MediaCatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        LibraryEntryRepository libraryEntryRepository = mock(LibraryEntryRepository.class);
        EpisodeProgressRepository episodeProgressRepository = mock(EpisodeProgressRepository.class);
        SeasonProgressRepository seasonProgressRepository = mock(SeasonProgressRepository.class);
        RewatchPassRepository rewatchPassRepository = mock(RewatchPassRepository.class);
        RewatchEpisodeProgressRepository rewatchEpisodeProgressRepository =
                mock(RewatchEpisodeProgressRepository.class);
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
                rewatchPassRepository,
                rewatchEpisodeProgressRepository,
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
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.watching);
        ReflectionTestUtils.setField(entry, "id", entryId);
        SeasonProgressEntity season = new SeasonProgressEntity(entryId, 1);
        season.setStatus(LibraryStatus.watching);
        season.setCompleted(false);
        season.setWatchedEpisodeCount(8);
        season.setTotalEpisodeCount(8);

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(seasonProgressRepository.findByLibraryEntryIdAndSeasonNumber(entryId, 1))
                .thenReturn(Optional.of(season));
        when(rewatchPassRepository.findFirstByLibraryEntryIdAndScopeAndSeasonNumberAndStatus(
                entryId,
                com.quacktrack.entity.enums.RewatchScope.season,
                1,
                com.quacktrack.entity.enums.RewatchStatus.active
        )).thenReturn(Optional.empty());
        when(rewatchPassRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(rewatchEpisodeProgressRepository.findByRewatchPassIdAndSeasonNumber(any(), org.mockito.Mockito.eq(1)))
                .thenReturn(List.of());
        when(rewatchPassRepository.countByLibraryEntryIdAndScopeAndSeasonNumberAndStatus(
                entryId,
                com.quacktrack.entity.enums.RewatchScope.season,
                1,
                com.quacktrack.entity.enums.RewatchStatus.completed
        )).thenReturn(0L);

        var response = service.startSeasonRewatch(userId, "tv", 202, 1);

        assertEquals("active", response.status());
        assertEquals(1, response.seasonNumber());
    }

    @Test
    void rewatchingEveryEpisodeCompletesSeasonAndDerivesShowRewatchCount() {
        MediaCatalogService mediaCatalogService = mock(MediaCatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        LibraryEntryRepository libraryEntryRepository = mock(LibraryEntryRepository.class);
        EpisodeProgressRepository episodeProgressRepository = mock(EpisodeProgressRepository.class);
        SeasonProgressRepository seasonProgressRepository = mock(SeasonProgressRepository.class);
        RewatchPassRepository rewatchPassRepository = mock(RewatchPassRepository.class);
        RewatchEpisodeProgressRepository rewatchEpisodeProgressRepository =
                mock(RewatchEpisodeProgressRepository.class);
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
                rewatchPassRepository,
                rewatchEpisodeProgressRepository,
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
        SeasonProgressEntity season = new SeasonProgressEntity(entryId, 1);
        season.setStatus(LibraryStatus.completed);
        season.setCompleted(true);
        season.setTotalEpisodeCount(2);
        com.quacktrack.entity.RewatchPassEntity active =
                com.quacktrack.entity.RewatchPassEntity.activeSeason(entryId, 1);
        ReflectionTestUtils.setField(active, "id", UUID.randomUUID());
        com.quacktrack.entity.RewatchEpisodeProgressEntity alreadyWatched =
                new com.quacktrack.entity.RewatchEpisodeProgressEntity(active.getId(), 1, 1);
        alreadyWatched.markWatched(OffsetDateTime.now());
        com.quacktrack.entity.RewatchEpisodeProgressEntity finalEpisode =
                new com.quacktrack.entity.RewatchEpisodeProgressEntity(active.getId(), 1, 2);

        when(mediaCatalogService.resolveOrCreate(MediaKind.tv, 202)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.of(entry));
        when(seasonProgressRepository.findByLibraryEntryIdAndSeasonNumber(entryId, 1))
                .thenReturn(Optional.of(season));
        when(rewatchPassRepository.findFirstByLibraryEntryIdAndScopeAndSeasonNumberAndStatus(
                entryId,
                com.quacktrack.entity.enums.RewatchScope.season,
                1,
                com.quacktrack.entity.enums.RewatchStatus.active
        )).thenReturn(Optional.of(active));
        when(rewatchEpisodeProgressRepository.findByRewatchPassIdAndSeasonNumberAndEpisodeNumber(
                active.getId(), 1, 2
        )).thenReturn(Optional.of(finalEpisode));
        when(rewatchEpisodeProgressRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(catalogService.getSeasonEpisodes("tv", 202, 1)).thenReturn(List.of(
                new SeasonEpisodeResponse(101, 1, "Pilot", LocalDate.now().minusDays(2).toString(), 52, 7.4, null),
                new SeasonEpisodeResponse(102, 2, "The Follow-Up", LocalDate.now().minusDays(1).toString(), 50, 7.5, null)
        ));
        when(rewatchEpisodeProgressRepository.findByRewatchPassIdAndSeasonNumber(active.getId(), 1))
                .thenReturn(List.of(alreadyWatched, finalEpisode));
        when(rewatchPassRepository.save(active)).thenReturn(active);
        when(rewatchPassRepository.countByLibraryEntryIdAndScopeAndSeasonNumberAndStatus(
                entryId,
                com.quacktrack.entity.enums.RewatchScope.season,
                1,
                com.quacktrack.entity.enums.RewatchStatus.completed
        )).thenReturn(1L);
        when(catalogService.getMediaDetail("tv", 202)).thenReturn(new com.quacktrack.dto.response.MediaDetailResponse(
                202, "tv", "Northwind", null, "", "Ended", List.of(), 45, 2, 4,
                null, null, null, null, null, null, null, null, null, null, List.of(), List.of(),
                List.of(
                        new com.quacktrack.dto.response.MediaSeasonResponse(1, "Season 1", 2, null, null, null, 0L),
                        new com.quacktrack.dto.response.MediaSeasonResponse(2, "Season 2", 2, null, null, null, 0L)
                )
        ));
        when(rewatchPassRepository.countCompletedSeasonRewatchesByLibraryEntryId(entryId))
                .thenReturn(List.of(new Object[] { 1, 1L }, new Object[] { 2, 1L }));

        var response = service.setRewatchEpisodeWatched(
                userId, "tv", 202, 1, 2, new EpisodeProgressRequest(true));

        assertTrue(response.passCompleted());
        assertEquals(1, response.seasonRewatches());
        assertEquals(1, response.showRewatches());
        verify(activityPostService).postEpisodeRewatched(userId, media, entry, 1, 2);
        verify(activityPostService).postSeasonRewatched(userId, media, entry, 1);
        verify(activityPostService).postShowRewatched(userId, media, entry);
    }

    @Test
    void pageForUserCapsPageSizeAtFiftyAndReturnsPagedMetadata() {
        PagedLibraryHarness harness = pagedLibraryHarness(LibraryStatus.completed, MediaKind.movie);
        when(harness.jdbcTemplate().queryForObject(anyString(), eq(Long.class), any(Object[].class)))
                .thenReturn(120L);
        when(harness.jdbcTemplate().query(anyString(), any(RowMapper.class), any(Object[].class)))
                .thenReturn(List.of(harness.entryId()));

        var response = harness.service().pageForUser(
                harness.userId(),
                MediaKind.movie,
                LibraryStatus.completed,
                "default",
                "desc",
                0,
                100
        );

        assertEquals(0, response.page());
        assertEquals(50, response.size());
        assertEquals(120, response.totalElements());
        assertEquals(3, response.totalPages());
        assertFalse(response.last());
        assertEquals(1, response.content().size());

        ArgumentCaptor<Object[]> argsCaptor = ArgumentCaptor.forClass(Object[].class);
        verify(harness.jdbcTemplate()).query(anyString(), any(RowMapper.class), argsCaptor.capture());
        Object[] args = argsCaptor.getValue();
        assertEquals(50, args[3]);
        assertEquals(0, args[4]);
    }

    @Test
    void pageForUserUsesDefaultSortSql() {
        String sql = capturedPageSqlForSort("default", "desc", LibraryStatus.completed, MediaKind.movie);

        assertTrue(sql.contains("le.last_interacted_at desc nulls last"));
        assertTrue(sql.contains("le.last_interacted_at desc, le.id desc"));
    }

    @Test
    void pageForUserUsesReleaseSortSql() {
        String sql = capturedPageSqlForSort("release", "asc", LibraryStatus.completed, MediaKind.movie);

        assertTrue(sql.contains("coalesce(m.release_date, make_date(m.release_year, 1, 1)) asc nulls last"));
        assertTrue(sql.contains("le.last_interacted_at desc, le.id desc"));
    }

    @Test
    void pageForUserUsesWatchedSortSql() {
        String completedSql = normalizeSql(capturedPageSqlForSort("watched", "desc", LibraryStatus.completed, MediaKind.tv));
        String planningSql = normalizeSql(capturedPageSqlForSort("watched", "desc", LibraryStatus.planning, MediaKind.tv));

        assertTrue(completedSql.contains("case when le.status = 'completed' then le.completed_at"));
        assertTrue(completedSql.contains("when le.status in ('watching', 'paused', 'dropped') then le.started_at"));
        assertTrue(completedSql.contains("end desc nulls last"));
        assertTrue(planningSql.contains("case when le.status = 'completed' then le.completed_at"));
    }

    @Test
    void pageForUserUsesRatingSortSql() {
        String sql = capturedPageSqlForSort("rating", "asc", LibraryStatus.completed, MediaKind.movie);

        assertTrue(sql.contains("le.score asc nulls last"));
        assertTrue(sql.contains("le.last_interacted_at desc, le.id desc"));
    }

    @Test
    void countsForUserReturnsAllStatusTotalsForMediaKind() {
        PagedLibraryHarness harness = pagedLibraryHarness(LibraryStatus.completed, MediaKind.tv);
        when(harness.jdbcTemplate().query(anyString(), any(RowMapper.class), any(Object[].class)))
                .thenReturn(List.of(
                        new Object[] { "watching", 2L },
                        new Object[] { "completed", 55L },
                        new Object[] { "planning", 4L },
                        new Object[] { "paused", 1L },
                        new Object[] { "dropped", 1L }
                ));

        var counts = harness.service().countsForUser(harness.userId(), MediaKind.tv);

        assertEquals(63, counts.all());
        assertEquals(2, counts.watching());
        assertEquals(55, counts.completed());
        assertEquals(4, counts.planning());
        assertEquals(1, counts.paused());
        assertEquals(1, counts.dropped());
    }

    @Test
    void pageForUserDoesNotCallCatalogWhenCachedAiredSeasonCountExists() {
        PagedLibraryHarness harness = pagedLibraryHarness(LibraryStatus.watching, MediaKind.tv);
        when(harness.jdbcTemplate().queryForObject(anyString(), eq(Long.class), any(Object[].class)))
                .thenReturn(1L);
        when(harness.jdbcTemplate().query(anyString(), any(RowMapper.class), any(Object[].class)))
                .thenReturn(List.of(harness.entryId()));

        var response = harness.service().pageForUser(
                harness.userId(),
                MediaKind.tv,
                LibraryStatus.watching,
                "default",
                "desc",
                0,
                50
        );

        assertEquals(1, response.content().size());
        assertEquals(6, response.content().getFirst().seasonCount());
        assertEquals(4, response.content().getFirst().airedSeasonCount());
        assertNull(response.content().getFirst().hasUnwatchedAiredEpisode());
        verify(harness.catalogService(), never()).getMediaDetail(anyString(), anyInt());
        verify(harness.catalogService(), never()).getSeasonEpisodes(anyString(), anyInt(), anyInt());
        verify(harness.mediaCatalogService(), never()).refreshMissingReleaseMetadata(any());
    }

    @Test
    void pageForUserUsesAiredSeasonCountWhenCachedMetadataOnlyHasTotalSeasons() {
        PagedLibraryHarness harness = pagedLibraryHarness(
                LibraryStatus.watching,
                MediaKind.tv,
                "{\"seasonCount\":2}"
        );
        when(harness.jdbcTemplate().queryForObject(anyString(), eq(Long.class), any(Object[].class)))
                .thenReturn(1L);
        when(harness.jdbcTemplate().query(anyString(), any(RowMapper.class), any(Object[].class)))
                .thenReturn(List.of(harness.entryId()));
        when(harness.catalogService().getMediaDetail("tv", 202)).thenReturn(mediaDetail(
                "tv",
                "Paged Title",
                "Returning Series",
                "2022-01-28",
                List.of(
                        new MediaSeasonResponse(1, "Season 1", 12, null, null, null, null, "2022-01-28"),
                        new MediaSeasonResponse(2, "Season 2", 0, null, null, null, null, "2099-01-01")
                )
        ));

        var response = harness.service().pageForUser(
                harness.userId(),
                MediaKind.tv,
                LibraryStatus.watching,
                "default",
                "desc",
                0,
                50
        );

        assertEquals(1, response.content().size());
        assertEquals(2, response.content().getFirst().seasonCount());
        assertEquals(1, response.content().getFirst().airedSeasonCount());
    }

    private String capturedPageSqlForSort(
            String sort,
            String direction,
            LibraryStatus status,
            MediaKind mediaKind
    ) {
        PagedLibraryHarness harness = pagedLibraryHarness(status, mediaKind);
        when(harness.jdbcTemplate().queryForObject(anyString(), eq(Long.class), any(Object[].class)))
                .thenReturn(1L);
        when(harness.jdbcTemplate().query(anyString(), any(RowMapper.class), any(Object[].class)))
                .thenReturn(List.of(harness.entryId()));

        harness.service().pageForUser(harness.userId(), mediaKind, status, sort, direction, 0, 50);

        ArgumentCaptor<String> sqlCaptor = ArgumentCaptor.forClass(String.class);
        verify(harness.jdbcTemplate()).query(sqlCaptor.capture(), any(RowMapper.class), any(Object[].class));
        return sqlCaptor.getValue();
    }

    private String normalizeSql(String sql) {
        return sql.replaceAll("\\s+", " ").trim();
    }

    private PagedLibraryHarness pagedLibraryHarness(LibraryStatus status, MediaKind mediaKind) {
        return pagedLibraryHarness(
                status,
                mediaKind,
                mediaKind == MediaKind.tv ? "{\"seasonCount\":6,\"airedSeasonCount\":4}" : null
        );
    }

    private PagedLibraryHarness pagedLibraryHarness(LibraryStatus status, MediaKind mediaKind, String metadata) {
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
        MediaEntity media = new MediaEntity(mediaKind, mediaKind == MediaKind.movie ? 101 : 202, "Paged Title");
        media.setReleaseYear(2026);
        media.setReleaseDate(LocalDate.parse("2026-01-18"));
        if (metadata != null) {
            media.setMetadata(metadata);
        }
        ReflectionTestUtils.setField(media, "id", mediaId);
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, status);
        ReflectionTestUtils.setField(entry, "id", entryId);
        entry.setScore(java.math.BigDecimal.valueOf(8.0));
        entry.setStartedAt(OffsetDateTime.parse("2026-01-01T00:00:00Z"));
        entry.setCompletedAt(OffsetDateTime.parse("2026-01-18T00:00:00Z"));
        entry.setLastInteractedAt(OffsetDateTime.parse("2026-02-01T00:00:00Z"));

        when(libraryEntryRepository.findAllById(List.of(entryId))).thenReturn(List.of(entry));
        when(mediaRepository.findAllById(List.of(mediaId))).thenReturn(List.of(media));
        when(seasonProgressRepository.findByLibraryEntryIdInOrderBySeasonNumberAsc(List.of(entryId)))
                .thenReturn(List.of());
        when(episodeProgressRepository.countWatchedByLibraryEntryIds(List.of(entryId)))
                .thenReturn(List.of());

        return new PagedLibraryHarness(
                service,
                mediaCatalogService,
                catalogService,
                jdbcTemplate,
                userId,
                entryId
        );
    }

    private LibraryHarness libraryHarness(MediaKind kind, long tmdbId, String title) {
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
        MediaEntity media = new MediaEntity(kind, tmdbId, title);
        ReflectionTestUtils.setField(media, "id", mediaId);

        when(mediaCatalogService.resolveOrCreate(kind, tmdbId)).thenReturn(media);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, mediaId)).thenReturn(Optional.empty());
        when(libraryEntryRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(seasonProgressRepository.findByLibraryEntryIdAndSeasonNumber(any(), anyInt())).thenReturn(Optional.empty());
        when(seasonProgressRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        return new LibraryHarness(service, catalogService, userId);
    }

    private MediaDetailResponse mediaDetail(
            String mediaType,
            String title,
            String status,
            String releaseDate,
            List<MediaSeasonResponse> seasons
    ) {
        return new MediaDetailResponse(
                101,
                mediaType,
                title,
                title,
                "Overview",
                status,
                releaseDate,
                List.of(),
                null,
                seasons.size(),
                0,
                null,
                null,
                null,
                null,
                null,
                null,
                null,
                null,
                null,
                null,
                List.of(),
                List.of(),
                seasons,
                "main",
                null,
                null,
                null
        );
    }

    private record LibraryHarness(
            LibraryService service,
            CatalogService catalogService,
            UUID userId
    ) {
    }

    private record PagedLibraryHarness(
            LibraryService service,
            MediaCatalogService mediaCatalogService,
            CatalogService catalogService,
            JdbcTemplate jdbcTemplate,
            UUID userId,
            UUID entryId
    ) {
    }
}
