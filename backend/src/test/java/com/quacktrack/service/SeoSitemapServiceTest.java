package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import com.quacktrack.config.SeoProperties;
import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.repository.MediaRepository;
import com.quacktrack.repository.UserRepository;
import java.time.OffsetDateTime;
import java.util.List;
import org.junit.jupiter.api.Test;
import org.springframework.test.util.ReflectionTestUtils;
import org.springframework.web.server.ResponseStatusException;

class SeoSitemapServiceTest {

    @Test
    void robotsTxtDisallowsPrivateAndQuerySearchRoutes() {
        SeoSitemapService service = service(mock(MediaRepository.class), mock(UserRepository.class), 5000);

        String robots = service.robotsTxt();

        assertEquals("""
                User-agent: *
                Allow: /
                Disallow: /settings/
                Disallow: /api/
                Disallow: /private/
                Disallow: /search?*
                Sitemap: https://quacktrack.test/sitemap_index.xml
                """, robots);
    }

    @Test
    void sitemapIndexReferencesEveryPaginatedMediaAndUserSitemap() {
        MediaRepository mediaRepository = mock(MediaRepository.class);
        UserRepository userRepository = mock(UserRepository.class);
        when(mediaRepository.countByMediaType(MediaKind.movie)).thenReturn(3L);
        when(mediaRepository.countByMediaType(MediaKind.tv)).thenReturn(1L);
        when(userRepository.countIndexableProfiles()).thenReturn(4L);
        SeoSitemapService service = service(mediaRepository, userRepository, 2);

        String xml = service.sitemapIndex();

        assertContains(xml, "https://quacktrack.test/sitemap_movies_1.xml");
        assertContains(xml, "https://quacktrack.test/sitemap_movies_2.xml");
        assertContains(xml, "https://quacktrack.test/sitemap_tv_1.xml");
        assertContains(xml, "https://quacktrack.test/sitemap_users_1.xml");
        assertContains(xml, "https://quacktrack.test/sitemap_users_2.xml");
    }

    @Test
    void sitemapIndexDoesNotReferenceEmptyChildSitemaps() {
        MediaRepository mediaRepository = mock(MediaRepository.class);
        UserRepository userRepository = mock(UserRepository.class);
        when(mediaRepository.countByMediaType(MediaKind.movie)).thenReturn(1L);
        when(mediaRepository.countByMediaType(MediaKind.tv)).thenReturn(0L);
        when(userRepository.countIndexableProfiles()).thenReturn(0L);
        SeoSitemapService service = service(mediaRepository, userRepository, 2);

        String xml = service.sitemapIndex();

        assertContains(xml, "https://quacktrack.test/sitemap_movies_1.xml");
        assertDoesNotContain(xml, "sitemap_tv_1.xml");
        assertDoesNotContain(xml, "sitemap_users_1.xml");
    }

    @Test
    void mediaSitemapBuildsCanonicalSlugUrlsAndLastModifiedDates() {
        MediaRepository mediaRepository = mock(MediaRepository.class);
        MediaEntity quietHour = media(MediaKind.movie, 101, "The Quiet Hour", "2026-01-02T03:04:05Z");
        when(mediaRepository.findByMediaTypeOrderByUpdatedAtDesc(any(), any())).thenReturn(List.of(quietHour));
        SeoSitemapService service = service(mediaRepository, mock(UserRepository.class), 5000);

        String xml = service.mediaSitemap(MediaKind.movie, 1);

        assertContains(xml, "https://quacktrack.test/movie/101-the-quiet-hour");
        assertContains(xml, "<lastmod>2026-01-02T03:04:05Z</lastmod>");
        assertContains(xml, "<changefreq>weekly</changefreq>");
    }

    @Test
    void userSitemapBuildsEncodedProfileUrlsForActiveUsers() {
        UserRepository userRepository = mock(UserRepository.class);
        UserEntity user = user("duck@example.com", "Duck Fan", "2026-02-03T04:05:06Z");
        when(userRepository.findIndexableProfilesOrderByUpdatedAtDesc(any())).thenReturn(List.of(user));
        SeoSitemapService service = service(mock(MediaRepository.class), userRepository, 5000);

        String xml = service.userSitemap(1);

        assertContains(xml, "https://quacktrack.test/user/Duck%20Fan");
        assertContains(xml, "<lastmod>2026-02-03T04:05:06Z</lastmod>");
    }

    @Test
    void sitemapPagesMustBeOneBased() {
        SeoSitemapService service = service(mock(MediaRepository.class), mock(UserRepository.class), 5000);

        assertThrows(ResponseStatusException.class, () -> service.mediaSitemap(MediaKind.movie, 0));
        assertThrows(ResponseStatusException.class, () -> service.userSitemap(0));
    }

    private SeoSitemapService service(MediaRepository mediaRepository, UserRepository userRepository, int pageSize) {
        return new SeoSitemapService(
                mediaRepository,
                userRepository,
                new SeoProperties("https://quacktrack.test/", pageSize, 3600)
        );
    }

    private MediaEntity media(MediaKind mediaKind, long tmdbId, String title, String updatedAt) {
        MediaEntity media = new MediaEntity(mediaKind, tmdbId, title);
        ReflectionTestUtils.setField(media, "updatedAt", OffsetDateTime.parse(updatedAt));
        return media;
    }

    private UserEntity user(String email, String username, String updatedAt) {
        UserEntity user = new UserEntity(email, username, "", null, null);
        ReflectionTestUtils.setField(user, "updatedAt", OffsetDateTime.parse(updatedAt));
        return user;
    }

    private void assertContains(String actual, String expected) {
        org.junit.jupiter.api.Assertions.assertTrue(actual.contains(expected), () -> "Expected XML to contain: " + expected + "\n" + actual);
    }

    private void assertDoesNotContain(String actual, String expected) {
        org.junit.jupiter.api.Assertions.assertFalse(actual.contains(expected), () -> "Expected XML not to contain: " + expected + "\n" + actual);
    }
}
