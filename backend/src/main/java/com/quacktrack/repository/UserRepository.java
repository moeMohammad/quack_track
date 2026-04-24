package com.quacktrack.repository;

import com.quacktrack.entity.UserEntity;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.data.domain.Pageable;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

public interface UserRepository extends JpaRepository<UserEntity, UUID> {

    Optional<UserEntity> findByEmailIgnoreCase(String email);

    Optional<UserEntity> findByUsernameIgnoreCase(String username);

    boolean existsByEmailIgnoreCase(String email);

    boolean existsByUsernameIgnoreCase(String username);

    @Query("""
            select u
            from UserEntity u
            where u.active = true
              and lower(u.username) like lower(concat('%', :query, '%'))
            order by lower(u.username) asc
            """)
    List<UserEntity> searchActiveUsers(@Param("query") String query, Pageable pageable);
}
