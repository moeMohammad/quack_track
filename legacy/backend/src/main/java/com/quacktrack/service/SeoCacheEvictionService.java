package com.quacktrack.service;

import com.quacktrack.config.SeoCacheConfig;
import org.springframework.cache.Cache;
import org.springframework.cache.CacheManager;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Service;

@Service
public class SeoCacheEvictionService {

    private final CacheManager cacheManager;

    public SeoCacheEvictionService(CacheManager cacheManager) {
        this.cacheManager = cacheManager;
    }

    @Scheduled(
            fixedDelayString = "${app.seo.cache-seconds:3600}000",
            initialDelayString = "${app.seo.cache-seconds:3600}000"
    )
    public void clearSeoCaches() {
        SeoCacheConfig.SEO_CACHE_NAMES.forEach(name -> {
            Cache cache = cacheManager.getCache(name);
            if (cache != null) {
                cache.clear();
            }
        });
    }

    @Scheduled(
            fixedDelayString = "${app.catalog.cache-seconds:900}000",
            initialDelayString = "${app.catalog.cache-seconds:900}000"
    )
    public void clearCatalogCaches() {
        SeoCacheConfig.CATALOG_CACHE_NAMES.forEach(name -> {
            Cache cache = cacheManager.getCache(name);
            if (cache != null) {
                cache.clear();
            }
        });
    }
}
