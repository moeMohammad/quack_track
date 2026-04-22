package com.quacktrack.service;

import java.util.Arrays;
import org.springframework.http.HttpStatus;
import org.springframework.web.server.ResponseStatusException;

public enum ProfileMediaSlot {
    AVATAR("avatar"),
    BANNER("banner");

    private final String value;

    ProfileMediaSlot(String value) {
        this.value = value;
    }

    public String value() {
        return value;
    }

    public String label() {
        return this == AVATAR ? "Avatar" : "Banner";
    }

    public static ProfileMediaSlot fromValue(String value) {
        return Arrays.stream(values())
                .filter(slot -> slot.value.equalsIgnoreCase(value == null ? "" : value.trim()))
                .findFirst()
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.BAD_REQUEST, "Profile media slot must be avatar or banner"));
    }
}
