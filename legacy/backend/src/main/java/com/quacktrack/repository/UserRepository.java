package com.quacktrack.repository;

import com.quacktrack.entity.UserEntity;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.data.domain.Pageable;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

public interface UserRepository extends JpaRepository<UserEntity, UUID> {

    Optional<UserEntity> findByEmailIgnoreCase(String email);

    Optional<UserEntity> findByUsernameIgnoreCase(String username);

    boolean existsByEmailIgnoreCase(String email);

    boolean existsByUsernameIgnoreCase(String username);

    long countByActiveTrue();

    List<UserEntity> findByActiveTrueOrderByUpdatedAtDesc(Pageable pageable);

    @Query(value = """
            select count(*)
            from public.users u
            where u.is_active = true
              and coalesce(u.profile_visibility::text, 'public') = 'public'
              and (
                select count(*)
                from public.library_entries le
                where le.user_id = u.id
              ) >= 5
              and exists (
                select 1
                from public.reviews r
                where r.user_id = u.id
                  and r.deleted_at is null
                  and char_length(btrim(r.body)) > 0
              )
            """, nativeQuery = true)
    long countIndexableProfiles();

    @Query(value = """
            select u.*
            from public.users u
            where u.is_active = true
              and coalesce(u.profile_visibility::text, 'public') = 'public'
              and (
                select count(*)
                from public.library_entries le
                where le.user_id = u.id
              ) >= 5
              and exists (
                select 1
                from public.reviews r
                where r.user_id = u.id
                  and r.deleted_at is null
                  and char_length(btrim(r.body)) > 0
              )
            order by u.updated_at desc
            """, nativeQuery = true)
    List<UserEntity> findIndexableProfilesOrderByUpdatedAtDesc(Pageable pageable);

    @Query("""
            select u
            from UserEntity u
            where u.active = true
              and lower(u.username) like lower(concat('%', :query, '%'))
            order by lower(u.username) asc
            """)
    List<UserEntity> searchActiveUsers(@Param("query") String query, Pageable pageable);

    @Modifying(clearAutomatically = true, flushAutomatically = true)
    @Query(value = """
            update public.users
            set account_status = 'active'::public.account_status,
                suspended_until = null,
                moderation_reason = null,
                restriction_started_at = null,
                restriction_actioned_by = null,
                ban_delete_after = null,
                updated_at = now()
            where id = :userId
            """, nativeQuery = true)
    int clearAccountRestriction(@Param("userId") UUID userId);
}
