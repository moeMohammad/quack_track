package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.inOrder;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.quacktrack.config.AuthProperties;
import com.quacktrack.dto.request.LoginRequest;
import com.quacktrack.dto.request.RegisterRequest;
import com.quacktrack.entity.UserCredentialEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.exception.AccountRestrictedException;
import com.quacktrack.repository.UserCredentialRepository;
import com.quacktrack.repository.UserRepository;
import java.time.OffsetDateTime;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.mockito.InOrder;
import org.springframework.security.crypto.bcrypt.BCryptPasswordEncoder;
import org.springframework.test.util.ReflectionTestUtils;
import org.springframework.web.server.ResponseStatusException;

class AuthServiceTest {

    @Test
    void registerCreatesUserAndReturnsProfile() {
        UserRepository userRepository = mock(UserRepository.class);
        UserCredentialRepository credentialRepository = mock(UserCredentialRepository.class);
        EmailVerificationService emailVerificationService = mock(EmailVerificationService.class);
        AuthService authService = new AuthService(
                userRepository,
                credentialRepository,
                passwordHashService(new BCryptPasswordEncoder()),
                mock(ProfileMediaService.class),
                emailVerificationService
        );

        when(userRepository.existsByEmailIgnoreCase("duck@example.com")).thenReturn(false);
        when(userRepository.existsByUsernameIgnoreCase("Duck Fan")).thenReturn(false);
        when(userRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(credentialRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        UserEntity response = authService.register(new RegisterRequest(
                "duck@example.com",
                "Duck Fan",
                "Password123!",
                true,
                true
        ));

        assertEquals("duck@example.com", response.getEmail());
        assertEquals("Duck Fan", response.getUsername());
        org.junit.jupiter.api.Assertions.assertNotNull(response.getAgeConfirmedAt());
        org.junit.jupiter.api.Assertions.assertNotNull(response.getTermsAcceptedAt());
        verify(emailVerificationService).sendVerificationEmail(response);
        assertEquals(false, authService.toResponse(response).emailVerified());
    }

    @Test
    void registerAcceptsLongPasswordWithProductionLengthPepper() {
        UserRepository userRepository = mock(UserRepository.class);
        UserCredentialRepository credentialRepository = mock(UserCredentialRepository.class);
        AuthService authService = new AuthService(
                userRepository,
                credentialRepository,
                passwordHashService(new BCryptPasswordEncoder(), longPepper()),
                mock(ProfileMediaService.class),
                mock(EmailVerificationService.class)
        );

        when(userRepository.existsByEmailIgnoreCase("long@example.com")).thenReturn(false);
        when(userRepository.existsByUsernameIgnoreCase("Long Password")).thenReturn(false);
        when(userRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(credentialRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        UserEntity response = authService.register(new RegisterRequest(
                "long@example.com",
                "Long Password",
                longValidPassword(),
                true,
                true
        ));

        assertEquals("long@example.com", response.getEmail());
        verify(credentialRepository).save(any(UserCredentialEntity.class));
    }

    @Test
    void registerRejectsMissingLegalAcknowledgements() {
        AuthService authService = new AuthService(
                mock(UserRepository.class),
                mock(UserCredentialRepository.class),
                passwordHashService(new BCryptPasswordEncoder()),
                mock(ProfileMediaService.class),
                mock(EmailVerificationService.class)
        );

        assertThrows(ResponseStatusException.class, () -> authService.register(new RegisterRequest(
                "duck@example.com",
                "Duck Fan",
                "Password123!",
                false,
                true
        )));

        assertThrows(ResponseStatusException.class, () -> authService.register(new RegisterRequest(
                "duck@example.com",
                "Duck Fan",
                "Password123!",
                true,
                false
        )));
    }

    @Test
    void registerRejectsWeakPassword() {
        AuthService authService = new AuthService(
                mock(UserRepository.class),
                mock(UserCredentialRepository.class),
                passwordHashService(new BCryptPasswordEncoder()),
                mock(ProfileMediaService.class),
                mock(EmailVerificationService.class)
        );

        ResponseStatusException error = assertThrows(ResponseStatusException.class, () -> authService.register(new RegisterRequest(
                "duck@example.com",
                "Duck Fan",
                "password",
                true,
                true
        )));

        assertEquals("Password must be 8-120 characters and include uppercase, lowercase, number, and symbol", error.getReason());
    }

    @Test
    void loginRejectsWrongPassword() {
        UserRepository userRepository = mock(UserRepository.class);
        UserCredentialRepository credentialRepository = mock(UserCredentialRepository.class);
        BCryptPasswordEncoder encoder = new BCryptPasswordEncoder();
        AuthService authService = new AuthService(
                userRepository,
                credentialRepository,
                passwordHashService(encoder),
                mock(ProfileMediaService.class),
                mock(EmailVerificationService.class)
        );

        UserEntity user = new UserEntity("duck@example.com", "Duck Fan", "", null, null);
        when(userRepository.findByEmailIgnoreCase("duck@example.com")).thenReturn(java.util.Optional.of(user));
        UserCredentialEntity credentials = new UserCredentialEntity(user, encoder.encode("CorrectPassword123!pepper"));
        when(credentialRepository.findById(any())).thenReturn(java.util.Optional.of(credentials));

        assertThrows(ResponseStatusException.class, () -> authService.login(new LoginRequest("duck@example.com", "wrong-password")));

        assertEquals(1, credentials.getFailedLoginAttempts());
        verify(credentialRepository).save(credentials);
    }

    @Test
    void loginLocksCredentialAfterRepeatedFailures() {
        UserRepository userRepository = mock(UserRepository.class);
        UserCredentialRepository credentialRepository = mock(UserCredentialRepository.class);
        BCryptPasswordEncoder encoder = new BCryptPasswordEncoder();
        AuthService authService = new AuthService(
                userRepository,
                credentialRepository,
                passwordHashService(encoder),
                mock(ProfileMediaService.class),
                mock(EmailVerificationService.class)
        );

        UUID userId = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");
        UserEntity user = new UserEntity("duck@example.com", "Duck Fan", "", null, null);
        ReflectionTestUtils.setField(user, "id", userId);
        UserCredentialEntity credentials = new UserCredentialEntity(user, encoder.encode("CorrectPassword123!pepper"));
        ReflectionTestUtils.setField(credentials, "failedLoginAttempts", 4);
        when(userRepository.findByEmailIgnoreCase("duck@example.com")).thenReturn(Optional.of(user));
        when(credentialRepository.findById(userId)).thenReturn(Optional.of(credentials));

        assertThrows(ResponseStatusException.class, () -> authService.login(new LoginRequest("duck@example.com", "wrong-password")));

        assertEquals(5, credentials.getFailedLoginAttempts());
        org.junit.jupiter.api.Assertions.assertNotNull(credentials.getLockedUntil());
        verify(credentialRepository).save(credentials);
    }

    @Test
    void loginResetsFailedAttemptsAfterSuccess() {
        UserRepository userRepository = mock(UserRepository.class);
        UserCredentialRepository credentialRepository = mock(UserCredentialRepository.class);
        BCryptPasswordEncoder encoder = new BCryptPasswordEncoder();
        AuthService authService = new AuthService(
                userRepository,
                credentialRepository,
                passwordHashService(encoder),
                mock(ProfileMediaService.class),
                mock(EmailVerificationService.class)
        );

        UUID userId = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");
        UserEntity user = new UserEntity("duck@example.com", "Duck Fan", "", null, null);
        ReflectionTestUtils.setField(user, "id", userId);
        UserCredentialEntity credentials = new UserCredentialEntity(user, encoder.encode("CorrectPassword123!pepper"));
        ReflectionTestUtils.setField(credentials, "failedLoginAttempts", 2);
        ReflectionTestUtils.setField(credentials, "lockedUntil", OffsetDateTime.now().minusMinutes(1));
        when(userRepository.findByEmailIgnoreCase("duck@example.com")).thenReturn(Optional.of(user));
        when(credentialRepository.findById(userId)).thenReturn(Optional.of(credentials));

        authService.login(new LoginRequest("duck@example.com", "CorrectPassword123!"));

        assertEquals(0, credentials.getFailedLoginAttempts());
        org.junit.jupiter.api.Assertions.assertNull(credentials.getLockedUntil());
        verify(credentialRepository).save(credentials);
    }

    @Test
    void loginUpgradesLegacyPasswordHashAfterSuccessfulMatch() {
        UserRepository userRepository = mock(UserRepository.class);
        UserCredentialRepository credentialRepository = mock(UserCredentialRepository.class);
        BCryptPasswordEncoder encoder = new BCryptPasswordEncoder();
        AuthService authService = new AuthService(
                userRepository,
                credentialRepository,
                passwordHashService(encoder),
                mock(ProfileMediaService.class),
                mock(EmailVerificationService.class)
        );

        UUID userId = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");
        UserEntity user = new UserEntity("duck@example.com", "Duck Fan", "", null, null);
        ReflectionTestUtils.setField(user, "id", userId);
        UserCredentialEntity credentials = new UserCredentialEntity(user, encoder.encode("CorrectPassword123!pepper"));
        when(userRepository.findByEmailIgnoreCase("duck@example.com")).thenReturn(Optional.of(user));
        when(credentialRepository.findById(userId)).thenReturn(Optional.of(credentials));

        authService.login(new LoginRequest("duck@example.com", "CorrectPassword123!"));

        org.junit.jupiter.api.Assertions.assertTrue(credentials.getPasswordHash().startsWith("{qt-sha256-bcrypt}"));
        verify(credentialRepository).save(credentials);
    }

    @Test
    void loginRejectsSuspendedUserWithRestrictionDetails() {
        UserRepository userRepository = mock(UserRepository.class);
        UserCredentialRepository credentialRepository = mock(UserCredentialRepository.class);
        BCryptPasswordEncoder encoder = new BCryptPasswordEncoder();
        AuthService authService = new AuthService(
                userRepository,
                credentialRepository,
                passwordHashService(encoder),
                mock(ProfileMediaService.class),
                mock(EmailVerificationService.class)
        );

        UUID userId = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");
        OffsetDateTime suspendedUntil = OffsetDateTime.parse("2026-05-12T08:00:00Z");
        UserEntity user = new UserEntity("duck@example.com", "Duck Fan", "", null, null);
        ReflectionTestUtils.setField(user, "id", userId);
        ReflectionTestUtils.setField(user, "accountStatus", "suspended");
        ReflectionTestUtils.setField(user, "suspendedUntil", suspendedUntil);
        ReflectionTestUtils.setField(user, "moderationReason", "Repeated harassment");
        when(userRepository.findByEmailIgnoreCase("duck@example.com")).thenReturn(Optional.of(user));
        when(credentialRepository.findById(userId)).thenReturn(Optional.of(
                new UserCredentialEntity(user, encoder.encode("CorrectPassword123!pepper"))
        ));

        AccountRestrictedException error = assertThrows(
                AccountRestrictedException.class,
                () -> authService.login(new LoginRequest("duck@example.com", "CorrectPassword123!"))
        );

        assertEquals("suspended", error.accountStatus());
        assertEquals("Repeated harassment", error.reason());
        assertEquals(suspendedUntil, error.suspendedUntil());
    }

    @Test
    void deleteAccountRejectsWrongPassword() {
        UserRepository userRepository = mock(UserRepository.class);
        UserCredentialRepository credentialRepository = mock(UserCredentialRepository.class);
        BCryptPasswordEncoder encoder = new BCryptPasswordEncoder();
        ProfileMediaService profileMediaService = mock(ProfileMediaService.class);
        AuthService authService = new AuthService(
                userRepository,
                credentialRepository,
                passwordHashService(encoder),
                profileMediaService,
                mock(EmailVerificationService.class)
        );

        UUID userId = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");
        UserEntity user = new UserEntity("duck@example.com", "Duck Fan", "", null, null);
        ReflectionTestUtils.setField(user, "id", userId);
        when(userRepository.findById(userId)).thenReturn(Optional.of(user));
        when(credentialRepository.findById(userId)).thenReturn(Optional.of(
                new UserCredentialEntity(user, encoder.encode("CorrectPassword123!pepper"))
        ));

        assertThrows(ResponseStatusException.class, () -> authService.deleteAccount(userId, "wrong-password"));

        verify(profileMediaService, never()).deleteManagedProfileMedia(any());
        verify(credentialRepository, never()).delete(any());
        verify(userRepository, never()).delete(any());
    }

    @Test
    void deleteAccountDeletesManagedProfileMediaBeforeUser() {
        UserRepository userRepository = mock(UserRepository.class);
        UserCredentialRepository credentialRepository = mock(UserCredentialRepository.class);
        BCryptPasswordEncoder encoder = new BCryptPasswordEncoder();
        ProfileMediaService profileMediaService = mock(ProfileMediaService.class);
        AuthService authService = new AuthService(
                userRepository,
                credentialRepository,
                passwordHashService(encoder),
                profileMediaService,
                mock(EmailVerificationService.class)
        );

        UUID userId = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");
        UserEntity user = new UserEntity("duck@example.com", "Duck Fan", "", null, null);
        ReflectionTestUtils.setField(user, "id", userId);
        when(userRepository.findById(userId)).thenReturn(Optional.of(user));
        when(credentialRepository.findById(userId)).thenReturn(Optional.of(
                new UserCredentialEntity(user, encoder.encode("CorrectPassword123!pepper"))
        ));

        authService.deleteAccount(userId, "CorrectPassword123!");

        InOrder inOrder = inOrder(profileMediaService, credentialRepository, userRepository);
        inOrder.verify(profileMediaService).deleteManagedProfileMedia(user);
        inOrder.verify(credentialRepository).delete(any(UserCredentialEntity.class));
        inOrder.verify(userRepository).delete(user);
    }

    private PasswordHashService passwordHashService(BCryptPasswordEncoder encoder) {
        return passwordHashService(encoder, "pepper");
    }

    private PasswordHashService passwordHashService(BCryptPasswordEncoder encoder, String pepper) {
        return new PasswordHashService(
                encoder,
                new AuthProperties("qt_session", "", false, "Lax", 14, pepper)
        );
    }

    private String longPepper() {
        return "prod-pepper-".repeat(8);
    }

    private String longValidPassword() {
        return "Aa1!" + "long-password-".repeat(7);
    }
}
