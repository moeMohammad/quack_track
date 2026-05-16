package com.quacktrack.service;

import com.quacktrack.config.EmailVerificationProperties;
import com.quacktrack.entity.EmailVerificationTokenEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.repository.EmailVerificationTokenRepository;
import com.quacktrack.repository.UserRepository;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.security.SecureRandom;
import java.time.OffsetDateTime;
import java.util.Base64;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
public class EmailVerificationService {

    private final UserRepository userRepository;
    private final EmailVerificationTokenRepository tokenRepository;
    private final EmailVerificationProperties properties;
    private final EmailVerificationEmailSender emailSender;
    private final SecureRandom secureRandom = new SecureRandom();

    public EmailVerificationService(
            UserRepository userRepository,
            EmailVerificationTokenRepository tokenRepository,
            EmailVerificationProperties properties,
            EmailVerificationEmailSender emailSender
    ) {
        this.userRepository = userRepository;
        this.tokenRepository = tokenRepository;
        this.properties = properties;
        this.emailSender = emailSender;
    }

    @Transactional
    public void resendVerificationEmail(UUID userId) {
        UserEntity user = userRepository.findById(userId)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found"));
        if (user.isEmailVerified()) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Email is already verified");
        }
        sendVerificationEmail(user);
    }

    @Transactional(propagation = Propagation.REQUIRES_NEW)
    public void sendVerificationEmail(UserEntity user) {
        if (user.isEmailVerified()) {
            return;
        }
        String rawToken = generateToken();
        EmailVerificationTokenEntity token = new EmailVerificationTokenEntity(
                user,
                hashToken(rawToken),
                OffsetDateTime.now().plusMinutes(properties.tokenMinutes())
        );
        tokenRepository.save(token);
        emailSender.sendVerificationEmail(user.getEmail(), buildVerificationUrl(rawToken));
    }

    @Transactional
    public void verifyEmail(String rawToken) {
        OffsetDateTime now = OffsetDateTime.now();
        EmailVerificationTokenEntity token = tokenRepository.findByTokenHash(hashToken(rawToken.trim()))
                .orElseThrow(this::invalidToken);
        UserEntity user = token.getUser();
        if (user.isEmailVerified()) {
            return;
        }
        if (!token.isUsableAt(now)) {
            throw invalidToken();
        }
        user.markEmailVerified(now);
        token.markUsed(now);
        userRepository.save(user);
        tokenRepository.save(token);
        tokenRepository.markUnusedTokensUsedForUser(user.getId(), now);
    }

    private ResponseStatusException invalidToken() {
        return new ResponseStatusException(HttpStatus.BAD_REQUEST, "Email verification link is invalid or expired");
    }

    private String buildVerificationUrl(String rawToken) {
        String baseUrl = properties.backendBaseUrl().replaceAll("/+$", "");
        return baseUrl + "/api/auth/verify-email?token=" + URLEncoder.encode(rawToken, StandardCharsets.UTF_8);
    }

    private String generateToken() {
        byte[] bytes = new byte[32];
        secureRandom.nextBytes(bytes);
        return Base64.getUrlEncoder().withoutPadding().encodeToString(bytes);
    }

    private String hashToken(String rawToken) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            byte[] hashed = digest.digest(rawToken.getBytes(StandardCharsets.UTF_8));
            return Base64.getUrlEncoder().withoutPadding().encodeToString(hashed);
        } catch (NoSuchAlgorithmException exception) {
            throw new IllegalStateException("SHA-256 should always be available", exception);
        }
    }
}
