package com.quacktrack.security;

import java.time.Duration;

public record RateLimit(int permits, Duration window) {
}
