package com.quacktrack.entity.enums;

public enum MediaVariant {
    main,
    specials;

    public static MediaVariant fromString(String raw) {
        if (raw == null || raw.isBlank()) {
            return main;
        }
        return MediaVariant.valueOf(raw.toLowerCase());
    }
}
