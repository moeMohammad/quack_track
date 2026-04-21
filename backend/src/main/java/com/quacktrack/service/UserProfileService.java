package com.quacktrack.service;

import com.quacktrack.dto.response.ProfileStatsResponse;
import com.quacktrack.dto.response.UserProfileResponse;
import com.quacktrack.entity.FollowEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.repository.FollowRepository;
import com.quacktrack.repository.ProfileStatsRepository;
import com.quacktrack.repository.UserRepository;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
public class UserProfileService {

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
        UserEntity user = userRepository.findByUsernameIgnoreCase(username)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found"));
        return toResponse(user, viewerId);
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
        UserEntity target = userRepository.findByUsernameIgnoreCase(username)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found"));
        if (target.getId().equals(viewerId)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "You cannot follow yourself");
        }
        return target;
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
                user.getBio(),
                user.getAvatarUrl(),
                user.getBannerUrl(),
                user.getCreatedAt(),
                followers,
                following,
                isFollowing,
                isSelf,
                stats
        );
    }
}
