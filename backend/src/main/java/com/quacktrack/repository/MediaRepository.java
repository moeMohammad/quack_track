package com.quacktrack.repository;

import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.enums.MediaKind;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.data.domain.Pageable;
import org.springframework.data.jpa.repository.JpaRepository;

public interface MediaRepository extends JpaRepository<MediaEntity, UUID> {

    Optional<MediaEntity> findByMediaTypeAndTmdbId(MediaKind mediaType, long tmdbId);

    long countByMediaType(MediaKind mediaType);

    List<MediaEntity> findByMediaTypeOrderByUpdatedAtDesc(MediaKind mediaType, Pageable pageable);
}
