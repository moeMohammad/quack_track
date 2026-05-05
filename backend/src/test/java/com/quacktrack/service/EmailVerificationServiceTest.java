package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.when;

import com.quacktrack.config.EmailVerificationProperties;
import com.quacktrack.entity.EmailVerificationTokenEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.repository.EmailVerificationTokenRepository;
import com.quacktrack.repository.UserRepository;
import java.time.OffsetDateTime;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.test.util.ReflectionTestUtils;
import org.springframework.web.server.ResponseStatusException;

class EmailVerificationServiceTest {

    @Test
    void sendVerificationEmailCreatesHashedTokenAndSendsBackendLink() {
        UserRepository userRepository = org.mockito.Mockito.mock(UserRepository.class);
        EmailVerificationTokenRepository tokenRepository = org.mockito.Mockito.mock(EmailVerificationTokenRepository.class);
        EmailVerificationEmailSender emailSender = org.mockito.Mockito.mock(EmailVerificationEmailSender.class);
        EmailVerificationService service = service(userRepository, tokenRepository, emailSender);
        UserEntity user = user(false);
        when(tokenRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        service.sendVerificationEmail(user);

        ArgumentCaptor<EmailVerificationTokenEntity> tokenCaptor = ArgumentCaptor.forClass(EmailVerificationTokenEntity.class);
        verify(tokenRepository).save(tokenCaptor.capture());
        ArgumentCaptor<String> verifyUrlCaptor = ArgumentCaptor.forClass(String.class);
        verify(emailSender).sendVerificationEmail(org.mockito.Mockito.eq("duck@example.com"), verifyUrlCaptor.capture());

        String verifyUrl = verifyUrlCaptor.getValue();
        String rawToken = verifyUrl.substring(verifyUrl.indexOf("token=") + "token=".length());
        assertTrue(verifyUrl.startsWith("http://localhost:8080/api/auth/verify-email?token="));
        assertTrue(tokenCaptor.getValue().getTokenHash().length() > 20);
        assertTrue(!tokenCaptor.getValue().getTokenHash().equals(rawToken));
        assertTrue(tokenCaptor.getValue().getExpiresAt().isAfter(OffsetDateTime.now().plusMinutes(59)));
    }

    @Test
    void resendRejectsAlreadyVerifiedUsers() {
        UserRepository userRepository = org.mockito.Mockito.mock(UserRepository.class);
        EmailVerificationTokenRepository tokenRepository = org.mockito.Mockito.mock(EmailVerificationTokenRepository.class);
        EmailVerificationEmailSender emailSender = org.mockito.Mockito.mock(EmailVerificationEmailSender.class);
        EmailVerificationService service = service(userRepository, tokenRepository, emailSender);
        UserEntity user = user(true);
        when(userRepository.findById(user.getId())).thenReturn(Optional.of(user));

        assertThrows(ResponseStatusException.class, () -> service.resendVerificationEmail(user.getId()));

        verifyNoInteractions(tokenRepository);
        verifyNoInteractions(emailSender);
    }

    @Test
    void verifyEmailMarksUserVerifiedAndConsumesOutstandingTokens() {
        UserRepository userRepository = org.mockito.Mockito.mock(UserRepository.class);
        EmailVerificationTokenRepository tokenRepository = org.mockito.Mockito.mock(EmailVerificationTokenRepository.class);
        EmailVerificationEmailSender emailSender = org.mockito.Mockito.mock(EmailVerificationEmailSender.class);
        EmailVerificationService service = service(userRepository, tokenRepository, emailSender);
        UserEntity user = user(false);
        EmailVerificationTokenEntity token = new EmailVerificationTokenEntity(
                user,
                "hashed-token",
                OffsetDateTime.now().plusMinutes(60)
        );
        when(tokenRepository.findByTokenHash(any())).thenReturn(Optional.of(token));

        service.verifyEmail("raw-token");

        assertTrue(user.isEmailVerified());
        assertTrue(token.getUsedAt() != null);
        verify(userRepository).save(user);
        verify(tokenRepository).save(token);
        verify(tokenRepository).markUnusedTokensUsedForUser(org.mockito.Mockito.eq(user.getId()), any());
    }

    @Test
    void verifyEmailRejectsExpiredToken() {
        EmailVerificationTokenRepository tokenRepository = org.mockito.Mockito.mock(EmailVerificationTokenRepository.class);
        EmailVerificationService service = service(
                org.mockito.Mockito.mock(UserRepository.class),
                tokenRepository,
                org.mockito.Mockito.mock(EmailVerificationEmailSender.class)
        );
        when(tokenRepository.findByTokenHash(any())).thenReturn(Optional.of(
                new EmailVerificationTokenEntity(user(false), "hashed-token", OffsetDateTime.now().minusMinutes(1))
        ));

        assertThrows(ResponseStatusException.class, () -> service.verifyEmail("expired"));
    }

    @Test
    void sendVerificationEmailDoesNothingForVerifiedUser() {
        EmailVerificationTokenRepository tokenRepository = org.mockito.Mockito.mock(EmailVerificationTokenRepository.class);
        EmailVerificationEmailSender emailSender = org.mockito.Mockito.mock(EmailVerificationEmailSender.class);
        EmailVerificationService service = service(
                org.mockito.Mockito.mock(UserRepository.class),
                tokenRepository,
                emailSender
        );

        service.sendVerificationEmail(user(true));

        verify(tokenRepository, never()).save(any());
        verifyNoInteractions(emailSender);
    }

    private EmailVerificationService service(
            UserRepository userRepository,
            EmailVerificationTokenRepository tokenRepository,
            EmailVerificationEmailSender emailSender
    ) {
        return new EmailVerificationService(
                userRepository,
                tokenRepository,
                new EmailVerificationProperties("http://localhost:5173", "http://localhost:8080", 60),
                emailSender
        );
    }

    private UserEntity user(boolean verified) {
        UserEntity user = new UserEntity("duck@example.com", "Duck Fan", "", null, null);
        ReflectionTestUtils.setField(user, "id", UUID.fromString("11111111-1111-1111-1111-111111111111"));
        if (verified) {
            user.markEmailVerified(OffsetDateTime.now().minusDays(1));
        }
        return user;
    }
}
