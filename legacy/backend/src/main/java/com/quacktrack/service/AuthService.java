package com.quacktrack.service;

import com.quacktrack.dto.request.LoginRequest;
import com.quacktrack.dto.request.RegisterRequest;
import com.quacktrack.dto.request.UpdateProfileRequest;
import com.quacktrack.dto.response.AuthUserResponse;
import com.quacktrack.entity.UserCredentialEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.exception.AccountRestrictedException;
import com.quacktrack.repository.UserCredentialRepository;
import com.quacktrack.repository.UserRepository;
import java.time.OffsetDateTime;
import java.util.Locale;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Service;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
public class AuthService {

    private static final Logger LOGGER = LoggerFactory.getLogger(AuthService.class);
    private static final int LOGIN_LOCK_THRESHOLD = 5;
    private static final java.time.Duration LOGIN_LOCK_DURATION = java.time.Duration.ofMinutes(15);

    private final UserRepository userRepository;
    private final UserCredentialRepository credentialRepository;
    private final PasswordHashService passwordHashService;
    private final ProfileMediaService profileMediaService;
    private final EmailVerificationService emailVerificationService;

    public AuthService(
            UserRepository userRepository,
            UserCredentialRepository credentialRepository,
            PasswordHashService passwordHashService,
            ProfileMediaService profileMediaService,
            EmailVerificationService emailVerificationService
    ) {
        this.userRepository = userRepository;
        this.credentialRepository = credentialRepository;
        this.passwordHashService = passwordHashService;
        this.profileMediaService = profileMediaService;
        this.emailVerificationService = emailVerificationService;
    }

    @Transactional
    public UserEntity register(RegisterRequest request) {
        String normalizedEmail = request.email().trim().toLowerCase(Locale.ROOT);
        String normalizedUsername = request.username().trim().replaceAll(" +", " ");
        validateStrongPassword(request.password());

        if (normalizedUsername.length() < 3 || normalizedUsername.length() > 30) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Username must be 3-30 characters");
        }

        if (!Boolean.TRUE.equals(request.ageConfirmed())) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "You must confirm you are at least 16 years old");
        }

        if (!Boolean.TRUE.equals(request.acceptedTerms())) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "You must accept the Terms of Service");
        }

        if (userRepository.existsByEmailIgnoreCase(normalizedEmail)) {
            throw new ResponseStatusException(HttpStatus.CONFLICT, "Email is already in use");
        }

        if (userRepository.existsByUsernameIgnoreCase(normalizedUsername)) {
            throw new ResponseStatusException(HttpStatus.CONFLICT, "Username is already taken");
        }

        String passwordHash = passwordHashService.hash(request.password());
        UserEntity user = new UserEntity(
                normalizedEmail,
                normalizedUsername,
                "",
                null,
                null
        );
        OffsetDateTime now = OffsetDateTime.now();
        user.setAgeConfirmedAt(now);
        user.setTermsAcceptedAt(now);
        user = userRepository.save(user);

        credentialRepository.save(new UserCredentialEntity(user, passwordHash));

        sendVerificationEmailAfterCommit(user);

        return user;
    }

    @Transactional
    public UserEntity login(LoginRequest request) {
        validateLoginPasswordShape(request.password());
        String identifier = request.identifier().trim();
        UserEntity user = (identifier.contains("@")
                ? userRepository.findByEmailIgnoreCase(identifier)
                : userRepository.findByUsernameIgnoreCase(identifier))
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Invalid credentials"));

        UserCredentialEntity credentials = credentialRepository.findById(user.getId())
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Invalid credentials"));

        OffsetDateTime now = OffsetDateTime.now();
        if (credentials.isLockedAt(now)) {
            throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Invalid credentials");
        }

        boolean matches = passwordHashService.matches(request.password(), credentials.getPasswordHash());
        if (!matches) {
            credentials.recordFailedLogin(now, LOGIN_LOCK_THRESHOLD, LOGIN_LOCK_DURATION);
            credentialRepository.save(credentials);
            throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Invalid credentials");
        }

        if (user.isSuspensionExpired(now)) {
            userRepository.clearAccountRestriction(user.getId());
            user.markRestrictionCleared();
        } else if (user.isAccountRestricted()) {
            throw new AccountRestrictedException(
                    user.getAccountStatus(),
                    user.getModerationReason(),
                    user.getSuspendedUntil(),
                    user.getBanDeleteAfter()
            );
        }

        boolean shouldSaveCredentials = false;
        if (credentials.getFailedLoginAttempts() > 0 || credentials.getLockedUntil() != null) {
            credentials.clearLoginFailures();
            shouldSaveCredentials = true;
        }
        if (passwordHashService.needsUpgrade(credentials.getPasswordHash())) {
            credentials.updatePasswordHash(passwordHashService.hash(request.password()));
            shouldSaveCredentials = true;
        }
        if (shouldSaveCredentials) {
            credentialRepository.save(credentials);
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

    @Transactional
    public void deleteAccount(UUID userId, String password) {
        validateLoginPasswordShape(password);
        UserEntity user = userRepository.findById(userId)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found"));
        UserCredentialEntity credentials = credentialRepository.findById(userId)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Invalid credentials"));

        boolean matches = passwordHashService.matches(password, credentials.getPasswordHash());
        if (!matches) {
            throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Invalid credentials");
        }

        profileMediaService.deleteManagedProfileMedia(user);
        credentialRepository.delete(credentials);
        userRepository.delete(user);
    }

    public AuthUserResponse toResponse(UserEntity user) {
        return new AuthUserResponse(
                user.getId(),
                user.getEmail(),
                user.getUsername(),
                user.getRole(),
                user.getBio(),
                user.getAvatarUrl(),
                user.getBannerUrl(),
                user.isEmailVerified()
        );
    }

    private void validateLoginPasswordShape(String password) {
        if (password == null || password.length() < 8 || password.length() > 120) {
            throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Invalid credentials");
        }
    }

    private void validateStrongPassword(String password) {
        if (password == null
                || password.length() < 8
                || password.length() > 120
                || password.chars().noneMatch(Character::isUpperCase)
                || password.chars().noneMatch(Character::isLowerCase)
                || password.chars().noneMatch(Character::isDigit)
                || password.chars().noneMatch(character -> !Character.isLetterOrDigit(character))) {
            throw new ResponseStatusException(
                    HttpStatus.BAD_REQUEST,
                    "Password must be 8-120 characters and include uppercase, lowercase, number, and symbol"
            );
        }
    }

    private void sendVerificationEmailAfterCommit(UserEntity user) {
        if (!TransactionSynchronizationManager.isSynchronizationActive()) {
            sendVerificationEmailSafely(user);
            return;
        }

        TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
            @Override
            public void afterCommit() {
                sendVerificationEmailSafely(user);
            }
        });
    }

    private void sendVerificationEmailSafely(UserEntity user) {
        try {
            emailVerificationService.sendVerificationEmail(user);
        } catch (RuntimeException exception) {
            LOGGER.warn("Could not send verification email for user {}", user.getId(), exception);
        }
    }
}
