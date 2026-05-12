package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertSame;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.repository.MediaRepository;
import java.time.LocalDate;
import java.util.Optional;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import tools.jackson.databind.ObjectMapper;

class MediaCatalogServiceTest {

    @Test
    void flushesNewMediaBeforeReturningSoJdbcCallersCanUseTheId() throws Exception {
        MediaRepository mediaRepository = mock(MediaRepository.class);
        TmdbGateway tmdbGateway = mock(TmdbGateway.class);
        when(mediaRepository.findByMediaTypeAndTmdbId(MediaKind.movie, 101))
                .thenReturn(Optional.empty());
        when(tmdbGateway.getMediaDetail("movie", 101))
                .thenReturn(new ObjectMapper().readTree("""
                        {
                          "title": "The Quiet Hour",
                          "original_title": "The Quiet Hour",
                          "overview": "A careful little thriller.",
                          "release_date": "2026-05-01",
                          "poster_path": "/quiet.jpg",
                          "backdrop_path": "/quiet-backdrop.jpg",
                          "vote_average": 7.34,
                          "vote_count": 128,
                          "runtime": 102,
                          "genres": [{"name": "Drama"}]
                        }
                        """));
        when(mediaRepository.saveAndFlush(any(MediaEntity.class)))
                .thenAnswer(invocation -> invocation.getArgument(0));

        new MediaCatalogService(mediaRepository, tmdbGateway)
                .resolveOrCreate(MediaKind.movie, 101);

        ArgumentCaptor<MediaEntity> mediaCaptor = ArgumentCaptor.forClass(MediaEntity.class);
        verify(mediaRepository).saveAndFlush(mediaCaptor.capture());
        assertEquals("The Quiet Hour", mediaCaptor.getValue().getTitle());
        assertEquals(LocalDate.parse("2026-05-01"), mediaCaptor.getValue().getReleaseDate());
    }

    @Test
    void refreshesMissingReleaseMetadataForExistingMedia() throws Exception {
        MediaRepository mediaRepository = mock(MediaRepository.class);
        TmdbGateway tmdbGateway = mock(TmdbGateway.class);
        MediaEntity media = new MediaEntity(MediaKind.movie, 550, "Fight Club");

        when(tmdbGateway.getMediaDetail("movie", 550))
                .thenReturn(new ObjectMapper().readTree("""
                        {
                          "title": "Fight Club",
                          "release_date": "1999-10-15"
                        }
                        """));
        when(mediaRepository.saveAndFlush(media)).thenReturn(media);

        MediaEntity refreshed = new MediaCatalogService(mediaRepository, tmdbGateway)
                .refreshMissingReleaseMetadata(media);

        assertSame(media, refreshed);
        assertEquals(LocalDate.parse("1999-10-15"), refreshed.getReleaseDate());
        assertEquals(1999, refreshed.getReleaseYear());
        verify(mediaRepository).saveAndFlush(media);
    }

    @Test
    void keepsExistingMediaWhenReleaseMetadataRefreshFails() {
        MediaRepository mediaRepository = mock(MediaRepository.class);
        TmdbGateway tmdbGateway = mock(TmdbGateway.class);
        MediaEntity media = new MediaEntity(MediaKind.movie, 9552, "The Exorcist");

        when(tmdbGateway.getMediaDetail("movie", 9552)).thenThrow(new RuntimeException("TMDB unavailable"));

        MediaEntity refreshed = new MediaCatalogService(mediaRepository, tmdbGateway)
                .refreshMissingReleaseMetadata(media);

        assertSame(media, refreshed);
        assertNull(refreshed.getReleaseDate());
        assertNull(refreshed.getReleaseYear());
        verify(mediaRepository, never()).saveAndFlush(any(MediaEntity.class));
    }
}
