package com.quacktrack.repository;

import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.entity.enums.MediaVariant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.data.domain.Pageable;
import org.springframework.data.jpa.repository.JpaRepository;

public interface MediaRepository extends JpaRepository<MediaEntity, UUID> {

    Optional<MediaEntity> findFirstByMediaTypeAndTmdbIdAndMediaVariant(
            MediaKind mediaType,
            long tmdbId,
            MediaVariant mediaVariant
    );

    default Optional<MediaEntity> findByMediaTypeAndTmdbId(MediaKind mediaType, long tmdbId) {
        return findByMediaTypeAndTmdbIdAndMediaVariant(mediaType, tmdbId, MediaVariant.main);
    }

    Optional<MediaEntity> findByMediaTypeAndTmdbIdAndMediaVariant(
            MediaKind mediaType,
            long tmdbId,
            MediaVariant mediaVariant
    );

    long countByMediaType(MediaKind mediaType);

    List<MediaEntity> findByMediaTypeOrderByUpdatedAtDesc(MediaKind mediaType, Pageable pageable);
}
