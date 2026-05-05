package com.quacktrack.service;

import com.quacktrack.config.AuthProperties;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.entity.UserSessionEntity;
import com.quacktrack.repository.UserSessionRepository;
import com.quacktrack.security.SessionPrincipal;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.security.SecureRandom;
import java.time.OffsetDateTime;
import java.util.Base64;
import java.util.Optional;
import java.util.UUID;
import org.springframework.http.ResponseCookie;
import org.springframework.stereotype.Service;

@Service
public class SessionService {

    private final UserSessionRepository sessionRepository;
    private final AuthProperties authProperties;
    private final SecureRandom secureRandom = new SecureRandom();

    public SessionService(UserSessionRepository sessionRepository, AuthProperties authProperties) {
        this.sessionRepository = sessionRepository;
        this.authProperties = authProperties;
    }

    public IssuedSession issueSession(UserEntity user, String ipAddress, String userAgent) {
        String rawToken = generateToken();
        UserSessionEntity session = new UserSessionEntity(
                user,
                hashToken(rawToken),
                OffsetDateTime.now().plusDays(authProperties.sessionDays()),
                null,
                ipAddress,
                userAgent
        );
        sessionRepository.save(session);
        return new IssuedSession(rawToken, session.getExpiresAt());
    }

    public Optional<SessionPrincipal> findPrincipal(String rawToken) {
        return sessionRepository.findActiveSession(hashToken(rawToken), OffsetDateTime.now())
                .map(UserSessionEntity::getUser)
                .filter(user -> user.isActive() && !user.isAccountRestricted())
                .map(user -> new SessionPrincipal(
                        user.getId(),
                        user.getEmail(),
                        user.getUsername(),
                        user.getBio(),
                        user.getAvatarUrl(),
                        user.getBannerUrl(),
                        user.getRole(),
                        user.isEmailVerified()
                ));
    }

    public void revoke(String rawToken) {
        sessionRepository.findActiveSession(hashToken(rawToken), OffsetDateTime.now()).ifPresent(session -> {
            session.setRevokedAt(OffsetDateTime.now());
            sessionRepository.save(session);
        });
    }

    public void revokeAllForUser(UUID userId) {
        sessionRepository.revokeActiveSessionsForUser(userId, OffsetDateTime.now());
    }

    public ResponseCookie buildSessionCookie(String rawToken) {
        ResponseCookie.ResponseCookieBuilder builder = ResponseCookie.from(authProperties.cookieName(), rawToken)
                .httpOnly(true)
                .secure(authProperties.cookieSecure())
                .path("/")
                .sameSite(authProperties.cookieSameSite())
                .maxAge(authProperties.sessionDays() * 24L * 60L * 60L);

        if (authProperties.cookieDomain() != null && !authProperties.cookieDomain().isBlank()) {
            builder.domain(authProperties.cookieDomain());
        }

        return builder.build();
    }

    public ResponseCookie clearSessionCookie() {
        ResponseCookie.ResponseCookieBuilder builder = ResponseCookie.from(authProperties.cookieName(), "")
                .httpOnly(true)
                .secure(authProperties.cookieSecure())
                .path("/")
                .sameSite(authProperties.cookieSameSite())
                .maxAge(0);

        if (authProperties.cookieDomain() != null && !authProperties.cookieDomain().isBlank()) {
            builder.domain(authProperties.cookieDomain());
        }

        return builder.build();
    }

    public String cookieName() {
        return authProperties.cookieName();
    }

    String hashToken(String rawToken) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            byte[] hashed = digest.digest(rawToken.getBytes(StandardCharsets.UTF_8));
            return Base64.getUrlEncoder().withoutPadding().encodeToString(hashed);
        } catch (NoSuchAlgorithmException exception) {
            throw new IllegalStateException("SHA-256 should always be available", exception);
        }
    }

    private String generateToken() {
        byte[] bytes = new byte[32];
        secureRandom.nextBytes(bytes);
        return Base64.getUrlEncoder().withoutPadding().encodeToString(bytes);
    }

    public record IssuedSession(String token, OffsetDateTime expiresAt) {
    }
}
