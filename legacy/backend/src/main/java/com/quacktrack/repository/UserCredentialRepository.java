package com.quacktrack.repository;

import com.quacktrack.entity.UserCredentialEntity;
import java.util.UUID;
import org.springframework.data.jpa.repository.JpaRepository;

public interface UserCredentialRepository extends JpaRepository<UserCredentialEntity, UUID> {
}
