package com.quacktrack.service;

import com.quacktrack.config.AuthProperties;
import com.quacktrack.dto.request.LoginRequest;
import com.quacktrack.dto.request.RegisterRequest;
import com.quacktrack.dto.request.UpdateProfileRequest;
import com.quacktrack.dto.response.AuthUserResponse;
import com.quacktrack.entity.UserCredentialEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.repository.UserCredentialRepository;
import com.quacktrack.repository.UserRepository;
import java.util.Locale;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
public class AuthService {

    private final UserRepository userRepository;
    private final UserCredentialRepository credentialRepository;
    private final PasswordEncoder passwordEncoder;
    private final AuthProperties authProperties;

    public AuthService(
            UserRepository userRepository,
            UserCredentialRepository credentialRepository,
            PasswordEncoder passwordEncoder,
            AuthProperties authProperties
    ) {
        this.userRepository = userRepository;
        this.credentialRepository = credentialRepository;
        this.passwordEncoder = passwordEncoder;
        this.authProperties = authProperties;
    }

    public UserEntity register(RegisterRequest request) {
        String normalizedEmail = request.email().trim().toLowerCase(Locale.ROOT);
        String normalizedUsername = request.username().trim().replaceAll(" +", " ");

        if (normalizedUsername.length() < 3 || normalizedUsername.length() > 30) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Username must be 3-30 characters");
        }

        if (userRepository.existsByEmailIgnoreCase(normalizedEmail)) {
            throw new ResponseStatusException(HttpStatus.CONFLICT, "Email is already in use");
        }

        if (userRepository.existsByUsernameIgnoreCase(normalizedUsername)) {
            throw new ResponseStatusException(HttpStatus.CONFLICT, "Username is already taken");
        }

        UserEntity user = userRepository.save(new UserEntity(
                normalizedEmail,
                normalizedUsername,
                "",
                null,
                null
        ));

        credentialRepository.save(new UserCredentialEntity(
                user,
                passwordEncoder.encode(request.password() + authProperties.passwordPepper())
        ));

        return user;
    }

    public UserEntity login(LoginRequest request) {
        String identifier = request.identifier().trim();
        UserEntity user = (identifier.contains("@")
                ? userRepository.findByEmailIgnoreCase(identifier)
                : userRepository.findByUsernameIgnoreCase(identifier))
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Invalid credentials"));

        UserCredentialEntity credentials = credentialRepository.findById(user.getId())
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Invalid credentials"));

        boolean matches = passwordEncoder.matches(request.password() + authProperties.passwordPepper(), credentials.getPasswordHash());
        if (!matches) {
            throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Invalid credentials");
        }

        return user;
    }

    @Transactional
    public UserEntity updateProfile(UUID userId, UpdateProfileRequest request) {
        UserEntity user = userRepository.findById(userId)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found"));

        if (request.bio() != null) {
            user.setBio(request.bio().trim());
        }

        return userRepository.save(user);
    }

    public AuthUserResponse toResponse(UserEntity user) {
        return new AuthUserResponse(
                user.getId(),
                user.getEmail(),
                user.getUsername(),
                user.getBio(),
                user.getAvatarUrl(),
                user.getBannerUrl()
        );
    }
}
