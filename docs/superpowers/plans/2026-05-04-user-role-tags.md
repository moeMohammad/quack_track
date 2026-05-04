# User Role Tags Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Surface existing user roles as beta tags on post cards and profile headers.

**Architecture:** Add read-only role exposure on backend user identity DTOs, then render the role through one shared frontend badge component. Normal users and unknown roles render no badge.

**Tech Stack:** Spring Boot, JPA, JdbcTemplate, React, TypeScript, Vitest, JUnit.

---

### Task 1: Backend Role Exposure

**Files:**
- Modify: `backend/src/main/java/com/quacktrack/entity/UserEntity.java`
- Modify: `backend/src/main/java/com/quacktrack/dto/response/ActorSummaryResponse.java`
- Modify: `backend/src/main/java/com/quacktrack/dto/response/AuthUserResponse.java`
- Modify: `backend/src/main/java/com/quacktrack/dto/response/UserProfileResponse.java`
- Modify: `backend/src/main/java/com/quacktrack/dto/response/UserSummaryResponse.java`
- Modify: `backend/src/main/java/com/quacktrack/security/SessionPrincipal.java`
- Modify: backend services that map visible users.
- Test: `backend/src/test/java/com/quacktrack/service/UserProfileServiceTest.java`
- Test: `backend/src/test/java/com/quacktrack/service/PostServiceTest.java`
- Test: `backend/src/test/java/com/quacktrack/service/FeedServiceTest.java`

- [ ] Write failing backend tests for profile role, created post actor role, and feed SQL role selection.
- [ ] Run the focused backend tests and confirm they fail because role data is missing.
- [ ] Add read-only role mapping and response DTO role fields.
- [ ] Update service mappings and SQL selects to pass real role data.
- [ ] Run the focused backend tests and confirm they pass.

### Task 2: Frontend Tags

**Files:**
- Create: `frontend/src/users/roles.ts`
- Create: `frontend/src/components/UserRoleTag.tsx`
- Modify: `frontend/src/feed/api.ts`
- Modify: `frontend/src/users/api.ts`
- Modify: `frontend/src/auth/types.ts`
- Modify: `frontend/src/types.ts`
- Modify: `frontend/src/components/ActivityCard.tsx`
- Modify: `frontend/src/pages/ProfilePage.tsx`
- Modify: `frontend/src/index.css`
- Test: `frontend/src/components/ActivityCard.test.tsx`
- Test: `frontend/src/pages/ProfilePage.test.tsx`

- [ ] Write failing frontend tests for privileged post/profile tags and hidden regular-user tags.
- [ ] Run the focused frontend tests and confirm they fail because tags are not rendered.
- [ ] Add shared role helpers and `UserRoleTag`.
- [ ] Render the tag in post bylines and profile headers.
- [ ] Add responsive CSS for compact, stable role tags.
- [ ] Run the focused frontend tests and confirm they pass.

### Task 3: Verification

- [ ] Run focused backend tests.
- [ ] Run focused frontend tests.
- [ ] Run `npm run build` in `frontend`.
- [ ] Check `git status --short` and summarize changed files.
