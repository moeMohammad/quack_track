package com.quacktrack.security;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.ZoneOffset;
import java.util.concurrent.atomic.AtomicReference;
import org.junit.jupiter.api.Test;

class InMemoryRateLimiterTest {

    @Test
    void deniesRequestsAfterLimitUntilWindowResets() {
        AtomicReference<Instant> now = new AtomicReference<>(Instant.parse("2026-05-10T12:00:00Z"));
        Clock clock = Clock.fixed(now.get(), ZoneOffset.UTC);
        InMemoryRateLimiter limiter = new InMemoryRateLimiter(() -> now.get());
        RateLimit limit = new RateLimit(2, Duration.ofSeconds(60));

        assertTrue(limiter.tryAcquire("login:1.2.3.4", limit).allowed());
        assertTrue(limiter.tryAcquire("login:1.2.3.4", limit).allowed());
        RateLimitResult denied = limiter.tryAcquire("login:1.2.3.4", limit);

        assertFalse(denied.allowed());
        assertEquals(60, denied.retryAfterSeconds(clock.instant()));

        now.set(Instant.parse("2026-05-10T12:01:01Z"));

        assertTrue(limiter.tryAcquire("login:1.2.3.4", limit).allowed());
    }
}
