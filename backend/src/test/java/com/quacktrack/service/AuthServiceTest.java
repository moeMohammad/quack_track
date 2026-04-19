package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import com.quacktrack.config.AuthProperties;
import com.quacktrack.dto.request.LoginRequest;
import com.quacktrack.dto.request.RegisterRequest;
import com.quacktrack.entity.UserCredentialEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.repository.UserCredentialRepository;
import com.quacktrack.repository.UserRepository;
import org.junit.jupiter.api.Test;
import org.springframework.security.crypto.bcrypt.BCryptPasswordEncoder;
import org.springframework.web.server.ResponseStatusException;

class AuthServiceTest {

    @Test
    void registerCreatesUserAndReturnsProfile() {
        UserRepository userRepository = mock(UserRepository.class);
        UserCredentialRepository credentialRepository = mock(UserCredentialRepository.class);
        AuthService authService = new AuthService(
                userRepository,
                credentialRepository,
                new BCryptPasswordEncoder(),
                new AuthProperties("qt_session", "", false, "Lax", 14, "pepper")
        );

        when(userRepository.existsByEmailIgnoreCase("duck@example.com")).thenReturn(false);
        when(userRepository.existsByHandleIgnoreCase("duckfan")).thenReturn(false);
        when(userRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));
        when(credentialRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        UserEntity response = authService.register(new RegisterRequest(
                "duck@example.com",
                "duckfan",
                "Duck Fan",
                "Password123!"
        ));

        assertEquals("duck@example.com", response.getEmail());
        assertEquals("duckfan", response.getHandle());
    }

    @Test
    void loginRejectsWrongPassword() {
        UserRepository userRepository = mock(UserRepository.class);
        UserCredentialRepository credentialRepository = mock(UserCredentialRepository.class);
        BCryptPasswordEncoder encoder = new BCryptPasswordEncoder();
        AuthService authService = new AuthService(
                userRepository,
                credentialRepository,
                encoder,
                new AuthProperties("qt_session", "", false, "Lax", 14, "pepper")
        );

        UserEntity user = new UserEntity("duck@example.com", "duckfan", "Duck Fan", "", null, null);
        when(userRepository.findByEmailIgnoreCase("duck@example.com")).thenReturn(java.util.Optional.of(user));
        when(credentialRepository.findById(any())).thenReturn(java.util.Optional.of(
                new UserCredentialEntity(user, encoder.encode("CorrectPassword123!pepper"))
        ));

        assertThrows(ResponseStatusException.class, () -> authService.login(new LoginRequest("duck@example.com", "wrong-password")));
    }
}
