package com.quacktrack.repository;

import com.quacktrack.entity.FollowEntity;
import com.quacktrack.entity.FollowEntity.FollowId;
import com.quacktrack.entity.UserEntity;
import java.util.List;
import java.util.UUID;
import org.springframework.data.domain.Pageable;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

public interface FollowRepository extends JpaRepository<FollowEntity, FollowId> {

    long countByIdFolloweeId(UUID followeeId);

    long countByIdFollowerId(UUID followerId);

    boolean existsByIdFollowerIdAndIdFolloweeId(UUID followerId, UUID followeeId);

    void deleteByIdFollowerIdAndIdFolloweeId(UUID followerId, UUID followeeId);

    @Query("""
            select u
            from UserEntity u
            join FollowEntity f on f.id.followeeId = u.id
            where f.id.followerId = :userId
            order by f.createdAt desc
            """)
    List<UserEntity> findFollowingUsers(@Param("userId") UUID userId, Pageable pageable);

    @Query("""
            select u
            from UserEntity u
            join FollowEntity f on f.id.followerId = u.id
            where f.id.followeeId = :userId
            order by f.createdAt desc
            """)
    List<UserEntity> findFollowerUsers(@Param("userId") UUID userId, Pageable pageable);
}
