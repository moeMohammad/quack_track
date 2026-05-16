package com.quacktrack.service;

import com.quacktrack.config.AuthProperties;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.Base64;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;

@Service
public class PasswordHashService {

    static final String CURRENT_PREFIX = "{qt-sha256-bcrypt}";
    private static final int BCRYPT_MAX_BYTES = 72;

    private final PasswordEncoder passwordEncoder;
    private final AuthProperties authProperties;

    public PasswordHashService(PasswordEncoder passwordEncoder, AuthProperties authProperties) {
        this.passwordEncoder = passwordEncoder;
        this.authProperties = authProperties;
    }

    public String hash(String password) {
        return CURRENT_PREFIX + passwordEncoder.encode(prehash(password));
    }

    public boolean matches(String password, String storedHash) {
        if (password == null || storedHash == null || storedHash.isBlank()) {
            return false;
        }

        if (storedHash.startsWith(CURRENT_PREFIX)) {
            String bcryptHash = storedHash.substring(CURRENT_PREFIX.length());
            return matchesEncoded(prehash(password), bcryptHash);
        }

        String legacyPassword = password + pepper();
        if (legacyPassword.getBytes(StandardCharsets.UTF_8).length > BCRYPT_MAX_BYTES) {
            return false;
        }
        return matchesEncoded(legacyPassword, storedHash);
    }

    public boolean needsUpgrade(String storedHash) {
        return storedHash == null || !storedHash.startsWith(CURRENT_PREFIX);
    }

    private boolean matchesEncoded(String rawPassword, String encodedPassword) {
        try {
            return passwordEncoder.matches(rawPassword, encodedPassword);
        } catch (IllegalArgumentException exception) {
            return false;
        }
    }

    private String prehash(String password) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            digest.update(pepper().getBytes(StandardCharsets.UTF_8));
            digest.update((byte) 0);
            byte[] hashed = digest.digest(password.getBytes(StandardCharsets.UTF_8));
            return Base64.getUrlEncoder().withoutPadding().encodeToString(hashed);
        } catch (NoSuchAlgorithmException exception) {
            throw new IllegalStateException("SHA-256 should always be available", exception);
        }
    }

    private String pepper() {
        return authProperties.passwordPepper() == null ? "" : authProperties.passwordPepper();
    }
}
