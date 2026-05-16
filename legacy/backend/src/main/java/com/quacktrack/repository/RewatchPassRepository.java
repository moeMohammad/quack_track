package com.quacktrack.repository;

import com.quacktrack.entity.RewatchPassEntity;
import com.quacktrack.entity.enums.RewatchScope;
import com.quacktrack.entity.enums.RewatchStatus;
import java.util.Collection;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

public interface RewatchPassRepository extends JpaRepository<RewatchPassEntity, UUID> {

    Optional<RewatchPassEntity> findFirstByLibraryEntryIdAndScopeAndSeasonNumberAndStatus(
            UUID libraryEntryId, RewatchScope scope, Integer seasonNumber, RewatchStatus status);

    Optional<RewatchPassEntity> findFirstByLibraryEntryIdAndScopeAndStatusOrderByStartedAtDesc(
            UUID libraryEntryId, RewatchScope scope, RewatchStatus status);

    long countByLibraryEntryIdAndScopeAndStatus(
            UUID libraryEntryId, RewatchScope scope, RewatchStatus status);

    long countByLibraryEntryIdAndScopeAndSeasonNumberAndStatus(
            UUID libraryEntryId, RewatchScope scope, Integer seasonNumber, RewatchStatus status);

    @Query(value = """
            select rp.season_number, count(rp.id)
            from public.rewatch_passes rp
            where rp.library_entry_id = :libraryEntryId
              and rp.scope = 'season'::public.rewatch_scope
              and rp.status = 'completed'::public.rewatch_status
            group by rp.season_number
            """, nativeQuery = true)
    List<Object[]> countCompletedSeasonRewatchesByLibraryEntryId(
            @Param("libraryEntryId") UUID libraryEntryId);

    @Query(value = """
            select rp.library_entry_id, rp.season_number, count(rp.id)
            from public.rewatch_passes rp
            where rp.library_entry_id in (:entryIds)
              and rp.scope = 'season'::public.rewatch_scope
              and rp.status = 'completed'::public.rewatch_status
            group by rp.library_entry_id, rp.season_number
            """, nativeQuery = true)
    List<Object[]> countCompletedSeasonRewatchesByLibraryEntryIds(
            @Param("entryIds") Collection<UUID> entryIds);

    @Query(value = """
            select rp.library_entry_id, count(rp.id)
            from public.rewatch_passes rp
            where rp.library_entry_id in (:entryIds)
              and rp.scope = 'movie'::public.rewatch_scope
              and rp.status = 'completed'::public.rewatch_status
            group by rp.library_entry_id
            """, nativeQuery = true)
    List<Object[]> countCompletedMovieRewatchesByLibraryEntryIds(
            @Param("entryIds") Collection<UUID> entryIds);
}
