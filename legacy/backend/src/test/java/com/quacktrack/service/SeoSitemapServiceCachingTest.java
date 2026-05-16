package com.quacktrack.service;

import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.reset;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.quacktrack.config.SeoCacheConfig;
import com.quacktrack.config.SeoProperties;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.repository.MediaRepository;
import com.quacktrack.repository.UserRepository;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.cache.CacheManager;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.test.context.junit.jupiter.SpringJUnitConfig;

@SpringJUnitConfig(classes = {
        SeoSitemapService.class,
        SeoCacheConfig.class,
        SeoSitemapServiceCachingTest.TestConfig.class
})
class SeoSitemapServiceCachingTest {

    @Autowired
    SeoSitemapService service;

    @Autowired
    MediaRepository mediaRepository;

    @Autowired
    UserRepository userRepository;

    @Autowired
    CacheManager cacheManager;

    @BeforeEach
    void clearCachesAndMocks() {
        cacheManager.getCacheNames().forEach(name -> {
            org.springframework.cache.Cache cache = cacheManager.getCache(name);
            if (cache != null) {
                cache.clear();
            }
        });
        reset(mediaRepository, userRepository);
    }

    @Test
    void sitemapIndexIsCachedToAvoidRepeatedCounts() {
        when(mediaRepository.countByMediaType(MediaKind.movie)).thenReturn(1L);
        when(mediaRepository.countByMediaType(MediaKind.tv)).thenReturn(1L);
        when(userRepository.countIndexableProfiles()).thenReturn(1L);

        service.sitemapIndex();
        service.sitemapIndex();

        verify(mediaRepository, times(1)).countByMediaType(MediaKind.movie);
        verify(mediaRepository, times(1)).countByMediaType(MediaKind.tv);
        verify(userRepository, times(1)).countIndexableProfiles();
    }

    @Configuration
    static class TestConfig {
        @Bean
        MediaRepository mediaRepository() {
            return mock(MediaRepository.class);
        }

        @Bean
        UserRepository userRepository() {
            return mock(UserRepository.class);
        }

        @Bean
        SeoProperties seoProperties() {
            return new SeoProperties("https://quacktrack.test", 2, 3600);
        }
    }
}
