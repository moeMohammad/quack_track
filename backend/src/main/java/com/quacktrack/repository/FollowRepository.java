package com.quacktrack.repository;

import com.quacktrack.entity.FollowEntity;
import com.quacktrack.entity.FollowEntity.FollowId;
import java.util.UUID;
import org.springframework.data.jpa.repository.JpaRepository;

public interface FollowRepository extends JpaRepository<FollowEntity, FollowId> {

    long countByIdFolloweeId(UUID followeeId);

    long countByIdFollowerId(UUID followerId);

    boolean existsByIdFollowerIdAndIdFolloweeId(UUID followerId, UUID followeeId);

    void deleteByIdFollowerIdAndIdFolloweeId(UUID followerId, UUID followeeId);
}
