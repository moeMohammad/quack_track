package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertFalse;

import com.quacktrack.dto.request.RegisterRequest;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.repository.UserCredentialRepository;
import com.quacktrack.repository.UserRepository;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;

@SpringBootTest
class AuthServiceIntegrationTest {

    @Autowired
    private AuthService authService;

    @Autowired
    private UserRepository userRepository;

    @Autowired
    private UserCredentialRepository credentialRepository;

    @Test
    void deleteAccountRemovesUserAndCredentials() {
        UserEntity user = authService.register(new RegisterRequest(
                "delete-me@example.com",
                "Delete Me",
                "Password123!",
                true,
                true
        ));

        authService.deleteAccount(user.getId(), "Password123!");

        assertFalse(userRepository.existsById(user.getId()));
        assertFalse(credentialRepository.existsById(user.getId()));
    }
}
