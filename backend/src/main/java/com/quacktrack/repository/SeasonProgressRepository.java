package com.quacktrack.repository;

import com.quacktrack.entity.SeasonProgressEntity;
import com.quacktrack.entity.enums.LibraryStatus;
import java.util.Optional;
import java.util.UUID;
import org.springframework.data.jpa.repository.JpaRepository;

public interface SeasonProgressRepository extends JpaRepository<SeasonProgressEntity, UUID> {

    Optional<SeasonProgressEntity> findByLibraryEntryIdAndSeasonNumber(UUID libraryEntryId, int seasonNumber);

    long countByLibraryEntryIdAndStatus(UUID libraryEntryId, LibraryStatus status);

    long countByLibraryEntryIdAndStatusAndSeasonNumberGreaterThan(
            UUID libraryEntryId, LibraryStatus status, int seasonNumber);

    java.util.List<SeasonProgressEntity> findByLibraryEntryIdInOrderBySeasonNumberAsc(
            java.util.Collection<UUID> libraryEntryIds);
}
