package com.quacktrack.repository;

import com.quacktrack.entity.RewatchEpisodeProgressEntity;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.data.jpa.repository.JpaRepository;

public interface RewatchEpisodeProgressRepository
        extends JpaRepository<RewatchEpisodeProgressEntity, UUID> {

    Optional<RewatchEpisodeProgressEntity> findByRewatchPassIdAndSeasonNumberAndEpisodeNumber(
            UUID rewatchPassId, int seasonNumber, int episodeNumber);

    List<RewatchEpisodeProgressEntity> findByRewatchPassIdAndSeasonNumber(
            UUID rewatchPassId, int seasonNumber);

    long countByRewatchPassIdAndWatchedTrue(UUID rewatchPassId);
}
