package com.quacktrack.security;

import java.time.Instant;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.Supplier;
import org.springframework.stereotype.Service;

@Service
public class InMemoryRateLimiter {

    private final Map<String, Window> windows = new ConcurrentHashMap<>();
    private final Supplier<Instant> clock;

    public InMemoryRateLimiter() {
        this(Instant::now);
    }

    InMemoryRateLimiter(Supplier<Instant> clock) {
        this.clock = clock;
    }

    public RateLimitResult tryAcquire(String key, RateLimit limit) {
        Instant now = clock.get();
        Window window = windows.compute(key, (ignored, current) -> {
            if (current == null || !current.resetAt().isAfter(now)) {
                return new Window(now.plus(limit.window()), 1);
            }
            if (current.count() >= limit.permits()) {
                return new Window(current.resetAt(), current.count() + 1);
            }
            return new Window(current.resetAt(), current.count() + 1);
        });
        boolean allowed = window.count() <= limit.permits();
        return new RateLimitResult(allowed, allowed ? null : window.resetAt());
    }

    private record Window(Instant resetAt, int count) {
    }
}
