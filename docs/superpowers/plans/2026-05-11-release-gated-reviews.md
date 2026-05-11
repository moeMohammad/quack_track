# Release-Gated Reviews Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Prevent users from rating or reviewing unreleased movies, shows, and seasons.

**Architecture:** Backend services enforce release eligibility before review/rating writes. Frontend components consume existing catalog metadata plus a media release date field to disable write controls before submit.

**Tech Stack:** Spring Boot, JUnit/Mockito, React, TypeScript, Vitest, Testing Library.

---

### Task 1: Backend Review Gates

**Files:**
- Modify: `backend/src/test/java/com/quacktrack/service/ReviewServiceTest.java`
- Modify: `backend/src/main/java/com/quacktrack/service/ReviewService.java`

- [ ] Write tests that movie reviews before release, TV show reviews before premiere, and season reviews before first episode air date return `400`.
- [ ] Run `./mvnw -Dtest=ReviewServiceTest test` from `backend` and verify the new tests fail for missing enforcement.
- [ ] Add release eligibility helpers in `ReviewService` using `CatalogService`.
- [ ] Run `./mvnw -Dtest=ReviewServiceTest test` and verify the tests pass.

### Task 2: Backend Rating Gates

**Files:**
- Modify: `backend/src/test/java/com/quacktrack/service/LibraryServiceTest.java`
- Modify: `backend/src/main/java/com/quacktrack/service/LibraryService.java`

- [ ] Write tests that movie score, show score, and season score writes are blocked before release.
- [ ] Run `./mvnw -Dtest=LibraryServiceTest test` from `backend` and verify the new tests fail for missing enforcement.
- [ ] Add score-write release validation to `upsertLibraryItem` and `upsertSeasonEntry`.
- [ ] Run `./mvnw -Dtest=LibraryServiceTest test` and verify the tests pass.

### Task 3: Frontend Metadata and UI Gates

**Files:**
- Modify: `backend/src/main/java/com/quacktrack/dto/response/MediaDetailResponse.java`
- Modify: `backend/src/main/java/com/quacktrack/service/DefaultCatalogService.java`
- Modify: `frontend/src/types.ts`
- Modify: `frontend/src/pages/MediaPage.tsx`
- Modify: `frontend/src/reviews/ReviewSection.tsx`
- Modify: `frontend/src/reviews/ReviewSection.test.tsx`

- [ ] Add failing frontend tests that a disabled review reason suppresses the composer.
- [ ] Run `npm test -- ReviewSection.test.tsx` from `frontend` and verify the new test fails.
- [ ] Expose media `releaseDate`, type season `airDate`, compute release gates in `MediaPage`, and pass disabled reasons into `ReviewSection`.
- [ ] Run the targeted frontend test and verify it passes.

### Task 4: Verification

**Files:**
- All changed files.

- [ ] Run backend targeted tests: `cd backend && ./mvnw -Dtest=ReviewServiceTest,LibraryServiceTest test`.
- [ ] Run frontend targeted tests: `cd frontend && npm test -- ReviewSection.test.tsx airDates.test.ts`.
- [ ] Run frontend type/build check if targeted tests pass: `cd frontend && npm run build`.
