package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.when;

import com.quacktrack.dto.response.ProfileStatsResponse;
import com.quacktrack.dto.response.UserSummaryResponse;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.repository.FollowRepository;
import com.quacktrack.repository.ProfileStatsRepository;
import com.quacktrack.repository.UserRepository;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.data.domain.Pageable;
import org.springframework.http.HttpStatus;
import org.springframework.test.util.ReflectionTestUtils;
import org.springframework.web.server.ResponseStatusException;

class UserProfileServiceTest {

    @Test
    void searchUsersTrimsQueryAndRequiresAtLeastTwoCharacters() {
        UserRepository userRepository = mock(UserRepository.class);
        FollowRepository followRepository = mock(FollowRepository.class);
        ProfileStatsRepository statsRepository = mock(ProfileStatsRepository.class);
        UserProfileService service = new UserProfileService(userRepository, followRepository, statsRepository);

        assertTrue(service.searchUsers(" d ").isEmpty());

        verifyNoInteractions(userRepository);
        verifyNoInteractions(followRepository);
        verifyNoInteractions(statsRepository);
    }

    @Test
    void searchUsersReturnsAvatarAndUsernameSummaries() {
        UserRepository userRepository = mock(UserRepository.class);
        FollowRepository followRepository = mock(FollowRepository.class);
        ProfileStatsRepository statsRepository = mock(ProfileStatsRepository.class);
        UserProfileService service = new UserProfileService(userRepository, followRepository, statsRepository);

        UserEntity duck = user("duck-1", "duck@example.com", "Duck Fan", "https://cdn.example.com/duck.webp");
        when(userRepository.searchActiveUsers(org.mockito.ArgumentMatchers.eq("duck"), org.mockito.ArgumentMatchers.any(Pageable.class)))
                .thenReturn(List.of(duck));

        List<UserSummaryResponse> results = service.searchUsers("  duck  ");

        assertEquals(1, results.size());
        assertEquals(duck.getId(), results.getFirst().id());
        assertEquals("Duck Fan", results.getFirst().username());
        assertEquals("https://cdn.example.com/duck.webp", results.getFirst().avatarUrl());

        ArgumentCaptor<Pageable> pageable = ArgumentCaptor.forClass(Pageable.class);
        verify(userRepository).searchActiveUsers(org.mockito.ArgumentMatchers.eq("duck"), pageable.capture());
        assertEquals(12, pageable.getValue().getPageSize());
    }

    @Test
    void listFollowingResolvesProfileAndReturnsNewestUserSummaries() {
        UserRepository userRepository = mock(UserRepository.class);
        FollowRepository followRepository = mock(FollowRepository.class);
        ProfileStatsRepository statsRepository = mock(ProfileStatsRepository.class);
        UserProfileService service = new UserProfileService(userRepository, followRepository, statsRepository);

        UserEntity target = user("duck-1", "duck@example.com", "Duck Fan", null);
        UserEntity followed = user("goose-1", "goose@example.com", "Goose Fan", "https://cdn.example.com/goose.webp");
        when(userRepository.findByUsernameIgnoreCase("Duck Fan")).thenReturn(Optional.of(target));
        when(followRepository.findFollowingUsers(org.mockito.ArgumentMatchers.eq(target.getId()), org.mockito.ArgumentMatchers.any(Pageable.class)))
                .thenReturn(List.of(followed));

        List<UserSummaryResponse> results = service.listFollowing("Duck Fan");

        assertEquals(1, results.size());
        assertEquals("Goose Fan", results.getFirst().username());
        assertEquals("https://cdn.example.com/goose.webp", results.getFirst().avatarUrl());
    }

    @Test
    void listFollowersResolvesProfileAndReturnsNewestUserSummaries() {
        UserRepository userRepository = mock(UserRepository.class);
        FollowRepository followRepository = mock(FollowRepository.class);
        ProfileStatsRepository statsRepository = mock(ProfileStatsRepository.class);
        UserProfileService service = new UserProfileService(userRepository, followRepository, statsRepository);

        UserEntity target = user("duck-1", "duck@example.com", "Duck Fan", null);
        UserEntity follower = user("heron-1", "heron@example.com", "Heron Fan", null);
        when(userRepository.findByUsernameIgnoreCase("Duck Fan")).thenReturn(Optional.of(target));
        when(followRepository.findFollowerUsers(org.mockito.ArgumentMatchers.eq(target.getId()), org.mockito.ArgumentMatchers.any(Pageable.class)))
                .thenReturn(List.of(follower));

        List<UserSummaryResponse> results = service.listFollowers("Duck Fan");

        assertEquals(1, results.size());
        assertEquals("Heron Fan", results.getFirst().username());
    }

    @Test
    void getProfileReturnsRoleForProfileTag() {
        UserRepository userRepository = mock(UserRepository.class);
        FollowRepository followRepository = mock(FollowRepository.class);
        ProfileStatsRepository statsRepository = mock(ProfileStatsRepository.class);
        UserProfileService service = new UserProfileService(userRepository, followRepository, statsRepository);

        UserEntity owner = user("owner-1", "owner@example.com", "Owner Fan", null);
        ReflectionTestUtils.setField(owner, "role", "owner");
        when(userRepository.findByUsernameIgnoreCase("Owner Fan")).thenReturn(Optional.of(owner));
        when(statsRepository.statsFor(owner.getId())).thenReturn(ProfileStatsResponse.empty());

        var response = service.getProfile("Owner Fan", null);

        assertEquals("owner", response.role());
    }

    @Test
    void getProfileReturnsEmailVerificationState() {
        UserRepository userRepository = mock(UserRepository.class);
        FollowRepository followRepository = mock(FollowRepository.class);
        ProfileStatsRepository statsRepository = mock(ProfileStatsRepository.class);
        UserProfileService service = new UserProfileService(userRepository, followRepository, statsRepository);

        UserEntity user = user("duck-1", "duck@example.com", "Duck Fan", null);
        user.markEmailVerified(OffsetDateTime.now().minusDays(1));
        when(userRepository.findByUsernameIgnoreCase("Duck Fan")).thenReturn(Optional.of(user));
        when(statsRepository.statsFor(user.getId())).thenReturn(ProfileStatsResponse.empty());

        var response = service.getProfile("Duck Fan", null);

        assertTrue(response.emailVerified());
    }

    @Test
    void getProfileTreatsInactiveUsersAsNotFound() {
        UserRepository userRepository = mock(UserRepository.class);
        FollowRepository followRepository = mock(FollowRepository.class);
        ProfileStatsRepository statsRepository = mock(ProfileStatsRepository.class);
        UserProfileService service = new UserProfileService(userRepository, followRepository, statsRepository);

        UserEntity deleted = user("deleted-1", "deleted@example.com", "deleted_f35529fbf641", null);
        ReflectionTestUtils.setField(deleted, "active", false);
        when(userRepository.findByUsernameIgnoreCase("deleted_f35529fbf641")).thenReturn(Optional.of(deleted));

        ResponseStatusException exception = assertThrows(
                ResponseStatusException.class,
                () -> service.getProfile("deleted_f35529fbf641", null)
        );

        assertEquals(HttpStatus.NOT_FOUND, exception.getStatusCode());
        verifyNoInteractions(statsRepository);
    }

    @Test
    void followTreatsInactiveUsersAsNotFound() {
        UserRepository userRepository = mock(UserRepository.class);
        FollowRepository followRepository = mock(FollowRepository.class);
        ProfileStatsRepository statsRepository = mock(ProfileStatsRepository.class);
        UserProfileService service = new UserProfileService(userRepository, followRepository, statsRepository);

        UserEntity deleted = user("deleted-1", "deleted@example.com", "deleted_f35529fbf641", null);
        ReflectionTestUtils.setField(deleted, "active", false);
        when(userRepository.findByUsernameIgnoreCase("deleted_f35529fbf641")).thenReturn(Optional.of(deleted));

        ResponseStatusException exception = assertThrows(
                ResponseStatusException.class,
                () -> service.follow("deleted_f35529fbf641", UUID.randomUUID())
        );

        assertEquals(HttpStatus.NOT_FOUND, exception.getStatusCode());
        verify(followRepository, never()).save(any());
    }

    private UserEntity user(String seed, String email, String username, String avatarUrl) {
        UserEntity user = new UserEntity(email, username, "", avatarUrl, null);
        ReflectionTestUtils.setField(user, "id", UUID.nameUUIDFromBytes(seed.getBytes(java.nio.charset.StandardCharsets.UTF_8)));
        return user;
    }
}
