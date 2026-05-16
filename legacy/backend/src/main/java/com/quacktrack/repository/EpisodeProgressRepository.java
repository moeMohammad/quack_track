package com.quacktrack.repository;

import com.quacktrack.entity.EpisodeProgressEntity;
import java.util.Collection;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

public interface EpisodeProgressRepository extends JpaRepository<EpisodeProgressEntity, UUID> {

    Optional<EpisodeProgressEntity> findByLibraryEntryIdAndSeasonNumberAndEpisodeNumber(
            UUID libraryEntryId, int seasonNumber, int episodeNumber);

    List<EpisodeProgressEntity> findByLibraryEntryIdAndSeasonNumber(UUID libraryEntryId, int seasonNumber);

    @Query("select ep.libraryEntryId, count(ep) from EpisodeProgressEntity ep"
            + " where ep.libraryEntryId in :entryIds and ep.watched = true"
            + " group by ep.libraryEntryId")
    List<Object[]> countWatchedByLibraryEntryIds(@Param("entryIds") Collection<UUID> entryIds);

    Optional<EpisodeProgressEntity> findFirstByLibraryEntryIdAndWatchedTrueOrderBySeasonNumberDescEpisodeNumberDesc(
            UUID libraryEntryId);

    long countByLibraryEntryIdAndSeasonNumberAndWatchedTrue(UUID libraryEntryId, int seasonNumber);
}
