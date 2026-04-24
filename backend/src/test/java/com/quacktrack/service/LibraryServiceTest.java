package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import com.quacktrack.dto.response.AiringSoonResponse;
import com.quacktrack.dto.response.SeasonEpisodeResponse;
import com.quacktrack.entity.LibraryEntryEntity;
import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.enums.LibraryStatus;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.repository.EpisodeProgressRepository;
import com.quacktrack.repository.LibraryEntryRepository;
import com.quacktrack.repository.MediaRepository;
import com.quacktrack.repository.SeasonProgressRepository;
import java.time.LocalDate;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.test.util.ReflectionTestUtils;
import tools.jackson.databind.ObjectMapper;

class LibraryServiceTest {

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
