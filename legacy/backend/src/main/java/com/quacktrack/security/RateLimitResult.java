package com.quacktrack.security;

import java.time.Instant;

public record RateLimitResult(boolean allowed, Instant resetAt) {

    public long retryAfterSeconds(Instant now) {
        if (allowed || resetAt == null) {
            return 0;
        }
        long seconds = resetAt.getEpochSecond() - now.getEpochSecond();
        return Math.max(1, seconds);
    }
}
