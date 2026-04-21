package com.quacktrack.repository;

import com.quacktrack.entity.LibraryEntryEntity;
import com.quacktrack.entity.enums.LibraryStatus;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.data.jpa.repository.JpaRepository;

public interface LibraryEntryRepository extends JpaRepository<LibraryEntryEntity, UUID> {

    Optional<LibraryEntryEntity> findByUserIdAndMediaId(UUID userId, UUID mediaId);

    List<LibraryEntryEntity> findByUserIdAndStatus(UUID userId, LibraryStatus status);

    List<LibraryEntryEntity> findByUserId(UUID userId);
}
