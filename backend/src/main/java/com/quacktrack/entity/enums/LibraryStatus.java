package com.quacktrack.entity.enums;

/**
 * Mirrors the PostgreSQL enum {@code public.library_status}. Constants are
 * lowercase to match PG enum labels exactly when mapped via Hibernate's
 * {@code SqlTypes.NAMED_ENUM}.
 */
public enum LibraryStatus {
    watching,
    completed,
    planning,
    paused,
    dropped;

    public static LibraryStatus fromString(String raw) {
        if (raw == null) {
            return null;
        }
        return LibraryStatus.valueOf(raw.toLowerCase());
    }
}
