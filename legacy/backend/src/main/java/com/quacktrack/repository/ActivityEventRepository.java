package com.quacktrack.repository;

import com.quacktrack.entity.ActivityEventEntity;
import com.quacktrack.entity.enums.ActivityType;
import jakarta.persistence.LockModeType;
import java.time.OffsetDateTime;
import java.util.Optional;
import java.util.UUID;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Lock;

public interface ActivityEventRepository extends JpaRepository<ActivityEventEntity, UUID> {
    @Lock(LockModeType.PESSIMISTIC_WRITE)
    Optional<ActivityEventEntity> findFirstByActorIdAndActivityTypeAndMediaIdAndLibraryEntryIdAndSeasonNumberAndCreatedAtAfterOrderByCreatedAtDesc(
            UUID actorId,
            ActivityType activityType,
            UUID mediaId,
            UUID libraryEntryId,
            Integer seasonNumber,
            OffsetDateTime createdAt
    );
}
