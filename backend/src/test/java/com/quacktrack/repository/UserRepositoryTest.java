package com.quacktrack.repository;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;

import com.quacktrack.entity.UserCredentialEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.entity.UserSessionEntity;
import java.time.OffsetDateTime;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;

@SpringBootTest
class UserRepositoryTest {

    @Autowired
    private UserRepository userRepository;

    @Autowired
    private UserCredentialRepository credentialRepository;

    @Autowired
    private UserSessionRepository sessionRepository;

    @Test
    void findsUsersCaseInsensitivelyByEmail() {
        UserEntity saved = userRepository.save(new UserEntity(
                "duck@example.com",
                "duckfan",
                "Duck Fan",
                "",
                null,
                null
        ));

        assertTrue(userRepository.findByEmailIgnoreCase("DUCK@EXAMPLE.COM").isPresent());
        assertEquals(saved.getId(), userRepository.findByHandle("duckfan").orElseThrow().getId());
    }

    @Test
    void findsOnlyActiveUnrevokedSessions() {
        UserEntity user = userRepository.save(new UserEntity(
                "session@example.com",
                "sessionfan",
                "Session Fan",
                "",
                null,
                null
        ));

        credentialRepository.save(new UserCredentialEntity(user, "$2a$10$abcdefghijklmnopqrstuv"));
        sessionRepository.save(new UserSessionEntity(
                user,
                "hashed-token",
                OffsetDateTime.now().plusDays(7),
                null,
                "127.0.0.1",
                "JUnit"
        ));

        assertTrue(sessionRepository.findActiveSession("hashed-token", OffsetDateTime.now()).isPresent());
    }
}
