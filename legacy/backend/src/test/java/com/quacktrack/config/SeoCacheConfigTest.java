package com.quacktrack.config;

import static org.junit.jupiter.api.Assertions.assertNotNull;

import org.junit.jupiter.api.Test;
import org.springframework.cache.CacheManager;

class SeoCacheConfigTest {

    @Test
    void registersSpecialsDetailCache() {
        CacheManager cacheManager = new SeoCacheConfig().cacheManager();

        assertNotNull(cacheManager.getCache("catalogSpecialsDetail"));
    }
}
