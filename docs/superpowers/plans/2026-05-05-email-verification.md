# Email Verification Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add backend-owned email verification with a persistent unverified-email notification, resend confirmation dialog, verification link handling, and a compact profile verified indicator.

**Architecture:** The backend owns verification state and tokens. `public.users.email_verified_at` stores account state, `private.email_verification_tokens` stores hashed one-time tokens, and Spring services send Resend emails plus verify links. The frontend derives the persistent notification from `AuthUser.emailVerified === false` rather than storing a social notification row.

**Tech Stack:** Spring Boot 4, Spring Security, Spring Data JPA, PostgreSQL/Supabase, Resend Java SDK, React 19, React Router, TanStack Query, Vitest, Testing Library.

---

## File Structure

- Create: `supabase/migrations/20260505000000_email_verification.sql`
  Adds `public.users.email_verified_at` and `private.email_verification_tokens`.
- Modify: `backend/src/main/resources/application.properties`
  Adds email verification token lifetime and redirect/link base URL settings.
- Create: `backend/src/main/java/com/quacktrack/config/EmailVerificationProperties.java`
  Holds `frontendBaseUrl`, `backendBaseUrl`, and `tokenMinutes`.
- Modify: `backend/src/main/java/com/quacktrack/entity/UserEntity.java`
  Maps `email_verified_at` and exposes verified helpers.
- Create: `backend/src/main/java/com/quacktrack/entity/EmailVerificationTokenEntity.java`
  JPA mapping for hashed verification tokens.
- Create: `backend/src/main/java/com/quacktrack/repository/EmailVerificationTokenRepository.java`
  Finds tokens by hash and marks outstanding tokens used.
- Create: `backend/src/main/java/com/quacktrack/service/EmailVerificationEmailSender.java`
  Interface for sending verification links.
- Create: `backend/src/main/java/com/quacktrack/service/ResendEmailVerificationEmailSender.java`
  Resend implementation for verification emails.
- Create: `backend/src/main/java/com/quacktrack/service/EmailVerificationService.java`
  Generates, resends, verifies, hashes, and expires verification tokens.
- Modify: `backend/src/main/java/com/quacktrack/service/AuthService.java`
  Sends a verification email after signup and returns `emailVerified`.
- Modify: `backend/src/main/java/com/quacktrack/controller/AuthController.java`
  Adds resend and verify endpoints.
- Modify: `backend/src/main/java/com/quacktrack/config/SecurityConfig.java`
  Allows public verify-link endpoint and authenticated resend endpoint.
- Modify: `backend/src/main/java/com/quacktrack/security/SessionPrincipal.java`
  Carries email verification state.
- Modify: `backend/src/main/java/com/quacktrack/service/SessionService.java`
  Populates `SessionPrincipal.emailVerified`.
- Modify: `backend/src/main/java/com/quacktrack/dto/response/AuthUserResponse.java`
  Adds `emailVerified`.
- Modify: `backend/src/main/java/com/quacktrack/dto/response/UserProfileResponse.java`
  Adds `emailVerified`.
- Modify: `backend/src/main/java/com/quacktrack/service/UserProfileService.java`
  Returns profile verification state.
- Test: `backend/src/test/java/com/quacktrack/service/EmailVerificationServiceTest.java`
- Test: `backend/src/test/java/com/quacktrack/service/AuthServiceTest.java`
- Test: `backend/src/test/java/com/quacktrack/controller/AuthControllerTest.java`
- Test: `backend/src/test/java/com/quacktrack/controller/AuthSecurityIntegrationTest.java`
- Test: `backend/src/test/java/com/quacktrack/service/UserProfileServiceTest.java`
- Modify: `frontend/src/auth/types.ts`
  Adds `emailVerified` to `AuthUser`.
- Modify: `frontend/src/auth/api.ts`
  Adds `resendVerificationEmail()`.
- Modify: `frontend/src/auth/queryHooks.ts`
  Adds `useResendVerificationEmail()`.
- Create: `frontend/src/notifications/emailVerification.ts`
  Builds and identifies the synthetic verification notification.
- Create: `frontend/src/notifications/VerificationEmailDialog.tsx`
  Confirmation dialog used by navbar and notifications page.
- Modify: `frontend/src/notifications/api.ts`
  Exports display notification union types without changing server DTO parsing.
- Modify: `frontend/src/notifications/utils.ts`
  Labels social notifications and the synthetic verification notice.
- Modify: `frontend/src/components/Navbar.tsx`
  Prepends the verification notice and opens the resend dialog.
- Modify: `frontend/src/pages/NotificationsPage.tsx`
  Prepends the verification notice and opens the resend dialog.
- Create: `frontend/src/components/VerifiedBadge.tsx`
  Compact checkmark plus `Verified` label.
- Modify: `frontend/src/pages/ProfilePage.tsx`
  Renders `VerifiedBadge` beside profile title content.
- Modify: `frontend/src/users/api.ts`
  Adds `emailVerified` to `UserProfile`.
- Modify: `frontend/src/App.tsx`
  Handles verification status query parameters after redirect.
- Modify: `frontend/src/index.css`
  Adds responsive styles for the dialog, notification rows, status banner, and verified badge.
- Test: `frontend/src/components/Navbar.test.tsx`
- Test: `frontend/src/pages/NotificationsPage.test.tsx`
- Test: `frontend/src/pages/ProfilePage.test.tsx`
- Test: `frontend/src/__tests__/app-routes.test.tsx`

---

### Task 1: Local-First Supabase Migration

**Files:**
- Create: `supabase/migrations/20260505000000_email_verification.sql`

- [ ] **Step 1: Apply the migration locally with `supabase-local` MCP**

Use `mcp__supabase_local__.apply_migration` with name `email_verification` and this SQL:

```sql
alter table public.users
  add column if not exists email_verified_at timestamptz;

create schema if not exists private;

create table if not exists private.email_verification_tokens (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references public.users (id) on delete cascade,
  token_hash text not null unique,
  expires_at timestamptz not null,
  used_at timestamptz,
  created_at timestamptz not null default now()
);

create index if not exists email_verification_tokens_user_id_idx
  on private.email_verification_tokens (user_id);

create index if not exists email_verification_tokens_expires_at_idx
  on private.email_verification_tokens (expires_at);

create index if not exists email_verification_tokens_active_lookup_idx
  on private.email_verification_tokens (token_hash, expires_at)
  where used_at is null;

revoke all on table private.email_verification_tokens from anon, authenticated;
```

Expected: local MCP returns success.

- [ ] **Step 2: Save the same SQL in the migration file**

Create `supabase/migrations/20260505000000_email_verification.sql` with the exact SQL from Step 1.

- [ ] **Step 3: Inspect local tables**

Use `mcp__supabase_local__.list_tables` for schemas `["public", "private"]` with `verbose: true`.

Expected:
- `public.users` includes `email_verified_at`.
- `private.email_verification_tokens` includes `token_hash`, `expires_at`, and `used_at`.

- [ ] **Step 4: Run local advisors**

Use `mcp__supabase_local__.get_advisors` for `security` and `performance`.

Expected: no new issue requiring a change to this migration.

- [ ] **Step 5: Commit migration**

```bash
git add supabase/migrations/20260505000000_email_verification.sql
git commit -m "db: add email verification tables"
```

---

### Task 2: Backend Verification Service Tests

**Files:**
- Create: `backend/src/test/java/com/quacktrack/service/EmailVerificationServiceTest.java`

- [ ] **Step 1: Write failing service tests**

Create this test class:

```java
package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.when;

import com.quacktrack.config.EmailVerificationProperties;
import com.quacktrack.entity.EmailVerificationTokenEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.repository.EmailVerificationTokenRepository;
import com.quacktrack.repository.UserRepository;
import java.time.OffsetDateTime;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.test.util.ReflectionTestUtils;
import org.springframework.web.server.ResponseStatusException;

class EmailVerificationServiceTest {

    @Test
    void sendVerificationEmailCreatesHashedTokenAndSendsBackendLink() {
        UserRepository userRepository = org.mockito.Mockito.mock(UserRepository.class);
        EmailVerificationTokenRepository tokenRepository = org.mockito.Mockito.mock(EmailVerificationTokenRepository.class);
        EmailVerificationEmailSender emailSender = org.mockito.Mockito.mock(EmailVerificationEmailSender.class);
        EmailVerificationService service = service(userRepository, tokenRepository, emailSender);
        UserEntity user = user(false);
        when(tokenRepository.save(any())).thenAnswer(invocation -> invocation.getArgument(0));

        service.sendVerificationEmail(user);

        ArgumentCaptor<EmailVerificationTokenEntity> tokenCaptor = ArgumentCaptor.forClass(EmailVerificationTokenEntity.class);
        verify(tokenRepository).save(tokenCaptor.capture());
        ArgumentCaptor<String> verifyUrlCaptor = ArgumentCaptor.forClass(String.class);
        verify(emailSender).sendVerificationEmail(org.mockito.Mockito.eq("duck@example.com"), verifyUrlCaptor.capture());

        String verifyUrl = verifyUrlCaptor.getValue();
        String rawToken = verifyUrl.substring(verifyUrl.indexOf("token=") + "token=".length());
        assertTrue(verifyUrl.startsWith("http://localhost:8080/api/auth/verify-email?token="));
        assertTrue(tokenCaptor.getValue().getTokenHash().length() > 20);
        assertTrue(!tokenCaptor.getValue().getTokenHash().equals(rawToken));
        assertTrue(tokenCaptor.getValue().getExpiresAt().isAfter(OffsetDateTime.now().plusMinutes(59)));
    }

    @Test
    void resendRejectsAlreadyVerifiedUsers() {
        UserRepository userRepository = org.mockito.Mockito.mock(UserRepository.class);
        EmailVerificationTokenRepository tokenRepository = org.mockito.Mockito.mock(EmailVerificationTokenRepository.class);
        EmailVerificationEmailSender emailSender = org.mockito.Mockito.mock(EmailVerificationEmailSender.class);
        EmailVerificationService service = service(userRepository, tokenRepository, emailSender);
        UserEntity user = user(true);
        when(userRepository.findById(user.getId())).thenReturn(Optional.of(user));

        assertThrows(ResponseStatusException.class, () -> service.resendVerificationEmail(user.getId()));

        verifyNoInteractions(tokenRepository);
        verifyNoInteractions(emailSender);
    }

    @Test
    void verifyEmailMarksUserVerifiedAndConsumesOutstandingTokens() {
        UserRepository userRepository = org.mockito.Mockito.mock(UserRepository.class);
        EmailVerificationTokenRepository tokenRepository = org.mockito.Mockito.mock(EmailVerificationTokenRepository.class);
        EmailVerificationEmailSender emailSender = org.mockito.Mockito.mock(EmailVerificationEmailSender.class);
        EmailVerificationService service = service(userRepository, tokenRepository, emailSender);
        UserEntity user = user(false);
        EmailVerificationTokenEntity token = new EmailVerificationTokenEntity(
                user,
                "hashed-token",
                OffsetDateTime.now().plusMinutes(60)
        );
        when(tokenRepository.findByTokenHash(any())).thenReturn(Optional.of(token));

        service.verifyEmail("raw-token");

        assertTrue(user.isEmailVerified());
        assertTrue(token.getUsedAt() != null);
        verify(userRepository).save(user);
        verify(tokenRepository).save(token);
        verify(tokenRepository).markUnusedTokensUsedForUser(org.mockito.Mockito.eq(user.getId()), any());
    }

    @Test
    void verifyEmailRejectsExpiredToken() {
        EmailVerificationTokenRepository tokenRepository = org.mockito.Mockito.mock(EmailVerificationTokenRepository.class);
        EmailVerificationService service = service(
                org.mockito.Mockito.mock(UserRepository.class),
                tokenRepository,
                org.mockito.Mockito.mock(EmailVerificationEmailSender.class)
        );
        when(tokenRepository.findByTokenHash(any())).thenReturn(Optional.of(
                new EmailVerificationTokenEntity(user(false), "hashed-token", OffsetDateTime.now().minusMinutes(1))
        ));

        assertThrows(ResponseStatusException.class, () -> service.verifyEmail("expired"));
    }

    @Test
    void sendVerificationEmailDoesNothingForVerifiedUser() {
        EmailVerificationTokenRepository tokenRepository = org.mockito.Mockito.mock(EmailVerificationTokenRepository.class);
        EmailVerificationEmailSender emailSender = org.mockito.Mockito.mock(EmailVerificationEmailSender.class);
        EmailVerificationService service = service(
                org.mockito.Mockito.mock(UserRepository.class),
                tokenRepository,
                emailSender
        );

        service.sendVerificationEmail(user(true));

        verify(tokenRepository, never()).save(any());
        verifyNoInteractions(emailSender);
    }

    private EmailVerificationService service(
            UserRepository userRepository,
            EmailVerificationTokenRepository tokenRepository,
            EmailVerificationEmailSender emailSender
    ) {
        return new EmailVerificationService(
                userRepository,
                tokenRepository,
                new EmailVerificationProperties("http://localhost:5173", "http://localhost:8080", 60),
                emailSender
        );
    }

    private UserEntity user(boolean verified) {
        UserEntity user = new UserEntity("duck@example.com", "Duck Fan", "", null, null);
        ReflectionTestUtils.setField(user, "id", UUID.fromString("11111111-1111-1111-1111-111111111111"));
        if (verified) {
            user.markEmailVerified(OffsetDateTime.now().minusDays(1));
        }
        return user;
    }
}
```

- [ ] **Step 2: Run service tests to verify RED**

Run:

```bash
cd backend && ./mvnw -Dtest=EmailVerificationServiceTest test
```

Expected: FAIL because `EmailVerificationService`, `EmailVerificationTokenEntity`, `EmailVerificationTokenRepository`, `EmailVerificationEmailSender`, and `EmailVerificationProperties` do not exist.

---

### Task 3: Backend Verification Service Implementation

**Files:**
- Modify: `backend/src/main/resources/application.properties`
- Modify: `backend/src/main/java/com/quacktrack/entity/UserEntity.java`
- Create: `backend/src/main/java/com/quacktrack/config/EmailVerificationProperties.java`
- Create: `backend/src/main/java/com/quacktrack/entity/EmailVerificationTokenEntity.java`
- Create: `backend/src/main/java/com/quacktrack/repository/EmailVerificationTokenRepository.java`
- Create: `backend/src/main/java/com/quacktrack/service/EmailVerificationEmailSender.java`
- Create: `backend/src/main/java/com/quacktrack/service/ResendEmailVerificationEmailSender.java`
- Create: `backend/src/main/java/com/quacktrack/service/EmailVerificationService.java`

- [ ] **Step 1: Add configuration properties**

Append to `backend/src/main/resources/application.properties`:

```properties
app.email-verification.frontend-base-url=${APP_EMAIL_VERIFICATION_FRONTEND_BASE_URL:http://localhost:5173}
app.email-verification.backend-base-url=${APP_EMAIL_VERIFICATION_BACKEND_BASE_URL:http://localhost:8080}
app.email-verification.token-minutes=${APP_EMAIL_VERIFICATION_TOKEN_MINUTES:60}
```

Create `backend/src/main/java/com/quacktrack/config/EmailVerificationProperties.java`:

```java
package com.quacktrack.config;

import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties(prefix = "app.email-verification")
public record EmailVerificationProperties(
        String frontendBaseUrl,
        String backendBaseUrl,
        int tokenMinutes
) {
}
```

- [ ] **Step 2: Add user verification fields**

In `UserEntity`, add:

```java
@Column(name = "email_verified_at")
private OffsetDateTime emailVerifiedAt;

public OffsetDateTime getEmailVerifiedAt() {
    return emailVerifiedAt;
}

public boolean isEmailVerified() {
    return emailVerifiedAt != null;
}

public void markEmailVerified(OffsetDateTime emailVerifiedAt) {
    this.emailVerifiedAt = emailVerifiedAt;
}
```

- [ ] **Step 3: Add token entity and repository**

Create `backend/src/main/java/com/quacktrack/entity/EmailVerificationTokenEntity.java`:

```java
package com.quacktrack.entity;

import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.FetchType;
import jakarta.persistence.GeneratedValue;
import jakarta.persistence.Id;
import jakarta.persistence.JoinColumn;
import jakarta.persistence.ManyToOne;
import jakarta.persistence.PrePersist;
import jakarta.persistence.Table;
import java.time.OffsetDateTime;
import java.util.UUID;
import org.hibernate.annotations.UuidGenerator;

@Entity
@Table(name = "email_verification_tokens", schema = "private")
public class EmailVerificationTokenEntity {

    @Id
    @GeneratedValue
    @UuidGenerator
    private UUID id;

    @ManyToOne(fetch = FetchType.LAZY, optional = false)
    @JoinColumn(name = "user_id", nullable = false)
    private UserEntity user;

    @Column(name = "token_hash", nullable = false)
    private String tokenHash;

    @Column(name = "expires_at", nullable = false)
    private OffsetDateTime expiresAt;

    @Column(name = "used_at")
    private OffsetDateTime usedAt;

    @Column(name = "created_at", nullable = false)
    private OffsetDateTime createdAt;

    protected EmailVerificationTokenEntity() {
    }

    public EmailVerificationTokenEntity(UserEntity user, String tokenHash, OffsetDateTime expiresAt) {
        this.user = user;
        this.tokenHash = tokenHash;
        this.expiresAt = expiresAt;
    }

    @PrePersist
    void onCreate() {
        createdAt = OffsetDateTime.now();
    }

    public UserEntity getUser() {
        return user;
    }

    public String getTokenHash() {
        return tokenHash;
    }

    public OffsetDateTime getExpiresAt() {
        return expiresAt;
    }

    public OffsetDateTime getUsedAt() {
        return usedAt;
    }

    public void markUsed(OffsetDateTime usedAt) {
        this.usedAt = usedAt;
    }

    public boolean isUsableAt(OffsetDateTime now) {
        return usedAt == null && expiresAt.isAfter(now);
    }
}
```

Create `backend/src/main/java/com/quacktrack/repository/EmailVerificationTokenRepository.java`:

```java
package com.quacktrack.repository;

import com.quacktrack.entity.EmailVerificationTokenEntity;
import java.time.OffsetDateTime;
import java.util.Optional;
import java.util.UUID;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

public interface EmailVerificationTokenRepository extends JpaRepository<EmailVerificationTokenEntity, UUID> {

    Optional<EmailVerificationTokenEntity> findByTokenHash(String tokenHash);

    @Modifying(clearAutomatically = true, flushAutomatically = true)
    @Query("""
            update EmailVerificationTokenEntity token
            set token.usedAt = :usedAt
            where token.user.id = :userId
              and token.usedAt is null
            """)
    int markUnusedTokensUsedForUser(@Param("userId") UUID userId, @Param("usedAt") OffsetDateTime usedAt);
}
```

- [ ] **Step 4: Add email sender**

Create `backend/src/main/java/com/quacktrack/service/EmailVerificationEmailSender.java`:

```java
package com.quacktrack.service;

public interface EmailVerificationEmailSender {

    void sendVerificationEmail(String to, String verificationUrl);
}
```

Create `backend/src/main/java/com/quacktrack/service/ResendEmailVerificationEmailSender.java`:

```java
package com.quacktrack.service;

import com.quacktrack.config.ResendProperties;
import com.resend.Resend;
import com.resend.core.exception.ResendException;
import com.resend.services.emails.model.CreateEmailOptions;
import org.springframework.stereotype.Service;

@Service
public class ResendEmailVerificationEmailSender implements EmailVerificationEmailSender {

    private final ResendProperties resendProperties;

    public ResendEmailVerificationEmailSender(ResendProperties resendProperties) {
        this.resendProperties = resendProperties;
    }

    @Override
    public void sendVerificationEmail(String to, String verificationUrl) {
        if (isBlank(resendProperties.apiKey()) || isBlank(resendProperties.fromEmail())) {
            throw new IllegalStateException("Resend email verification is not configured");
        }

        Resend resend = new Resend(resendProperties.apiKey());
        CreateEmailOptions params = CreateEmailOptions.builder()
                .from(resendProperties.fromEmail())
                .to(to)
                .subject("Verify your QuackTrack email")
                .html(htmlBody(verificationUrl))
                .text(textBody(verificationUrl))
                .build();

        try {
            resend.emails().send(params);
        } catch (ResendException exception) {
            throw new IllegalStateException("Could not send verification email", exception);
        }
    }

    private String htmlBody(String verificationUrl) {
        return """
                <p>Welcome to QuackTrack.</p>
                <p><a href="%s">Verify your email address</a></p>
                <p>If you did not create this account, you can ignore this email.</p>
                """.formatted(verificationUrl);
    }

    private String textBody(String verificationUrl) {
        return """
                Welcome to QuackTrack.

                Verify your email address:
                %s

                If you did not create this account, you can ignore this email.
                """.formatted(verificationUrl);
    }

    private boolean isBlank(String value) {
        return value == null || value.isBlank();
    }
}
```

- [ ] **Step 5: Add verification service**

Create `backend/src/main/java/com/quacktrack/service/EmailVerificationService.java` with these public methods and private helpers:

```java
package com.quacktrack.service;

import com.quacktrack.config.EmailVerificationProperties;
import com.quacktrack.entity.EmailVerificationTokenEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.repository.EmailVerificationTokenRepository;
import com.quacktrack.repository.UserRepository;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.security.SecureRandom;
import java.time.OffsetDateTime;
import java.util.Base64;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
public class EmailVerificationService {

    private final UserRepository userRepository;
    private final EmailVerificationTokenRepository tokenRepository;
    private final EmailVerificationProperties properties;
    private final EmailVerificationEmailSender emailSender;
    private final SecureRandom secureRandom = new SecureRandom();

    public EmailVerificationService(
            UserRepository userRepository,
            EmailVerificationTokenRepository tokenRepository,
            EmailVerificationProperties properties,
            EmailVerificationEmailSender emailSender
    ) {
        this.userRepository = userRepository;
        this.tokenRepository = tokenRepository;
        this.properties = properties;
        this.emailSender = emailSender;
    }

    @Transactional
    public void resendVerificationEmail(UUID userId) {
        UserEntity user = userRepository.findById(userId)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found"));
        if (user.isEmailVerified()) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Email is already verified");
        }
        sendVerificationEmail(user);
    }

    @Transactional
    public void sendVerificationEmail(UserEntity user) {
        if (user.isEmailVerified()) {
            return;
        }
        String rawToken = generateToken();
        EmailVerificationTokenEntity token = new EmailVerificationTokenEntity(
                user,
                hashToken(rawToken),
                OffsetDateTime.now().plusMinutes(properties.tokenMinutes())
        );
        tokenRepository.save(token);
        emailSender.sendVerificationEmail(user.getEmail(), buildVerificationUrl(rawToken));
    }

    @Transactional
    public void verifyEmail(String rawToken) {
        OffsetDateTime now = OffsetDateTime.now();
        EmailVerificationTokenEntity token = tokenRepository.findByTokenHash(hashToken(rawToken.trim()))
                .orElseThrow(this::invalidToken);
        UserEntity user = token.getUser();
        if (user.isEmailVerified()) {
            return;
        }
        if (!token.isUsableAt(now)) {
            throw invalidToken();
        }
        user.markEmailVerified(now);
        token.markUsed(now);
        userRepository.save(user);
        tokenRepository.save(token);
        tokenRepository.markUnusedTokensUsedForUser(user.getId(), now);
    }

    private ResponseStatusException invalidToken() {
        return new ResponseStatusException(HttpStatus.BAD_REQUEST, "Email verification link is invalid or expired");
    }

    private String buildVerificationUrl(String rawToken) {
        String baseUrl = properties.backendBaseUrl().replaceAll("/+$", "");
        return baseUrl + "/api/auth/verify-email?token=" + URLEncoder.encode(rawToken, StandardCharsets.UTF_8);
    }

    private String generateToken() {
        byte[] bytes = new byte[32];
        secureRandom.nextBytes(bytes);
        return Base64.getUrlEncoder().withoutPadding().encodeToString(bytes);
    }

    private String hashToken(String rawToken) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            byte[] hashed = digest.digest(rawToken.getBytes(StandardCharsets.UTF_8));
            return Base64.getUrlEncoder().withoutPadding().encodeToString(hashed);
        } catch (NoSuchAlgorithmException exception) {
            throw new IllegalStateException("SHA-256 should always be available", exception);
        }
    }
}
```

- [ ] **Step 6: Run service tests to verify GREEN**

Run:

```bash
cd backend && ./mvnw -Dtest=EmailVerificationServiceTest test
```

Expected: PASS.

- [ ] **Step 7: Commit service implementation**

```bash
git add backend/src/main/resources/application.properties \
  backend/src/main/java/com/quacktrack/config/EmailVerificationProperties.java \
  backend/src/main/java/com/quacktrack/entity/UserEntity.java \
  backend/src/main/java/com/quacktrack/entity/EmailVerificationTokenEntity.java \
  backend/src/main/java/com/quacktrack/repository/EmailVerificationTokenRepository.java \
  backend/src/main/java/com/quacktrack/service/EmailVerificationEmailSender.java \
  backend/src/main/java/com/quacktrack/service/ResendEmailVerificationEmailSender.java \
  backend/src/main/java/com/quacktrack/service/EmailVerificationService.java \
  backend/src/test/java/com/quacktrack/service/EmailVerificationServiceTest.java
git commit -m "feat: add email verification service"
```

---

### Task 4: Backend Auth Wiring and Endpoints

**Files:**
- Modify: `backend/src/test/java/com/quacktrack/service/AuthServiceTest.java`
- Modify: `backend/src/test/java/com/quacktrack/controller/AuthControllerTest.java`
- Modify: `backend/src/test/java/com/quacktrack/controller/AuthSecurityIntegrationTest.java`
- Modify: `backend/src/main/java/com/quacktrack/service/AuthService.java`
- Modify: `backend/src/main/java/com/quacktrack/controller/AuthController.java`
- Modify: `backend/src/main/java/com/quacktrack/config/SecurityConfig.java`
- Modify: `backend/src/main/java/com/quacktrack/dto/response/AuthUserResponse.java`
- Modify: `backend/src/main/java/com/quacktrack/security/SessionPrincipal.java`
- Modify: `backend/src/main/java/com/quacktrack/service/SessionService.java`

- [ ] **Step 1: Write failing AuthService test for signup email**

Update `registerCreatesUserAndReturnsProfile` in `AuthServiceTest` to construct `AuthService` with `EmailVerificationService emailVerificationService = mock(EmailVerificationService.class)` and assert:

```java
verify(emailVerificationService).sendVerificationEmail(response);
assertEquals(false, authService.toResponse(response).emailVerified());
```

Expected constructor shape in the test:

```java
AuthService authService = new AuthService(
        userRepository,
        credentialRepository,
        new BCryptPasswordEncoder(),
        new AuthProperties("qt_session", "", false, "Lax", 14, "pepper"),
        mock(ProfileMediaService.class),
        emailVerificationService
);
```

- [ ] **Step 2: Write failing controller tests for resend and verify redirect**

Add to `AuthControllerTest`:

```java
@Test
void resendVerificationEmailUsesAuthenticatedUser() throws Exception {
    AuthService authService = mock(AuthService.class);
    SessionService sessionService = mock(SessionService.class);
    PasswordResetService passwordResetService = mock(PasswordResetService.class);
    EmailVerificationService emailVerificationService = mock(EmailVerificationService.class);
    UUID userId = UUID.fromString("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb");
    UsernamePasswordAuthenticationToken authentication = new UsernamePasswordAuthenticationToken(
            new SessionPrincipal(userId, "duck@example.com", "Duck Fan", "", null, null, "user", false),
            null
    );

    MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new AuthController(
                    authService,
                    sessionService,
                    passwordResetService,
                    emailVerificationService,
                    new EmailVerificationProperties("http://localhost:5173", "http://localhost:8080", 60)
            ))
            .setControllerAdvice(new GlobalExceptionHandler())
            .build();

    mockMvc.perform(post("/api/auth/resend-verification-email").principal(authentication))
            .andExpect(status().isNoContent());

    verify(emailVerificationService).resendVerificationEmail(userId);
}

@Test
void verifyEmailRedirectsToSuccessStatus() throws Exception {
    AuthService authService = mock(AuthService.class);
    SessionService sessionService = mock(SessionService.class);
    PasswordResetService passwordResetService = mock(PasswordResetService.class);
    EmailVerificationService emailVerificationService = mock(EmailVerificationService.class);

    MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new AuthController(
                    authService,
                    sessionService,
                    passwordResetService,
                    emailVerificationService,
                    new EmailVerificationProperties("http://localhost:5173", "http://localhost:8080", 60)
            ))
            .setControllerAdvice(new GlobalExceptionHandler())
            .build();

    mockMvc.perform(get("/api/auth/verify-email?token=raw-token"))
            .andExpect(status().is3xxRedirection())
            .andExpect(header().string("Location", "http://localhost:5173/?emailVerification=success"));

    verify(emailVerificationService).verifyEmail("raw-token");
}
```

- [ ] **Step 3: Write failing security tests**

In `AuthSecurityIntegrationTest`, add `@MockitoBean private EmailVerificationService emailVerificationService;` and:

```java
@Test
void verifyEmailIsPublicThroughSecurityFilterChain() throws Exception {
    mockMvc.perform(get("/api/auth/verify-email?token=raw-token"))
            .andExpect(status().is3xxRedirection());

    verify(emailVerificationService).verifyEmail("raw-token");
}

@Test
void resendVerificationEmailRequiresAuthenticationThroughSecurityFilterChain() throws Exception {
    mockMvc.perform(post("/api/auth/resend-verification-email"))
            .andExpect(status().isUnauthorized());
}
```

- [ ] **Step 4: Run backend auth tests to verify RED**

Run:

```bash
cd backend && ./mvnw -Dtest=AuthServiceTest,AuthControllerTest,AuthSecurityIntegrationTest test
```

Expected: FAIL because constructors, DTO properties, endpoints, and security matchers are not wired yet.

- [ ] **Step 5: Implement auth response and session verification state**

Update `AuthUserResponse` to:

```java
public record AuthUserResponse(
        UUID id,
        String email,
        String username,
        String role,
        String bio,
        String avatarUrl,
        String bannerUrl,
        boolean emailVerified
) {
    public AuthUserResponse {
        role = role == null || role.isBlank() ? "user" : role;
    }

    public AuthUserResponse(UUID id, String email, String username, String bio, String avatarUrl, String bannerUrl) {
        this(id, email, username, "user", bio, avatarUrl, bannerUrl, false);
    }
}
```

Update `SessionPrincipal` to include `boolean emailVerified`, defaulting to `false` in the compatibility constructor.

Update `SessionService.findPrincipal` to pass `user.isEmailVerified()`.

- [ ] **Step 6: Wire AuthService**

Add `EmailVerificationService emailVerificationService` to the constructor and field. In `register`, after saving credentials, call:

```java
try {
    emailVerificationService.sendVerificationEmail(user);
} catch (RuntimeException exception) {
    org.slf4j.LoggerFactory.getLogger(AuthService.class)
            .warn("Could not send verification email for user {}", user.getId(), exception);
}
```

Update `toResponse` to pass `user.isEmailVerified()`.

- [ ] **Step 7: Wire AuthController endpoints**

Inject `EmailVerificationService` and `EmailVerificationProperties`.

Add:

```java
@PostMapping("/resend-verification-email")
@ResponseStatus(HttpStatus.NO_CONTENT)
public void resendVerificationEmail(Authentication authentication) {
    if (authentication == null || !(authentication.getPrincipal() instanceof SessionPrincipal principal)) {
        throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Authentication required");
    }
    emailVerificationService.resendVerificationEmail(principal.userId());
}

@GetMapping("/verify-email")
public ResponseEntity<Void> verifyEmail(@RequestParam("token") String token) {
    String status = "success";
    try {
        emailVerificationService.verifyEmail(token);
    } catch (ResponseStatusException exception) {
        status = "failed";
    }
    String redirect = emailVerificationProperties.frontendBaseUrl().replaceAll("/+$", "")
            + "/?emailVerification=" + status;
    return ResponseEntity.status(HttpStatus.FOUND).header(HttpHeaders.LOCATION, redirect).build();
}
```

Update `me` and `issueSession` responses to include `emailVerified`.

- [ ] **Step 8: Update SecurityConfig**

Permit:

```java
"/api/auth/verify-email"
```

Require auth for:

```java
"/api/auth/resend-verification-email"
```

Keep `/api/auth/me` and `/api/auth/logout` authenticated.

- [ ] **Step 9: Run backend auth tests to verify GREEN**

Run:

```bash
cd backend && ./mvnw -Dtest=AuthServiceTest,AuthControllerTest,AuthSecurityIntegrationTest test
```

Expected: PASS.

- [ ] **Step 10: Commit auth wiring**

```bash
git add backend/src/test/java/com/quacktrack/service/AuthServiceTest.java \
  backend/src/test/java/com/quacktrack/controller/AuthControllerTest.java \
  backend/src/test/java/com/quacktrack/controller/AuthSecurityIntegrationTest.java \
  backend/src/main/java/com/quacktrack/service/AuthService.java \
  backend/src/main/java/com/quacktrack/controller/AuthController.java \
  backend/src/main/java/com/quacktrack/config/SecurityConfig.java \
  backend/src/main/java/com/quacktrack/dto/response/AuthUserResponse.java \
  backend/src/main/java/com/quacktrack/security/SessionPrincipal.java \
  backend/src/main/java/com/quacktrack/service/SessionService.java
git commit -m "feat: wire email verification auth endpoints"
```

---

### Task 5: Backend Profile Verification Response

**Files:**
- Modify: `backend/src/test/java/com/quacktrack/service/UserProfileServiceTest.java`
- Modify: `backend/src/main/java/com/quacktrack/dto/response/UserProfileResponse.java`
- Modify: `backend/src/main/java/com/quacktrack/service/UserProfileService.java`

- [ ] **Step 1: Write failing profile service test**

Add to `UserProfileServiceTest`:

```java
@Test
void getProfileReturnsEmailVerificationState() {
    UserRepository userRepository = mock(UserRepository.class);
    FollowRepository followRepository = mock(FollowRepository.class);
    ProfileStatsRepository statsRepository = mock(ProfileStatsRepository.class);
    UserProfileService service = new UserProfileService(userRepository, followRepository, statsRepository);

    UserEntity user = user("duck-1", "duck@example.com", "Duck Fan", null);
    user.markEmailVerified(java.time.OffsetDateTime.now().minusDays(1));
    when(userRepository.findByUsernameIgnoreCase("Duck Fan")).thenReturn(Optional.of(user));
    when(statsRepository.statsFor(user.getId())).thenReturn(ProfileStatsResponse.empty());

    var response = service.getProfile("Duck Fan", null);

    assertTrue(response.emailVerified());
}
```

- [ ] **Step 2: Run profile test to verify RED**

Run:

```bash
cd backend && ./mvnw -Dtest=UserProfileServiceTest test
```

Expected: FAIL because `UserProfileResponse.emailVerified()` does not exist.

- [ ] **Step 3: Implement profile response**

Add `boolean emailVerified` to `UserProfileResponse` after `bannerUrl`.

Update `UserProfileService.toResponse` to pass `user.isEmailVerified()` after `user.getBannerUrl()`.

- [ ] **Step 4: Run profile test to verify GREEN**

Run:

```bash
cd backend && ./mvnw -Dtest=UserProfileServiceTest test
```

Expected: PASS.

- [ ] **Step 5: Commit profile response**

```bash
git add backend/src/test/java/com/quacktrack/service/UserProfileServiceTest.java \
  backend/src/main/java/com/quacktrack/dto/response/UserProfileResponse.java \
  backend/src/main/java/com/quacktrack/service/UserProfileService.java
git commit -m "feat: expose profile verification state"
```

---

### Task 6: Frontend Persistent Verification Notification

**Files:**
- Modify: `frontend/src/auth/types.ts`
- Modify: `frontend/src/auth/api.ts`
- Modify: `frontend/src/auth/queryHooks.ts`
- Create: `frontend/src/notifications/emailVerification.ts`
- Create: `frontend/src/notifications/VerificationEmailDialog.tsx`
- Modify: `frontend/src/notifications/api.ts`
- Modify: `frontend/src/notifications/utils.ts`
- Modify: `frontend/src/components/Navbar.tsx`
- Modify: `frontend/src/pages/NotificationsPage.tsx`
- Modify: `frontend/src/components/Navbar.test.tsx`
- Create: `frontend/src/pages/NotificationsPage.test.tsx`
- Modify: `frontend/src/index.css`

- [ ] **Step 1: Write failing navbar notification test**

Add to `Navbar.test.tsx`:

```tsx
test('shows verification notification for unverified users and resends after confirmation', async () => {
  const user = userEvent.setup();
  fetchMock.mockImplementation(async (input, init) => {
    const url = new URL(requestUrl(input), 'http://localhost');
    if (url.pathname === '/api/auth/me') {
      return jsonResponse({
        id: 'user-1',
        email: 'duck@example.com',
        username: 'duckfan',
        bio: '',
        role: 'user',
        avatarUrl: null,
        bannerUrl: null,
        emailVerified: false,
      });
    }
    if (url.pathname === '/api/notifications') {
      return jsonResponse({ content: [], page: 0, size: 5, totalElements: 0, totalPages: 0, last: true, unreadCount: 0 });
    }
    if (url.pathname === '/api/auth/resend-verification-email' && init?.method === 'POST') {
      return new Response(null, { status: 204 });
    }
    throw new Error(`Unhandled request: ${url.pathname}${url.search}`);
  });

  renderNavbar();

  await user.click(await screen.findByRole('button', { name: 'Notifications' }));
  expect(await screen.findByText('Please verify your email address')).toBeInTheDocument();
  expect(screen.getByText('1')).toBeInTheDocument();

  await user.click(screen.getByText('Please verify your email address'));
  expect(await screen.findByRole('dialog', { name: 'Send verification email' })).toBeInTheDocument();
  await user.click(screen.getByRole('button', { name: 'Okay' }));

  expect(fetchMock).toHaveBeenCalledWith(
    expect.stringContaining('/api/auth/resend-verification-email'),
    expect.objectContaining({ method: 'POST' }),
  );
});
```

Add helper if missing:

```tsx
function requestUrl(input: Parameters<typeof fetch>[0]) {
  return typeof input === 'string'
    ? input
    : input instanceof URL
      ? input.toString()
      : input.url;
}
```

- [ ] **Step 2: Write failing notifications page test**

Create `frontend/src/pages/NotificationsPage.test.tsx`:

```tsx
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { NotificationsPage } from './NotificationsPage';

const fetchMock = vi.fn<typeof fetch>();

describe('NotificationsPage email verification notice', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    fetchMock.mockReset();
  });

  test('keeps the verification notice above social notifications until verified', async () => {
    const user = userEvent.setup();
    fetchMock.mockImplementation(async (input, init) => {
      const url = new URL(requestUrl(input), 'http://localhost');
      if (url.pathname === '/api/auth/me') {
        return jsonResponse({
          id: 'user-1',
          email: 'duck@example.com',
          username: 'duckfan',
          bio: '',
          role: 'user',
          avatarUrl: null,
          bannerUrl: null,
          emailVerified: false,
        });
      }
      if (url.pathname === '/api/notifications') {
        return jsonResponse({
          content: [{
            id: 'notification-1',
            notificationType: 'post_liked',
            actor: { id: 'user-2', username: 'rev2', avatarUrl: null, role: 'user' },
            postId: 'post-1',
            commentId: null,
            preview: null,
            readAt: null,
            createdAt: '2026-04-25T08:00:00Z',
          }],
          page: 0,
          size: 50,
          totalElements: 1,
          totalPages: 1,
          last: true,
          unreadCount: 1,
        });
      }
      if (url.pathname === '/api/auth/resend-verification-email' && init?.method === 'POST') {
        return new Response(null, { status: 204 });
      }
      throw new Error(`Unhandled request: ${url.pathname}${url.search}`);
    });

    renderNotificationsPage();

    const verifyNotice = await screen.findByText('Please verify your email address');
    const socialNotice = await screen.findByText('rev2 liked your post');
    expect(verifyNotice.compareDocumentPosition(socialNotice)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);

    await user.click(verifyNotice);
    await user.click(await screen.findByRole('button', { name: 'Okay' }));

    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('/api/auth/resend-verification-email'),
      expect.objectContaining({ method: 'POST' }),
    );
  });
});

function renderNotificationsPage() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <NotificationsPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function requestUrl(input: Parameters<typeof fetch>[0]) {
  return typeof input === 'string'
    ? input
    : input instanceof URL
      ? input.toString()
      : input.url;
}

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}
```

- [ ] **Step 3: Run frontend notification tests to verify RED**

Run:

```bash
cd frontend && npm test -- src/components/Navbar.test.tsx src/pages/NotificationsPage.test.tsx
```

Expected: FAIL because the frontend does not yet expose resend, synthetic verification notification, or dialog behavior.

- [ ] **Step 4: Implement auth API and hook**

In `AuthUser`, add:

```ts
emailVerified: boolean;
```

In `auth/api.ts`, add:

```ts
export function resendVerificationEmail(): Promise<void> {
  return apiPost<void>('/api/auth/resend-verification-email', {});
}
```

In `auth/queryHooks.ts`, add:

```ts
export function useResendVerificationEmail() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => resendVerificationEmail(),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ME_KEY });
      qc.invalidateQueries({ queryKey: ['notifications'] });
    },
  });
}
```

- [ ] **Step 5: Add display notification helpers**

Create `frontend/src/notifications/emailVerification.ts`:

```ts
import type { AuthUser } from '../auth/types';
import type { NotificationItem } from './api';

export const EMAIL_VERIFICATION_NOTIFICATION_ID = 'email-verification';

export interface EmailVerificationNotification {
  id: typeof EMAIL_VERIFICATION_NOTIFICATION_ID;
  notificationType: 'email_verification';
  readAt: null;
  createdAt: string;
  preview: string | null;
  userEmail: string;
}

export type DisplayNotificationItem = NotificationItem | EmailVerificationNotification;

export function verificationNotificationFor(user: AuthUser | null | undefined): EmailVerificationNotification | null {
  if (!user || user.emailVerified) return null;
  return {
    id: EMAIL_VERIFICATION_NOTIFICATION_ID,
    notificationType: 'email_verification',
    readAt: null,
    createdAt: new Date().toISOString(),
    preview: 'Send a new verification link to your email.',
    userEmail: user.email,
  };
}

export function isEmailVerificationNotification(item: DisplayNotificationItem): item is EmailVerificationNotification {
  return item.notificationType === 'email_verification';
}
```

Update `notifications/utils.ts` so `notificationLabel()` accepts `DisplayNotificationItem` and returns `Please verify your email address` for `email_verification`.

- [ ] **Step 6: Add confirmation dialog**

Create `frontend/src/notifications/VerificationEmailDialog.tsx`:

```tsx
import { useResendVerificationEmail } from '../auth/queryHooks';

export function VerificationEmailDialog({
  email,
  onClose,
}: {
  email: string;
  onClose: () => void;
}) {
  const resend = useResendVerificationEmail();

  return (
    <div className="dialog-backdrop" role="presentation">
      <div className="verification-dialog" role="dialog" aria-modal="true" aria-label="Send verification email">
        <h2>Send verification email</h2>
        <p>A verification email will be sent to {email}.</p>
        {resend.isSuccess && <div role="status">Verification email sent.</div>}
        {resend.isError && <div role="alert">{resend.error.message}</div>}
        <div className="dialog-actions">
          <button className="btn btn-ghost" type="button" onClick={onClose}>
            Cancel
          </button>
          <button
            className="btn btn-primary"
            type="button"
            disabled={resend.isPending}
            onClick={() => resend.mutate()}
          >
            {resend.isPending ? 'Sending...' : 'Okay'}
          </button>
        </div>
      </div>
    </div>
  );
}
```

- [ ] **Step 7: Update Navbar and NotificationsPage**

In both files:

```ts
const verificationNotice = verificationNotificationFor(meQuery.data);
const displayItems = verificationNotice ? [verificationNotice, ...items] : items;
const unreadCount = (notifications.data?.unreadCount ?? 0) + (verificationNotice ? 1 : 0);
```

When opening an item:

```ts
if (isEmailVerificationNotification(item)) {
  setVerificationDialogEmail(item.userEmail);
  return;
}
```

Render:

```tsx
{verificationDialogEmail && (
  <VerificationEmailDialog
    email={verificationDialogEmail}
    onClose={() => setVerificationDialogEmail(null)}
  />
)}
```

Do not call `markNotificationRead` for the verification item.

- [ ] **Step 8: Add responsive dialog CSS**

Append to `frontend/src/index.css`:

```css
.dialog-backdrop {
  position: fixed;
  inset: 0;
  z-index: 500;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
  background: rgba(0, 0, 0, 0.5);
}

.verification-dialog {
  width: min(420px, 100%);
  background: var(--bg-elev);
  border: 1px solid var(--border);
  border-radius: 8px;
  box-shadow: var(--shadow);
  padding: 18px;
}

.verification-dialog h2 {
  margin: 0 0 8px;
  font-size: 18px;
  letter-spacing: 0;
}

.verification-dialog p {
  margin: 0 0 16px;
  color: var(--text-dim);
  font-size: 13px;
  line-height: 1.45;
  overflow-wrap: anywhere;
}
```

- [ ] **Step 9: Run frontend notification tests to verify GREEN**

Run:

```bash
cd frontend && npm test -- src/components/Navbar.test.tsx src/pages/NotificationsPage.test.tsx
```

Expected: PASS.

- [ ] **Step 10: Commit frontend notification work**

```bash
git add frontend/src/auth/types.ts frontend/src/auth/api.ts frontend/src/auth/queryHooks.ts \
  frontend/src/notifications/emailVerification.ts frontend/src/notifications/VerificationEmailDialog.tsx \
  frontend/src/notifications/api.ts frontend/src/notifications/utils.ts \
  frontend/src/components/Navbar.tsx frontend/src/pages/NotificationsPage.tsx \
  frontend/src/components/Navbar.test.tsx frontend/src/pages/NotificationsPage.test.tsx \
  frontend/src/index.css
git commit -m "feat: add verification notification resend flow"
```

---

### Task 7: Frontend Profile Verified Badge

**Files:**
- Modify: `frontend/src/users/api.ts`
- Create: `frontend/src/components/VerifiedBadge.tsx`
- Modify: `frontend/src/pages/ProfilePage.tsx`
- Modify: `frontend/src/pages/ProfilePage.test.tsx`
- Modify: `frontend/src/index.css`

- [ ] **Step 1: Write failing profile badge test**

In `ProfilePage.test.tsx`, update `mockProfileApi` options to accept `emailVerified?: boolean`, include `emailVerified` in `/api/auth/me` and `/api/users/duckfan`, then add:

```tsx
test('shows verified badge beside the profile name for verified accounts', async () => {
  mockProfileApi({ emailVerified: true });

  renderProfilePage();

  const heading = await screen.findByRole('heading', { name: 'duckfan' });
  const titleRow = heading.closest('.profile-title-row');

  expect(titleRow).not.toBeNull();
  expect(within(titleRow as HTMLElement).getByLabelText('Verified account')).toHaveTextContent('Verified');
});
```

Add CSS assertion:

```tsx
test('keeps the verified badge compact in wrapping profile title rows', () => {
  const indexCss = readFileSync('src/index.css', 'utf8');
  expect(indexCss).toMatch(/\.verified-badge\s*\{[\s\S]*white-space:\s*nowrap;/);
  expect(indexCss).toMatch(/\.profile-title-row\s*\{[\s\S]*flex-wrap:\s*wrap;/);
});
```

- [ ] **Step 2: Run profile test to verify RED**

Run:

```bash
cd frontend && npm test -- src/pages/ProfilePage.test.tsx
```

Expected: FAIL because `emailVerified` is not typed or rendered.

- [ ] **Step 3: Implement verified badge**

Add `emailVerified: boolean` to `UserProfile` in `frontend/src/users/api.ts`.

Create `frontend/src/components/VerifiedBadge.tsx`:

```tsx
export function VerifiedBadge() {
  return (
    <span className="verified-badge" aria-label="Verified account">
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" aria-hidden="true">
        <path d="M20 6 9 17l-5-5" />
      </svg>
      <span>Verified</span>
    </span>
  );
}
```

In `ProfilePage.tsx`, import `VerifiedBadge` and render:

```tsx
{user?.emailVerified && <VerifiedBadge />}
```

inside `.profile-title-row` after `UserRoleTag`.

Append CSS:

```css
.verified-badge {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-height: 22px;
  padding: 0 8px;
  border-radius: 999px;
  border: 1px solid color-mix(in srgb, var(--accent) 45%, transparent);
  color: var(--accent);
  background: color-mix(in srgb, var(--accent) 10%, transparent);
  font-size: 11px;
  font-weight: 700;
  white-space: nowrap;
}
```

- [ ] **Step 4: Run profile test to verify GREEN**

Run:

```bash
cd frontend && npm test -- src/pages/ProfilePage.test.tsx
```

Expected: PASS.

- [ ] **Step 5: Commit badge work**

```bash
git add frontend/src/users/api.ts frontend/src/components/VerifiedBadge.tsx \
  frontend/src/pages/ProfilePage.tsx frontend/src/pages/ProfilePage.test.tsx frontend/src/index.css
git commit -m "feat: show verified profile badge"
```

---

### Task 8: Frontend Verification Redirect Status

**Files:**
- Modify: `frontend/src/__tests__/app-routes.test.tsx`
- Modify: `frontend/src/App.tsx`
- Modify: `frontend/src/index.css`

- [ ] **Step 1: Write failing route status tests**

Add to `frontend/src/__tests__/app-routes.test.tsx`:

```tsx
test('root route shows successful email verification status and refreshes auth user', async () => {
  mockApi({ authenticated: true });

  renderAt('/?emailVerification=success');

  expect(await screen.findByRole('status')).toHaveTextContent('Email verified.');
  expect(fetchMock.mock.calls.some(([input]) => requestPath(input) === '/api/auth/me')).toBe(true);
});

test('root route shows failed email verification status', async () => {
  mockApi({ authenticated: true });

  renderAt('/?emailVerification=failed');

  expect(await screen.findByRole('alert')).toHaveTextContent('Email verification link is invalid or expired.');
});
```

- [ ] **Step 2: Run route tests to verify RED**

Run:

```bash
cd frontend && npm test -- src/__tests__/app-routes.test.tsx
```

Expected: FAIL because `App` does not render verification status.

- [ ] **Step 3: Implement status banner**

In `App.tsx`, import `useQueryClient`, call it in `App`, derive:

```tsx
const emailVerificationStatus = new URLSearchParams(location.search).get('emailVerification');
```

Add effect:

```tsx
useEffect(() => {
  if (emailVerificationStatus === 'success') {
    queryClient.invalidateQueries({ queryKey: ['auth', 'me'] });
  }
}, [emailVerificationStatus, queryClient]);
```

Render above `<Routes>`:

```tsx
{emailVerificationStatus === 'success' && (
  <div className="email-verification-status" role="status">
    Email verified.
  </div>
)}
{emailVerificationStatus === 'failed' && (
  <div className="email-verification-status email-verification-status-error" role="alert">
    Email verification link is invalid or expired.
  </div>
)}
```

Append CSS:

```css
.email-verification-status {
  padding: 10px 16px;
  border-bottom: 1px solid color-mix(in srgb, var(--accent) 35%, transparent);
  background: color-mix(in srgb, var(--accent) 12%, var(--bg));
  color: var(--text);
  font-size: 13px;
  text-align: center;
}

.email-verification-status-error {
  border-bottom-color: rgba(255, 112, 112, 0.45);
  background: color-mix(in srgb, #ff7070 12%, var(--bg));
}
```

- [ ] **Step 4: Run route tests to verify GREEN**

Run:

```bash
cd frontend && npm test -- src/__tests__/app-routes.test.tsx
```

Expected: PASS.

- [ ] **Step 5: Commit route status work**

```bash
git add frontend/src/__tests__/app-routes.test.tsx frontend/src/App.tsx frontend/src/index.css
git commit -m "feat: show email verification redirect status"
```

---

### Task 9: Final Local and Remote Verification

**Files:**
- Verify all files changed by previous tasks.

- [ ] **Step 1: Run backend focused tests**

Run:

```bash
cd backend && ./mvnw -Dtest=EmailVerificationServiceTest,AuthServiceTest,AuthControllerTest,AuthSecurityIntegrationTest,UserProfileServiceTest test
```

Expected: PASS.

- [ ] **Step 2: Run frontend focused tests**

Run:

```bash
cd frontend && npm test -- src/components/Navbar.test.tsx src/pages/NotificationsPage.test.tsx src/pages/ProfilePage.test.tsx src/__tests__/app-routes.test.tsx
```

Expected: PASS.

- [ ] **Step 3: Run frontend build**

Run:

```bash
cd frontend && npm run build
```

Expected: PASS.

- [ ] **Step 4: Run local Supabase advisors again**

Use `mcp__supabase_local__.get_advisors` for `security` and `performance`.

Expected: no new issue that requires changing `20260505000000_email_verification.sql`.

- [ ] **Step 5: Apply remote migration only after local verification succeeds**

If the remote Supabase MCP is available in the active tool list, apply the exact SQL from `supabase/migrations/20260505000000_email_verification.sql` remotely with migration name `email_verification`.

If the remote Supabase MCP is not available, stop and report that local migration and code verification completed but remote migration could not be applied from this session because the remote MCP tool is not installed or visible.

- [ ] **Step 6: Run final status check**

Run:

```bash
git status --short
```

Expected: clean working tree after committed implementation, or only intentional uncommitted changes if the user asked not to commit.
