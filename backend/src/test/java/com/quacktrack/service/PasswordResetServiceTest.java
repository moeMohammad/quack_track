package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.when;

import com.quacktrack.config.AuthProperties;
import com.quacktrack.config.PasswordResetProperties;
import com.quacktrack.dto.request.ResetPasswordRequest;
import com.quacktrack.entity.PasswordResetTokenEntity;
import com.quacktrack.entity.UserCredentialEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.repository.PasswordResetTokenRepository;
import com.quacktrack.repository.UserCredentialRepository;
import com.quacktrack.repository.UserRepository;
import java.time.OffsetDateTime;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.security.crypto.bcrypt.BCryptPasswordEncoder;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.test.util.ReflectionTestUtils;
import org.springframework.web.server.ResponseStatusException;

class PasswordResetServiceTest {

    @Test
    void existingEmailCreatesHashedTokenAndSendsResetEmail() {
        UserRepository userRepository = mock(UserRepository.class);
        UserCredentialRepository credentialRepository = mock(UserCredentialRepository.class);
        PasswordResetTokenRepository tokenRepository = mock(PasswordResetTokenRepository.class);
        PasswordResetEmailSender emailSender = mock(PasswordResetEmailSender.class);
        SessionService sessionService = mock(SessionService.class);
        PasswordResetService service = service(
                userRepository,
                credentialRepository,
                tokenRepository,
                emailSender,
                sessionService
        );
        UserEntity user = user("duck@example.com");

        when(userRepository.findByEmailIgnoreCase("duck@example.com")).thenReturn(Optional.of(user));
        when(tokenRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        service.requestPasswordReset(" DUCK@example.com ");

        ArgumentCaptor<PasswordResetTokenEntity> tokenCaptor = ArgumentCaptor.forClass(PasswordResetTokenEntity.class);
        verify(tokenRepository).save(tokenCaptor.capture());
        PasswordResetTokenEntity savedToken = tokenCaptor.getValue();

        ArgumentCaptor<String> resetUrlCaptor = ArgumentCaptor.forClass(String.class);
        verify(emailSender).sendPasswordResetEmail(org.mockito.Mockito.eq("duck@example.com"), resetUrlCaptor.capture());
        String rawToken = resetUrlCaptor.getValue().substring(resetUrlCaptor.getValue().indexOf("token=") + "token=".length());

        assertTrue(resetUrlCaptor.getValue().startsWith("http://localhost:5173/reset-password?token="));
        assertTrue(savedToken.getTokenHash().length() > 20);
        assertTrue(!savedToken.getTokenHash().equals(rawToken));
        assertTrue(savedToken.getExpiresAt().isAfter(OffsetDateTime.now().plusMinutes(29)));
    }

    @Test
    void unknownEmailReturnsWithoutCreatingTokenOrSendingEmail() {
        UserRepository userRepository = mock(UserRepository.class);
        UserCredentialRepository credentialRepository = mock(UserCredentialRepository.class);
        PasswordResetTokenRepository tokenRepository = mock(PasswordResetTokenRepository.class);
        PasswordResetEmailSender emailSender = mock(PasswordResetEmailSender.class);
        SessionService sessionService = mock(SessionService.class);
        PasswordResetService service = service(
                userRepository,
                credentialRepository,
                tokenRepository,
                emailSender,
                sessionService
        );

        when(userRepository.findByEmailIgnoreCase("missing@example.com")).thenReturn(Optional.empty());

        service.requestPasswordReset("missing@example.com");

        verifyNoInteractions(tokenRepository);
        verifyNoInteractions(emailSender);
    }

    @Test
    void validResetUpdatesPasswordMarksTokenUsedAndRevokesSessions() {
        UserRepository userRepository = mock(UserRepository.class);
        UserCredentialRepository credentialRepository = mock(UserCredentialRepository.class);
        PasswordResetTokenRepository tokenRepository = mock(PasswordResetTokenRepository.class);
        PasswordResetEmailSender emailSender = mock(PasswordResetEmailSender.class);
        SessionService sessionService = mock(SessionService.class);
        PasswordEncoder passwordEncoder = new BCryptPasswordEncoder();
        PasswordResetService service = service(
                userRepository,
                credentialRepository,
                tokenRepository,
                emailSender,
                sessionService,
                passwordEncoder
        );
        UserEntity user = user("duck@example.com");
        UserCredentialEntity credentials = new UserCredentialEntity(user, passwordEncoder.encode("OldPassword123!pepper"));
        PasswordResetTokenEntity token = new PasswordResetTokenEntity(user, "hashed-token", OffsetDateTime.now().plusMinutes(30));

        when(tokenRepository.findByTokenHash(any())).thenReturn(Optional.of(token));
        when(credentialRepository.findById(user.getId())).thenReturn(Optional.of(credentials));

        service.resetPassword(new ResetPasswordRequest("raw-token", "NewPassword123!", "NewPassword123!"));

        assertTrue(passwordHashService(passwordEncoder).matches("NewPassword123!", credentials.getPasswordHash()));
        assertTrue(token.getUsedAt() != null);
        verify(credentialRepository).save(credentials);
        verify(tokenRepository).markUnusedTokensUsedForUser(org.mockito.Mockito.eq(user.getId()), any());
        verify(sessionService).revokeAllForUser(user.getId());
    }

    @Test
    void validResetAcceptsLongPasswordWithProductionLengthPepper() {
        UserRepository userRepository = mock(UserRepository.class);
        UserCredentialRepository credentialRepository = mock(UserCredentialRepository.class);
        PasswordResetTokenRepository tokenRepository = mock(PasswordResetTokenRepository.class);
        PasswordResetEmailSender emailSender = mock(PasswordResetEmailSender.class);
        SessionService sessionService = mock(SessionService.class);
        BCryptPasswordEncoder passwordEncoder = new BCryptPasswordEncoder();
        PasswordResetService service = service(
                userRepository,
                credentialRepository,
                tokenRepository,
                emailSender,
                sessionService,
                passwordEncoder,
                longPepper()
        );
        UserEntity user = user("duck@example.com");
        UserCredentialEntity credentials = new UserCredentialEntity(user, passwordEncoder.encode("OldPassword123!short"));
        PasswordResetTokenEntity token = new PasswordResetTokenEntity(user, "hashed-token", OffsetDateTime.now().plusMinutes(30));

        when(tokenRepository.findByTokenHash(any())).thenReturn(Optional.of(token));
        when(credentialRepository.findById(user.getId())).thenReturn(Optional.of(credentials));

        service.resetPassword(new ResetPasswordRequest("raw-token", longValidPassword(), longValidPassword()));

        assertTrue(credentials.getPasswordHash().startsWith("{qt-sha256-bcrypt}"));
        verify(credentialRepository).save(credentials);
    }

    @Test
    void validResetCreatesCredentialsWhenAccountHasNoCredentialRow() {
        UserRepository userRepository = mock(UserRepository.class);
        UserCredentialRepository credentialRepository = mock(UserCredentialRepository.class);
        PasswordResetTokenRepository tokenRepository = mock(PasswordResetTokenRepository.class);
        PasswordResetEmailSender emailSender = mock(PasswordResetEmailSender.class);
        SessionService sessionService = mock(SessionService.class);
        PasswordResetService service = service(
                userRepository,
                credentialRepository,
                tokenRepository,
                emailSender,
                sessionService
        );
        UserEntity user = user("duck@example.com");
        PasswordResetTokenEntity token = new PasswordResetTokenEntity(user, "hashed-token", OffsetDateTime.now().plusMinutes(30));

        when(tokenRepository.findByTokenHash(any())).thenReturn(Optional.of(token));
        when(credentialRepository.findById(user.getId())).thenReturn(Optional.empty());
        when(credentialRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        service.resetPassword(new ResetPasswordRequest("raw-token", "NewPassword123!", "NewPassword123!"));

        ArgumentCaptor<UserCredentialEntity> credentialsCaptor = ArgumentCaptor.forClass(UserCredentialEntity.class);
        verify(credentialRepository).save(credentialsCaptor.capture());
        assertTrue(credentialsCaptor.getValue().getPasswordHash().startsWith("{qt-sha256-bcrypt}"));
        assertTrue(token.getUsedAt() != null);
        verify(tokenRepository).markUnusedTokensUsedForUser(org.mockito.Mockito.eq(user.getId()), any());
        verify(sessionService).revokeAllForUser(user.getId());
    }

    @Test
    void resetRejectsMissingToken() {
        PasswordResetTokenRepository tokenRepository = mock(PasswordResetTokenRepository.class);
        PasswordResetService service = service(
                mock(UserRepository.class),
                mock(UserCredentialRepository.class),
                tokenRepository,
                mock(PasswordResetEmailSender.class),
                mock(SessionService.class)
        );

        when(tokenRepository.findByTokenHash(any())).thenReturn(Optional.empty());

        assertThrows(ResponseStatusException.class, () ->
                service.resetPassword(new ResetPasswordRequest("missing", "NewPassword123!", "NewPassword123!"))
        );
    }

    @Test
    void resetRejectsExpiredToken() {
        PasswordResetTokenRepository tokenRepository = mock(PasswordResetTokenRepository.class);
        PasswordResetService service = service(
                mock(UserRepository.class),
                mock(UserCredentialRepository.class),
                tokenRepository,
                mock(PasswordResetEmailSender.class),
                mock(SessionService.class)
        );

        when(tokenRepository.findByTokenHash(any())).thenReturn(Optional.of(
                new PasswordResetTokenEntity(user("duck@example.com"), "hashed-token", OffsetDateTime.now().minusMinutes(1))
        ));

        assertThrows(ResponseStatusException.class, () ->
                service.resetPassword(new ResetPasswordRequest("expired", "NewPassword123!", "NewPassword123!"))
        );
    }

    @Test
    void resetRejectsUsedToken() {
        PasswordResetTokenRepository tokenRepository = mock(PasswordResetTokenRepository.class);
        PasswordResetService service = service(
                mock(UserRepository.class),
                mock(UserCredentialRepository.class),
                tokenRepository,
                mock(PasswordResetEmailSender.class),
                mock(SessionService.class)
        );
        PasswordResetTokenEntity token = new PasswordResetTokenEntity(user("duck@example.com"), "hashed-token", OffsetDateTime.now().plusMinutes(30));
        token.markUsed(OffsetDateTime.now().minusMinutes(1));

        when(tokenRepository.findByTokenHash(any())).thenReturn(Optional.of(token));

        assertThrows(ResponseStatusException.class, () ->
                service.resetPassword(new ResetPasswordRequest("used", "NewPassword123!", "NewPassword123!"))
        );
    }

    @Test
    void resetRejectsMismatchedPasswords() {
        PasswordResetTokenRepository tokenRepository = mock(PasswordResetTokenRepository.class);
        PasswordResetService service = service(
                mock(UserRepository.class),
                mock(UserCredentialRepository.class),
                tokenRepository,
                mock(PasswordResetEmailSender.class),
                mock(SessionService.class)
        );

        assertThrows(ResponseStatusException.class, () ->
                service.resetPassword(new ResetPasswordRequest("raw-token", "NewPassword123!", "OtherPassword123!"))
        );
        verify(tokenRepository, never()).findByTokenHash(any());
    }

    private PasswordResetService service(
            UserRepository userRepository,
            UserCredentialRepository credentialRepository,
            PasswordResetTokenRepository tokenRepository,
            PasswordResetEmailSender emailSender,
            SessionService sessionService
    ) {
        return service(
                userRepository,
                credentialRepository,
                tokenRepository,
                emailSender,
                sessionService,
                new BCryptPasswordEncoder()
        );
    }

    private PasswordResetService service(
            UserRepository userRepository,
            UserCredentialRepository credentialRepository,
            PasswordResetTokenRepository tokenRepository,
            PasswordResetEmailSender emailSender,
            SessionService sessionService,
            PasswordEncoder passwordEncoder
    ) {
        return service(
                userRepository,
                credentialRepository,
                tokenRepository,
                emailSender,
                sessionService,
                passwordEncoder,
                "pepper"
        );
    }

    private PasswordResetService service(
            UserRepository userRepository,
            UserCredentialRepository credentialRepository,
            PasswordResetTokenRepository tokenRepository,
            PasswordResetEmailSender emailSender,
            SessionService sessionService,
            PasswordEncoder passwordEncoder,
            String pepper
    ) {
        return new PasswordResetService(
                userRepository,
                credentialRepository,
                tokenRepository,
                passwordHashService(passwordEncoder, pepper),
                new PasswordResetProperties("http://localhost:5173", 30),
                emailSender,
                sessionService
        );
    }

    private PasswordHashService passwordHashService(PasswordEncoder passwordEncoder) {
        return passwordHashService(passwordEncoder, "pepper");
    }

    private PasswordHashService passwordHashService(PasswordEncoder passwordEncoder, String pepper) {
        return new PasswordHashService(
                passwordEncoder,
                new AuthProperties("qt_session", "", false, "Lax", 14, pepper)
        );
    }

    private UserEntity user(String email) {
        UserEntity user = new UserEntity(email, "Duck Fan", "", null, null);
        ReflectionTestUtils.setField(user, "id", UUID.fromString("11111111-1111-1111-1111-111111111111"));
        return user;
    }

    private String longPepper() {
        return "prod-pepper-".repeat(8);
    }

    private String longValidPassword() {
        return "Aa1!" + "long-password-".repeat(7);
    }
}
