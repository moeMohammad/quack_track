package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.quacktrack.dto.response.ActorSummaryResponse;
import com.quacktrack.dto.response.CollectionDetailResponse;
import com.quacktrack.dto.response.CollectionItemResponse;
import com.quacktrack.dto.response.EpisodeDetailResponse;
import com.quacktrack.dto.response.FeedMediaSummaryResponse;
import com.quacktrack.dto.response.MediaCastResponse;
import com.quacktrack.dto.response.MediaDetailResponse;
import com.quacktrack.dto.response.MediaSeasonResponse;
import com.quacktrack.dto.response.ProfileStatsResponse;
import com.quacktrack.dto.response.ReviewResponse;
import com.quacktrack.dto.response.SeoRenderResponse;
import com.quacktrack.dto.response.UserProfileResponse;
import com.quacktrack.dto.response.UserSummaryResponse;
import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.entity.enums.MediaVariant;
import com.quacktrack.repository.MediaRepository;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.test.util.ReflectionTestUtils;

class SeoServiceTest {

    @Test
    void browsePayloadUsesPublicHomepageMetadata() {
        SeoService service = new SeoService(
                mock(CatalogService.class),
                mock(UserProfileService.class),
                mock(ReviewService.class),
                mock(CollectionService.class),
                mock(MediaRepository.class)
        );

        SeoRenderResponse response = service.renderForPath("/browse");

        assertEquals("QuackTrack | Track Movies, TV Shows & Discover What to Watch", response.title());
        assertEquals("Track movies and TV shows on QuackTrack, discover what to watch next, follow community reviews, and keep your watchlist in one place.", response.description());
        assertEquals("/browse", response.canonicalPath());
        assertEquals("index,follow", response.robots());
        assertEquals("website", response.snapshot().kind());
        assertEquals("QuackTrack", response.snapshot().title());
        assertEquals("WebSite", response.structuredData().getFirst().get("@type"));
    }

    @Test
    void mediaPayloadIncludesMetadataStructuredDataAndCrawlerSnapshot() {
        CatalogService catalogService = mock(CatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        MediaEntity localMedia = new MediaEntity(MediaKind.tv, 202, "Northwind");
        ReflectionTestUtils.setField(localMedia, "id", UUID.fromString("22222222-2222-2222-2222-222222222222"));
        localMedia.setReleaseYear(2025);
        when(mediaRepository.findByMediaTypeAndTmdbIdAndMediaVariant(MediaKind.tv, 202, MediaVariant.main)).thenReturn(Optional.of(localMedia));
        when(catalogService.getMediaDetail("tv", 202)).thenReturn(new MediaDetailResponse(
                202,
                "tv",
                "Northwind",
                "Northwind",
                "Cold open mystery.",
                "Returning Series",
                List.of("Mystery"),
                52,
                2,
                16,
                "Lumen+",
                "US",
                "TV-MA",
                "/northwind.jpg",
                "/northwind-bg.jpg",
                8.4,
                84,
                1200,
                9.1,
                3L,
                List.of(new MediaCastResponse(2, "Jude Okafor", "Samuel Reyes", "/jude.jpg")),
                List.of("winter"),
                List.of(new MediaSeasonResponse(1, "Season 1", 8, "/s1.jpg", 8.2, 9.1, 3L))
        ));
        SeoService service = new SeoService(
                catalogService,
                mock(UserProfileService.class),
                mock(ReviewService.class),
                mock(CollectionService.class),
                mediaRepository
        );

        SeoRenderResponse response = service.renderForPath("/tv/202-northwind");

        assertEquals("Northwind (2025) - Cast, Reviews & Watchlist | QuackTrack", response.title());
        assertEquals("/tv/202-northwind", response.canonicalPath());
        assertEquals(null, response.redirectPath());
        assertEquals("https://image.tmdb.org/t/p/w500/northwind.jpg", response.imageUrl());
        assertEquals("TVSeries", response.structuredData().getFirst().get("@type"));
        assertEquals("Northwind", response.snapshot().title());
        assertEquals("Cold open mystery.", response.snapshot().summary());
        assertEquals("Jude Okafor as Samuel Reyes", response.snapshot().links().getFirst().label());
        assertNotNull(response.structuredData().getFirst().get("aggregateRating"));
    }

    @Test
    void mediaPayloadRedirectsLegacyIdOnlyRouteToCanonicalSlug() {
        CatalogService catalogService = mock(CatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        when(mediaRepository.findByMediaTypeAndTmdbIdAndMediaVariant(MediaKind.movie, 101, MediaVariant.main)).thenReturn(Optional.empty());
        when(catalogService.getMediaDetail("movie", 101)).thenReturn(new MediaDetailResponse(
                101,
                "movie",
                "The Quiet Hour",
                "The Quiet Hour",
                "A precise mystery.",
                "Released",
                List.of("Mystery"),
                102,
                null,
                null,
                "QuackTrack Studios",
                "US",
                "PG-13",
                "/quiet.jpg",
                "/quiet-bg.jpg",
                7.7,
                77,
                400,
                8.6,
                9L,
                List.of(),
                List.of(),
                List.of()
        ));
        SeoService service = new SeoService(
                catalogService,
                mock(UserProfileService.class),
                mock(ReviewService.class),
                mock(CollectionService.class),
                mediaRepository
        );

        SeoRenderResponse response = service.renderForPath("/media/movie/101");

        assertEquals("/movie/101-the-quiet-hour", response.canonicalPath());
        assertEquals("/movie/101-the-quiet-hour", response.redirectPath());
    }

    @Test
    void mediaPayloadCachesMissingMediaLocallyForSitemaps() {
        CatalogService catalogService = mock(CatalogService.class);
        MediaRepository mediaRepository = mock(MediaRepository.class);
        when(mediaRepository.findByMediaTypeAndTmdbIdAndMediaVariant(MediaKind.movie, 101, MediaVariant.main)).thenReturn(Optional.empty());
        when(catalogService.getMediaDetail("movie", 101)).thenReturn(new MediaDetailResponse(
                101,
                "movie",
                "The Quiet Hour",
                "The Quiet Hour",
                "A precise mystery.",
                "Released",
                List.of("Mystery"),
                102,
                null,
                null,
                "QuackTrack Studios",
                "US",
                "PG-13",
                "/quiet.jpg",
                "/quiet-bg.jpg",
                7.7,
                77,
                400,
                8.6,
                9L,
                List.of(),
                List.of(),
                List.of()
        ));
        SeoService service = new SeoService(
                catalogService,
                mock(UserProfileService.class),
                mock(ReviewService.class),
                mock(CollectionService.class),
                mediaRepository
        );

        service.renderForPath("/movie/101-the-quiet-hour");

        ArgumentCaptor<MediaEntity> mediaCaptor = ArgumentCaptor.forClass(MediaEntity.class);
        verify(mediaRepository).save(mediaCaptor.capture());
        MediaEntity saved = mediaCaptor.getValue();
        assertEquals(MediaKind.movie, saved.getMediaType());
        assertEquals(101, saved.getTmdbId());
        assertEquals(MediaVariant.main, saved.getMediaVariant());
        assertEquals("The Quiet Hour", saved.getTitle());
        assertEquals("/quiet.jpg", saved.getPosterPath());
    }

    @Test
    void specialsPayloadUsesTvSeasonStructuredData() {
        CatalogService catalogService = mock(CatalogService.class);
        when(catalogService.getSpecialsDetail(202)).thenReturn(new MediaDetailResponse(
                202,
                "tv",
                "Northwind: Specials",
                "Northwind: Specials",
                "Behind the scenes and one-off stories.",
                "Returning Series",
                List.of("Mystery"),
                52,
                1,
                2,
                "Lumen+",
                "US",
                "TV-MA",
                "/specials.jpg",
                "/northwind-bg.jpg",
                8.4,
                84,
                1200,
                9.1,
                3L,
                List.of(),
                List.of(),
                List.of(new MediaSeasonResponse(0, "Specials", 2, "/specials.jpg", 8.4, null, null)),
                "specials",
                "Northwind",
                null
        ));
        SeoService service = new SeoService(
                catalogService,
                mock(UserProfileService.class),
                mock(ReviewService.class),
                mock(CollectionService.class),
                mock(MediaRepository.class)
        );

        SeoRenderResponse response = service.renderForPath("/tv/202-northwind/specials");

        assertEquals("Northwind: Specials - Reviews & Watchlist | QuackTrack", response.title());
        assertEquals("/tv/202-northwind/specials", response.canonicalPath());
        assertEquals("TVSeason", response.structuredData().getFirst().get("@type"));
        assertEquals(0, response.structuredData().getFirst().get("seasonNumber"));
    }

    @Test
    void seasonZeroEpisodeRedirectsToSpecialEpisodeCanonicalPath() {
        CatalogService catalogService = mock(CatalogService.class);
        when(catalogService.getMediaDetail("tv", 202)).thenReturn(new MediaDetailResponse(
                202,
                "tv",
                "Northwind",
                "Northwind",
                "Cold open mystery.",
                "Returning Series",
                List.of("Mystery"),
                52,
                1,
                8,
                "Lumen+",
                "US",
                "TV-MA",
                "/northwind.jpg",
                "/northwind-bg.jpg",
                8.4,
                84,
                1200,
                9.1,
                3L,
                List.of(),
                List.of(),
                List.of(new MediaSeasonResponse(1, "Season 1", 8, "/s1.jpg", 8.2, null, null))
        ));
        when(catalogService.getSeasonEpisode("tv", 202, 0, 1)).thenReturn(new EpisodeDetailResponse(
                5001,
                0,
                1,
                "Atom Eve",
                "A special chapter.",
                "2025-12-01",
                44,
                8.8,
                "/atom-eve.jpg",
                "special"
        ));
        SeoService service = new SeoService(
                catalogService,
                mock(UserProfileService.class),
                mock(ReviewService.class),
                mock(CollectionService.class),
                mock(MediaRepository.class)
        );

        SeoRenderResponse response = service.renderForPath("/tv/202-northwind/season/0/episode/1-atom-eve");

        assertEquals("/tv/202-northwind/specials/episode/1-atom-eve", response.canonicalPath());
        assertEquals("/tv/202-northwind/specials/episode/1-atom-eve", response.redirectPath());
        assertEquals("TVEpisode", response.structuredData().getFirst().get("@type"));
    }

    @Test
    void profilePayloadUsesExistingProfileStats() {
        UserProfileService userProfileService = mock(UserProfileService.class);
        UUID userId = UUID.fromString("11111111-1111-1111-1111-111111111111");
        when(userProfileService.getProfile("Duck Fan", null)).thenReturn(new UserProfileResponse(
                userId,
                "Duck Fan",
                "user",
                "Keeps a careful watchlist.",
                "https://cdn.quacktrack.test/duck.webp",
                null,
                true,
                OffsetDateTime.parse("2026-01-01T00:00:00Z"),
                12,
                5,
                false,
                false,
                new ProfileStatsResponse(2, 4, 31, 8.2, 2.5, 1, 5, 0, 0, 0, 2),
                "public"
        ));
        SeoService service = new SeoService(
                mock(CatalogService.class),
                userProfileService,
                mock(ReviewService.class),
                mock(CollectionService.class),
                mock(MediaRepository.class)
        );

        SeoRenderResponse response = service.renderForPath("/user/Duck%20Fan");

        assertEquals("Duck Fan's Movie & TV Profile | QuackTrack", response.title());
        assertEquals("/user/Duck%20Fan", response.canonicalPath());
        assertEquals(null, response.redirectPath());
        assertEquals("https://cdn.quacktrack.test/duck.webp", response.imageUrl());
        assertEquals("Person", response.structuredData().getFirst().get("@type"));
        assertEquals("6 logged titles", response.snapshot().facts().getFirst());
    }

    @Test
    void profilePayloadNoindexesThinProfiles() {
        UserProfileService userProfileService = mock(UserProfileService.class);
        UUID userId = UUID.fromString("11111111-1111-1111-1111-111111111111");
        when(userProfileService.getProfile("Thin Fan", null)).thenReturn(new UserProfileResponse(
                userId,
                "Thin Fan",
                "user",
                "",
                null,
                null,
                true,
                OffsetDateTime.parse("2026-01-01T00:00:00Z"),
                0,
                0,
                false,
                false,
                new ProfileStatsResponse(2, 2, 0, null, 0.0, 0, 0, 4, 0, 0, 1),
                "public"
        ));
        SeoService service = new SeoService(
                mock(CatalogService.class),
                userProfileService,
                mock(ReviewService.class),
                mock(CollectionService.class),
                mock(MediaRepository.class)
        );

        SeoRenderResponse response = service.renderForPath("/user/Thin%20Fan");

        assertEquals("noindex,follow", response.robots());
    }

    @Test
    void profilePayloadNoindexesRestrictedVisibility() {
        UserProfileService userProfileService = mock(UserProfileService.class);
        UUID userId = UUID.fromString("11111111-1111-1111-1111-111111111111");
        when(userProfileService.getProfile("Private Fan", null)).thenReturn(new UserProfileResponse(
                userId,
                "Private Fan",
                "user",
                "",
                null,
                null,
                true,
                OffsetDateTime.parse("2026-01-01T00:00:00Z"),
                0,
                0,
                false,
                false,
                new ProfileStatsResponse(3, 3, 0, null, 0.0, 0, 0, 6, 0, 0, 1),
                "friends_only"
        ));
        SeoService service = new SeoService(
                mock(CatalogService.class),
                userProfileService,
                mock(ReviewService.class),
                mock(CollectionService.class),
                mock(MediaRepository.class)
        );

        SeoRenderResponse response = service.renderForPath("/user/Private%20Fan");

        assertEquals("noindex,follow", response.robots());
    }

    @Test
    void userReviewPaginationBeyondPageFiveNoindexes() {
        UserProfileService userProfileService = mock(UserProfileService.class);
        UUID userId = UUID.fromString("11111111-1111-1111-1111-111111111111");
        when(userProfileService.getProfile("Duck Fan", null)).thenReturn(new UserProfileResponse(
                userId,
                "Duck Fan",
                "user",
                "",
                null,
                null,
                true,
                OffsetDateTime.parse("2026-01-01T00:00:00Z"),
                0,
                0,
                false,
                false,
                new ProfileStatsResponse(3, 3, 0, null, 0.0, 0, 0, 6, 0, 0, 1),
                "public"
        ));
        SeoService service = new SeoService(
                mock(CatalogService.class),
                userProfileService,
                mock(ReviewService.class),
                mock(CollectionService.class),
                mock(MediaRepository.class)
        );

        SeoRenderResponse response = service.renderForPath("/user/Duck%20Fan/reviews?page=6");

        assertEquals("noindex,follow", response.robots());
        assertEquals("/user/Duck%20Fan/reviews", response.canonicalPath());
    }

    @Test
    void collectionPayloadNoindexesRestrictedVisibility() {
        CollectionService collectionService = mock(CollectionService.class);
        when(collectionService.getUserCollection("Duck Fan", "private-list", null)).thenReturn(new CollectionDetailResponse(
                UUID.fromString("55555555-5555-5555-5555-555555555555"),
                new UserSummaryResponse(UUID.fromString("11111111-1111-1111-1111-111111111111"), "Duck Fan", null),
                "Private List",
                "private-list",
                "Friends only picks.",
                1,
                List.of(new CollectionItemResponse(
                        UUID.fromString("66666666-6666-6666-6666-666666666666"),
                        "movie",
                        101,
                        "The Quiet Hour",
                        2024,
                        "/quiet.jpg",
                        null,
                        0,
                        "2026-02-01T00:00:00Z"
                )),
                "2026-02-01T00:00:00Z",
                "2026-02-02T00:00:00Z",
                false,
                "friends_only"
        ));
        SeoService service = new SeoService(
                mock(CatalogService.class),
                mock(UserProfileService.class),
                mock(ReviewService.class),
                collectionService,
                mock(MediaRepository.class)
        );

        SeoRenderResponse response = service.renderForPath("/user/Duck%20Fan/collection/private-list");

        assertEquals("noindex,follow", response.robots());
    }

    @Test
    void reviewPayloadNestsReviewStructuredData() {
        ReviewService reviewService = mock(ReviewService.class);
        UUID reviewId = UUID.fromString("33333333-3333-3333-3333-333333333333");
        when(reviewService.getReview(null, reviewId)).thenReturn(new ReviewResponse(
                reviewId,
                new ActorSummaryResponse(
                        UUID.fromString("44444444-4444-4444-4444-444444444444"),
                        "Duck Fan",
                        null,
                        "user"
                ),
                new FeedMediaSummaryResponse("movie", 101, "The Quiet Hour", "/quiet.jpg"),
                "media",
                null,
                null,
                "good",
                "A precise and beautifully staged mystery.",
                OffsetDateTime.parse("2026-02-01T00:00:00Z"),
                OffsetDateTime.parse("2026-02-02T00:00:00Z"),
                8,
                1,
                0.72,
                null,
                false,
                "public"
        ));
        SeoService service = new SeoService(
                mock(CatalogService.class),
                mock(UserProfileService.class),
                reviewService,
                mock(CollectionService.class),
                mock(MediaRepository.class)
        );

        SeoRenderResponse response = service.renderForPath("/reviews/33333333-3333-3333-3333-333333333333");

        assertEquals("Duck Fan's Review of The Quiet Hour | QuackTrack", response.title());
        assertEquals("https://image.tmdb.org/t/p/w500/quiet.jpg", response.imageUrl());
        assertEquals("Review", response.structuredData().getFirst().get("@type"));
        assertEquals("A precise and beautifully staged mystery.", response.snapshot().summary());
    }

    @Test
    void reviewPayloadNoindexesRestrictedVisibility() {
        ReviewService reviewService = mock(ReviewService.class);
        UUID reviewId = UUID.fromString("33333333-3333-3333-3333-333333333333");
        when(reviewService.getReview(null, reviewId)).thenReturn(new ReviewResponse(
                reviewId,
                new ActorSummaryResponse(
                        UUID.fromString("44444444-4444-4444-4444-444444444444"),
                        "Duck Fan",
                        null,
                        "user"
                ),
                new FeedMediaSummaryResponse("movie", 101, "The Quiet Hour", "/quiet.jpg"),
                "media",
                null,
                null,
                "good",
                "A private note.",
                OffsetDateTime.parse("2026-02-01T00:00:00Z"),
                OffsetDateTime.parse("2026-02-02T00:00:00Z"),
                0,
                0,
                0.0,
                null,
                false,
                "private"
        ));
        SeoService service = new SeoService(
                mock(CatalogService.class),
                mock(UserProfileService.class),
                reviewService,
                mock(CollectionService.class),
                mock(MediaRepository.class)
        );

        SeoRenderResponse response = service.renderForPath("/reviews/33333333-3333-3333-3333-333333333333");

        assertEquals("noindex,follow", response.robots());
    }
}
