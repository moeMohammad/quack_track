package com.quacktrack.repository;

import com.quacktrack.entity.UserSessionEntity;
import java.time.OffsetDateTime;
import java.util.Optional;
import java.util.UUID;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

public interface UserSessionRepository extends JpaRepository<UserSessionEntity, UUID> {

    @Query("""
            select s
            from UserSessionEntity s
            join fetch s.user
            where s.tokenHash = :tokenHash
              and s.revokedAt is null
              and s.expiresAt > :now
            """)
    Optional<UserSessionEntity> findActiveSession(@Param("tokenHash") String tokenHash, @Param("now") OffsetDateTime now);
}
