package com.quacktrack.repository;

import com.quacktrack.entity.CollectionEntity;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.data.jpa.repository.JpaRepository;

public interface CollectionRepository extends JpaRepository<CollectionEntity, UUID> {

    boolean existsByUserIdAndSlug(UUID userId, String slug);

    Optional<CollectionEntity> findByUserIdAndSlug(UUID userId, String slug);

    List<CollectionEntity> findByUserIdOrderByCreatedAtDesc(UUID userId);
}
