package com.quacktrack.service;

import com.quacktrack.config.AuthProperties;
import com.quacktrack.config.PasswordResetProperties;
import com.quacktrack.dto.request.ResetPasswordRequest;
import com.quacktrack.entity.PasswordResetTokenEntity;
import com.quacktrack.entity.UserCredentialEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.repository.PasswordResetTokenRepository;
import com.quacktrack.repository.UserCredentialRepository;
import com.quacktrack.repository.UserRepository;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.security.SecureRandom;
import java.time.OffsetDateTime;
import java.util.Base64;
import java.util.Locale;
import org.springframework.http.HttpStatus;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
public class PasswordResetService {

    private final UserRepository userRepository;
    private final UserCredentialRepository credentialRepository;
    private final PasswordResetTokenRepository tokenRepository;
    private final PasswordEncoder passwordEncoder;
    private final AuthProperties authProperties;
    private final PasswordResetProperties passwordResetProperties;
    private final PasswordResetEmailSender emailSender;
    private final SessionService sessionService;
    private final SecureRandom secureRandom = new SecureRandom();

    public PasswordResetService(
            UserRepository userRepository,
            UserCredentialRepository credentialRepository,
            PasswordResetTokenRepository tokenRepository,
            PasswordEncoder passwordEncoder,
            AuthProperties authProperties,
            PasswordResetProperties passwordResetProperties,
            PasswordResetEmailSender emailSender,
            SessionService sessionService
    ) {
        this.userRepository = userRepository;
        this.credentialRepository = credentialRepository;
        this.tokenRepository = tokenRepository;
        this.passwordEncoder = passwordEncoder;
        this.authProperties = authProperties;
        this.passwordResetProperties = passwordResetProperties;
        this.emailSender = emailSender;
        this.sessionService = sessionService;
    }

    @Transactional
    public void requestPasswordReset(String email) {
        String normalizedEmail = email.trim().toLowerCase(Locale.ROOT);
        UserEntity user = userRepository.findByEmailIgnoreCase(normalizedEmail)
                .orElse(null);
        if (user == null) {
            return;
        }

        String rawToken = generateToken();
        String tokenHash = hashToken(rawToken);
        OffsetDateTime expiresAt = OffsetDateTime.now().plusMinutes(passwordResetProperties.tokenMinutes());

        tokenRepository.save(new PasswordResetTokenEntity(user, tokenHash, expiresAt));
        emailSender.sendPasswordResetEmail(user.getEmail(), buildResetUrl(rawToken));
    }

    @Transactional
    public void resetPassword(ResetPasswordRequest request) {
        validatePasswordResetRequest(request);

        OffsetDateTime now = OffsetDateTime.now();
        PasswordResetTokenEntity resetToken = tokenRepository.findByTokenHash(hashToken(request.token().trim()))
                .orElseThrow(this::invalidToken);
        if (!resetToken.isUsableAt(now)) {
            throw invalidToken();
        }

        UserEntity user = resetToken.getUser();
        UserCredentialEntity credentials = credentialRepository.findById(user.getId())
                .orElseThrow(this::invalidToken);
        credentials.updatePasswordHash(passwordEncoder.encode(request.newPassword() + authProperties.passwordPepper()));
        credentialRepository.save(credentials);

        resetToken.markUsed(now);
        tokenRepository.save(resetToken);
        tokenRepository.markUnusedTokensUsedForUser(user.getId(), now);
        sessionService.revokeAllForUser(user.getId());
    }

    private void validatePasswordResetRequest(ResetPasswordRequest request) {
        if (!request.newPassword().equals(request.confirmPassword())) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Passwords do not match");
        }

        if (!isStrongPassword(request.newPassword())) {
            throw new ResponseStatusException(
                    HttpStatus.BAD_REQUEST,
                    "Password must be 8-120 characters and include uppercase, lowercase, number, and symbol"
            );
        }
    }

    private boolean isStrongPassword(String password) {
        if (password == null || password.length() < 8 || password.length() > 120) {
            return false;
        }
        boolean upper = false;
        boolean lower = false;
        boolean digit = false;
        boolean symbol = false;
        for (int i = 0; i < password.length(); i++) {
            char c = password.charAt(i);
            if (Character.isUpperCase(c)) {
                upper = true;
            } else if (Character.isLowerCase(c)) {
                lower = true;
            } else if (Character.isDigit(c)) {
                digit = true;
            } else {
                symbol = true;
            }
        }
        return upper && lower && digit && symbol;
    }

    private ResponseStatusException invalidToken() {
        return new ResponseStatusException(HttpStatus.BAD_REQUEST, "Password reset link is invalid or expired");
    }

    private String buildResetUrl(String rawToken) {
        String baseUrl = passwordResetProperties.frontendBaseUrl().replaceAll("/+$", "");
        return baseUrl + "/reset-password?token=" + URLEncoder.encode(rawToken, StandardCharsets.UTF_8);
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
