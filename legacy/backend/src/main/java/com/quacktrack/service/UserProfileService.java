package com.quacktrack.service;

import com.quacktrack.dto.response.ProfileStatsResponse;
import com.quacktrack.dto.response.UserProfileResponse;
import com.quacktrack.dto.response.UserSummaryResponse;
import com.quacktrack.entity.FollowEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.repository.FollowRepository;
import com.quacktrack.repository.ProfileStatsRepository;
import com.quacktrack.repository.UserRepository;
import java.util.List;
import java.util.UUID;
import org.springframework.data.domain.PageRequest;
import org.springframework.data.domain.Pageable;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
public class UserProfileService {

    private static final int USER_SUMMARY_LIMIT = 12;

    private final UserRepository userRepository;
    private final FollowRepository followRepository;
    private final ProfileStatsRepository profileStatsRepository;

    public UserProfileService(
            UserRepository userRepository,
            FollowRepository followRepository,
            ProfileStatsRepository profileStatsRepository
    ) {
        this.userRepository = userRepository;
        this.followRepository = followRepository;
        this.profileStatsRepository = profileStatsRepository;
    }

    public UserProfileResponse getProfile(String username, UUID viewerId) {
        UserEntity user = findProfileUser(username);
        return toResponse(user, viewerId);
    }

    public List<UserSummaryResponse> searchUsers(String rawQuery) {
        String query = rawQuery == null ? "" : rawQuery.strip();
        if (query.length() < 2) {
            return List.of();
        }
        return userRepository.searchActiveUsers(query, PageRequest.of(0, USER_SUMMARY_LIMIT))
                .stream()
                .map(this::toSummary)
                .toList();
    }

    public List<UserSummaryResponse> listFollowing(String username) {
        UserEntity user = findProfileUser(username);
        return followRepository.findFollowingUsers(user.getId(), summaryPage())
                .stream()
                .map(this::toSummary)
                .toList();
    }

    public List<UserSummaryResponse> listFollowers(String username) {
        UserEntity user = findProfileUser(username);
        return followRepository.findFollowerUsers(user.getId(), summaryPage())
                .stream()
                .map(this::toSummary)
                .toList();
    }

    @Transactional
    public UserProfileResponse follow(String username, UUID viewerId) {
        UserEntity target = requireTarget(username, viewerId);
        if (!followRepository.existsByIdFollowerIdAndIdFolloweeId(viewerId, target.getId())) {
            followRepository.save(new FollowEntity(viewerId, target.getId()));
        }
        return toResponse(target, viewerId);
    }

    @Transactional
    public UserProfileResponse unfollow(String username, UUID viewerId) {
        UserEntity target = requireTarget(username, viewerId);
        followRepository.deleteByIdFollowerIdAndIdFolloweeId(viewerId, target.getId());
        return toResponse(target, viewerId);
    }

    private UserEntity requireTarget(String username, UUID viewerId) {
        UserEntity target = findProfileUser(username);
        if (target.getId().equals(viewerId)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "You cannot follow yourself");
        }
        return target;
    }

    private UserEntity findProfileUser(String username) {
        UserEntity user = userRepository.findByUsernameIgnoreCase(username)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found"));
        if (!user.isActive()) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found");
        }
        return user;
    }

    private Pageable summaryPage() {
        return PageRequest.of(0, USER_SUMMARY_LIMIT);
    }

    private UserSummaryResponse toSummary(UserEntity user) {
        return new UserSummaryResponse(user.getId(), user.getUsername(), user.getAvatarUrl(), user.getRole());
    }

    private UserProfileResponse toResponse(UserEntity user, UUID viewerId) {
        long followers = followRepository.countByIdFolloweeId(user.getId());
        long following = followRepository.countByIdFollowerId(user.getId());
        boolean isSelf = viewerId != null && viewerId.equals(user.getId());
        boolean isFollowing = viewerId != null && !isSelf
                && followRepository.existsByIdFollowerIdAndIdFolloweeId(viewerId, user.getId());
        ProfileStatsResponse stats = profileStatsRepository.statsFor(user.getId());
        return new UserProfileResponse(
                user.getId(),
                user.getUsername(),
                user.getRole(),
                user.getBio(),
                user.getAvatarUrl(),
                user.getBannerUrl(),
                user.isEmailVerified(),
                user.getCreatedAt(),
                followers,
                following,
                isFollowing,
                isSelf,
                stats,
                user.getProfileVisibility()
        );
    }
}
