package com.quacktrack.config;

import java.util.List;
import org.springframework.cache.CacheManager;
import org.springframework.cache.annotation.EnableCaching;
import org.springframework.cache.concurrent.ConcurrentMapCacheManager;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.scheduling.annotation.EnableScheduling;

@Configuration
@EnableCaching
@EnableScheduling
public class SeoCacheConfig {

    public static final List<String> SEO_CACHE_NAMES = List.of(
            "seoRobots",
            "seoSitemapIndex",
            "seoMediaSitemaps",
            "seoUserSitemaps"
    );

    @Bean
    CacheManager cacheManager() {
        return new ConcurrentMapCacheManager(SEO_CACHE_NAMES.toArray(String[]::new));
    }
}
