package com.quacktrack.entity.enums;

/**
 * Mirrors PostgreSQL enum {@code public.media_type}. Named {@code MediaKind}
 * to avoid colliding with the existing {@code com.quacktrack.types.MediaType}
 * parlance on the frontend / API layer. Use {@link #MediaKind(String)} helper
 * when converting from API request strings.
 */
public enum MediaKind {
    movie,
    tv;

    public static MediaKind fromString(String raw) {
        if (raw == null) {
            return null;
        }
        return MediaKind.valueOf(raw.toLowerCase());
    }
}
