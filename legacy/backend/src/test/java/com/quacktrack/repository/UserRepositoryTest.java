package com.quacktrack.repository;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;

import com.quacktrack.entity.FollowEntity;
import com.quacktrack.entity.UserCredentialEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.entity.UserSessionEntity;
import java.sql.Timestamp;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.data.domain.PageRequest;
import org.springframework.jdbc.core.JdbcTemplate;

@SpringBootTest
class UserRepositoryTest {

    @Autowired
    private UserRepository userRepository;

    @Autowired
    private UserCredentialRepository credentialRepository;

    @Autowired
    private UserSessionRepository sessionRepository;

    @Autowired
    private FollowRepository followRepository;

    @Autowired
    private JdbcTemplate jdbc;

    @Test
    void findsUsersCaseInsensitivelyByEmail() {
        UserEntity saved = userRepository.save(new UserEntity(
                "duck@example.com",
                "Duck Fan",
                "",
                null,
                null
        ));

        assertTrue(userRepository.findByEmailIgnoreCase("DUCK@EXAMPLE.COM").isPresent());
        assertEquals(saved.getId(), userRepository.findByUsernameIgnoreCase("duck fan").orElseThrow().getId());
    }

    @Test
    void findsOnlyActiveUnrevokedSessions() {
        UserEntity user = userRepository.save(new UserEntity(
                "session@example.com",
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

    @Test
    void searchesUsersCaseInsensitivelyByUsername() {
        UserEntity duck = userRepository.save(new UserEntity(
                "social-duck@example.com",
                "Needle Duck",
                "",
                "https://cdn.example.com/duck.webp",
                null
        ));
        userRepository.save(new UserEntity(
                "social-swan@example.com",
                "Swan Fan",
                "",
                null,
                null
        ));

        List<UserEntity> results = userRepository.searchActiveUsers("needle", PageRequest.of(0, 12));

        assertEquals(List.of(duck.getId()), results.stream().map(UserEntity::getId).toList());
    }

    @Test
    void findsFollowingUsersNewestFirst() {
        UserEntity duck = socialUser("following-duck@example.com", "Following Duck");
        UserEntity older = socialUser("older-followee@example.com", "Older Followee");
        UserEntity newer = socialUser("newer-followee@example.com", "Newer Followee");
        UserEntity inactive = socialUser("inactive-followee@example.com", "Inactive Followee");

        followRepository.save(new FollowEntity(duck.getId(), older.getId()));
        followRepository.save(new FollowEntity(duck.getId(), newer.getId()));
        followRepository.save(new FollowEntity(duck.getId(), inactive.getId()));
        setFollowCreatedAt(duck.getId(), older.getId(), OffsetDateTime.parse("2026-04-22T12:00:00Z"));
        setFollowCreatedAt(duck.getId(), newer.getId(), OffsetDateTime.parse("2026-04-23T12:00:00Z"));
        setFollowCreatedAt(duck.getId(), inactive.getId(), OffsetDateTime.parse("2026-04-24T12:00:00Z"));
        deactivate(inactive.getId());

        List<UserEntity> following = followRepository.findFollowingUsers(duck.getId(), PageRequest.of(0, 12));

        assertEquals(List.of(newer.getId(), older.getId()), following.stream().map(UserEntity::getId).toList());
        assertEquals(2, followRepository.countByIdFollowerId(duck.getId()));
    }

    @Test
    void findsFollowerUsersNewestFirst() {
        UserEntity target = socialUser("target-duck@example.com", "Target Duck");
        UserEntity older = socialUser("older-follower@example.com", "Older Follower");
        UserEntity newer = socialUser("newer-follower@example.com", "Newer Follower");
        UserEntity inactive = socialUser("inactive-follower@example.com", "Inactive Follower");

        followRepository.save(new FollowEntity(older.getId(), target.getId()));
        followRepository.save(new FollowEntity(newer.getId(), target.getId()));
        followRepository.save(new FollowEntity(inactive.getId(), target.getId()));
        setFollowCreatedAt(older.getId(), target.getId(), OffsetDateTime.parse("2026-04-22T12:00:00Z"));
        setFollowCreatedAt(newer.getId(), target.getId(), OffsetDateTime.parse("2026-04-23T12:00:00Z"));
        setFollowCreatedAt(inactive.getId(), target.getId(), OffsetDateTime.parse("2026-04-24T12:00:00Z"));
        deactivate(inactive.getId());

        List<UserEntity> followers = followRepository.findFollowerUsers(target.getId(), PageRequest.of(0, 12));

        assertEquals(List.of(newer.getId(), older.getId()), followers.stream().map(UserEntity::getId).toList());
        assertEquals(2, followRepository.countByIdFolloweeId(target.getId()));
    }

    private UserEntity socialUser(String email, String username) {
        return userRepository.save(new UserEntity(email, username, "", null, null));
    }

    private void setFollowCreatedAt(UUID followerId, UUID followeeId, OffsetDateTime createdAt) {
        jdbc.update(
                "update public.follows set created_at = ? where follower_id = ? and followee_id = ?",
                Timestamp.from(createdAt.toInstant()),
                followerId,
                followeeId
        );
    }

    private void deactivate(UUID userId) {
        jdbc.update("update public.users set is_active = false where id = ?", userId);
    }
}
