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

    @Query("""
            select count(u)
            from UserEntity u
            join FollowEntity f on f.id.followerId = u.id
            where f.id.followeeId = :followeeId
              and u.active = true
            """)
    long countByIdFolloweeId(@Param("followeeId") UUID followeeId);

    @Query("""
            select count(u)
            from UserEntity u
            join FollowEntity f on f.id.followeeId = u.id
            where f.id.followerId = :followerId
              and u.active = true
            """)
    long countByIdFollowerId(@Param("followerId") UUID followerId);

    boolean existsByIdFollowerIdAndIdFolloweeId(UUID followerId, UUID followeeId);

    void deleteByIdFollowerIdAndIdFolloweeId(UUID followerId, UUID followeeId);

    @Query("""
            select u
            from UserEntity u
            join FollowEntity f on f.id.followeeId = u.id
            where f.id.followerId = :userId
              and u.active = true
            order by f.createdAt desc
            """)
    List<UserEntity> findFollowingUsers(@Param("userId") UUID userId, Pageable pageable);

    @Query("""
            select u
            from UserEntity u
            join FollowEntity f on f.id.followerId = u.id
            where f.id.followeeId = :userId
              and u.active = true
            order by f.createdAt desc
            """)
    List<UserEntity> findFollowerUsers(@Param("userId") UUID userId, Pageable pageable);
}
