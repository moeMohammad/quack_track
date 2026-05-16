package com.quacktrack.repository;

import com.quacktrack.entity.CollectionItemEntity;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

public interface CollectionItemRepository extends JpaRepository<CollectionItemEntity, UUID> {

    List<CollectionItemEntity> findByCollectionIdOrderByPositionAscAddedAtAsc(UUID collectionId);

    List<CollectionItemEntity> findByCollectionIdInOrderByCollectionIdAscPositionAscAddedAtAsc(
            List<UUID> collectionIds);

    Optional<CollectionItemEntity> findByCollectionIdAndMediaId(UUID collectionId, UUID mediaId);

    Optional<CollectionItemEntity> findByIdAndCollectionId(UUID id, UUID collectionId);

    boolean existsByCollectionIdAndMediaId(UUID collectionId, UUID mediaId);

    @Query("select coalesce(max(i.position) + 1, 0) from CollectionItemEntity i where i.collectionId = :collectionId")
    int nextPosition(@Param("collectionId") UUID collectionId);
}
