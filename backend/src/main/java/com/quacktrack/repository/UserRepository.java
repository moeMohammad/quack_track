package com.quacktrack.repository;

import com.quacktrack.entity.UserEntity;
import java.util.Optional;
import java.util.UUID;
import org.springframework.data.jpa.repository.JpaRepository;

public interface UserRepository extends JpaRepository<UserEntity, UUID> {

    Optional<UserEntity> findByEmailIgnoreCase(String email);

    Optional<UserEntity> findByHandle(String handle);

    boolean existsByEmailIgnoreCase(String email);

    boolean existsByHandleIgnoreCase(String handle);
}
