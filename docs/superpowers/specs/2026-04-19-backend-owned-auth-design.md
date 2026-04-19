# QuackTrack Backend-Owned Auth Design

## Summary

QuackTrack will not use Supabase Auth. Authentication and session management will be owned by the Spring Boot backend, while Supabase will remain the hosted Postgres database for application data. Cloudinary will handle media uploads. The frontend will talk to Spring Boot for all authenticated application behavior and will not use browser-side Supabase credentials.

This design replaces the current Supabase-Auth-coupled schema with an application-owned user model based on email/password authentication and HTTP-only cookie sessions.

## Goals

- Use Spring Boot as the single authentication and authorization boundary.
- Support email/password sign-up and sign-in for QuackTrack users.
- Store passwords safely as hashes, never in plain text.
- Use server-managed HTTP-only cookie sessions for browser authentication.
- Keep the existing QuackTrack social/media schema direction intact.
- Remove the dependency on `auth.users`, Supabase signup triggers, and `auth.uid()`-based RLS policies.
- Prepare for a future production deployment under a shared custom domain such as `app.quacktrack.com` and `api.quacktrack.com`.

## Non-Goals

- No mobile-specific token strategy.
- No Supabase Auth integration or third-party OAuth providers.
- No direct frontend access to Supabase tables.
- No Cloudinary upload implementation in this phase beyond environment/config preparation.
- No email verification, password reset, or multi-factor auth in v1 unless explicitly added later.

## Current-State Findings

- The current migration in [20260419_initial_social_schema.sql](<C:/Users/mepix/coding/quack_track/supabase/migrations/20260419_initial_social_schema.sql>) is tied to Supabase Auth through `public.profiles.id references auth.users (id)`.
- The current schema includes a `private.handle_new_user()` trigger that creates `public.profiles` rows from `auth.users`.
- The current RLS model depends on `auth.uid()`, which only works cleanly when database access is authenticated through Supabase-issued or Supabase-compatible JWTs.
- The Spring Boot backend already includes Spring Security, JPA, and PostgreSQL dependencies, but datasource/JPA autoconfiguration is currently disabled and all routes are effectively open.
- The live Supabase social schema is currently empty, so replacing the auth boundary is safe without a user-data migration.

## Recommended Architecture

### System Boundary

- `frontend` calls the Spring Boot backend for auth and app data.
- `backend` owns sign-up, login, logout, session validation, authorization, and DB access.
- `Supabase Postgres` stores QuackTrack relational data only.
- `Cloudinary` stores uploaded media assets when uploads are added.

The frontend should not connect directly to Supabase for auth, table reads, or writes.

### Deployment Assumption

The design assumes an eventual shared custom-domain deployment:

- `app.quacktrack.com` for the frontend
- `api.quacktrack.com` for the backend

This keeps HTTP-only cookie auth simple and robust. Temporary platform URLs can still be used during early deployment, but cookie settings must remain configurable because unrelated domains are more restrictive.

## Authentication Design

### User Identity Model

QuackTrack will own its user records in application tables instead of relying on `auth.users`.

#### `public.users`

The main user/profile table should contain:

- `id uuid primary key default gen_random_uuid()`
- `email text not null`
- `handle text not null`
- `display_name text not null`
- `bio text not null default ''`
- `avatar_url text`
- `banner_url text`
- `is_active boolean not null default true`
- `created_at timestamptz not null default now()`
- `updated_at timestamptz not null default now()`

Constraints and indexes:

- unique index on normalized lowercase email
- unique handle
- existing handle format check reused from the prior `profiles` design
- display name and bio length checks retained

Profile fields will live directly on `public.users`. A separate `public.profiles` table is not needed in v1.

#### `private.user_credentials`

Authentication secrets stay in a private schema:

- `user_id uuid primary key references public.users(id) on delete cascade`
- `password_hash text not null`
- `password_updated_at timestamptz not null default now()`
- `failed_login_attempts integer not null default 0`
- `locked_until timestamptz`
- `created_at timestamptz not null default now()`
- `updated_at timestamptz not null default now()`

Notes:

- Passwords are hashed with BCrypt or Argon2 from Spring Security. BCrypt is acceptable for v1 because Spring Security already supports it well.
- Plain passwords are never stored, logged, or returned.
- A backend-side pepper may be added through environment configuration for additional defense in depth.

#### `private.user_sessions`

Browser sessions are stored server-side:

- `id uuid primary key default gen_random_uuid()`
- `user_id uuid not null references public.users(id) on delete cascade`
- `token_hash text not null unique`
- `expires_at timestamptz not null`
- `last_seen_at timestamptz not null default now()`
- `revoked_at timestamptz`
- `created_at timestamptz not null default now()`
- `ip_address inet`
- `user_agent text`

Design notes:

- The cookie contains a random opaque session token, not a user ID and not a self-contained JWT.
- The database stores only a hash of that token.
- Logout revokes the matching session row.
- Session expiry and rotation are controlled by the backend.

### Cookie Strategy

Spring Boot will issue an HTTP-only session cookie with:

- `HttpOnly=true`
- `Secure=true` in production
- `Path=/`
- `SameSite=Lax` for the target shared-domain production setup

Cookie configuration must remain environment-driven so local development and temporary cross-site preview deployments can switch to stricter or more permissive settings when needed.

### Auth Endpoints

V1 backend endpoints should include:

- `POST /api/auth/register`
- `POST /api/auth/login`
- `POST /api/auth/logout`
- `GET /api/auth/me`

Expected behavior:

- register creates `public.users` + `private.user_credentials`, then creates a session and sets the cookie
- login verifies password hash, creates session, sets cookie
- logout revokes current session and clears cookie
- me resolves the current session cookie and returns the authenticated user profile payload

## Database Schema Changes

### Replace Auth-Coupled User References

All existing foreign keys that currently reference `public.profiles` must be updated to reference `public.users`.

Affected tables:

- `library_entries.user_id`
- `reviews.user_id`
- `posts.user_id`
- `follows.follower_id`
- `follows.followee_id`
- `activity_events.actor_id`
- `comments.author_id`
- `comments.reply_to_profile_id` should become `reply_to_user_id`
- `reactions.user_id`

### Remove Supabase Auth Dependencies

The following objects should be removed from the current design:

- `public.profiles`
- `private.handle_new_user()`
- trigger `on_auth_user_created`
- all `auth.users` references
- all policies based on `auth.uid()`

### RLS Strategy Change

Because the frontend will no longer query Supabase directly, the database will not rely on Supabase-authenticated RLS for normal app behavior.

Recommended v1 posture:

- remove the current `authenticated`/`anon` grants and app-facing RLS policies
- keep private auth tables in the `private` schema
- use backend-only database credentials from Spring Boot
- rely on backend authorization instead of direct client SQL/API access

If direct Supabase access is ever reintroduced later, RLS can be added back for that use case with a deliberate token strategy.

### Keep Existing Social Schema Shape

The non-auth social/media design remains valid:

- `media`
- `tags`
- `media_tags`
- `library_entries`
- `episode_progress`
- `season_progress`
- `reviews`
- `posts`
- `follows`
- `activity_events`
- `comments`
- `reactions`
- `profile_stats_v`
- `feed_items_v`

Only the user/auth ownership model changes.

## Backend Application Design

### Spring Boot Responsibilities

The backend will:

- validate registration and login requests
- hash and verify passwords
- create/revoke session rows
- resolve authenticated users from cookies
- protect application routes with Spring Security
- access Supabase Postgres through JDBC/JPA

### Spring Security Direction

The current open security config should be replaced with:

- public access for TMDB catalog routes only where desired
- public access for `POST /api/auth/register` and `POST /api/auth/login`
- authenticated access for `POST /api/auth/logout`, `GET /api/auth/me`, and future user-owned app routes
- a custom filter or authentication provider that reads the session cookie, hashes the token, loads the session row, and populates the authenticated principal

### Persistence Approach

The backend should connect directly to the Supabase Postgres database using standard datasource settings:

- `SPRING_DATASOURCE_URL`
- `SPRING_DATASOURCE_USERNAME`
- `SPRING_DATASOURCE_PASSWORD`

This removes the need for `SUPABASE_URL` and `SUPABASE_SERVICE_ROLE_KEY` in the backend for normal CRUD/auth behavior.

## Cloudinary Integration Boundary

Uploads will go to Cloudinary, not Supabase Storage.

This phase only needs to prepare config boundaries:

- `CLOUDINARY_CLOUD_NAME`
- `CLOUDINARY_API_KEY`
- `CLOUDINARY_API_SECRET`

No upload tables or signed-upload workflow are required in this auth refactor unless explicitly requested later.

## Environment Configuration

### Frontend `.env`

Frontend should no longer advertise Supabase credentials.

V1 frontend environment should be limited to:

- `VITE_API_BASE_URL`

Optional future additions could include public Cloudinary settings if direct unsigned uploads are ever desired, but they are not required now.

### Backend `.env`

Backend should include:

- `SPRING_DATASOURCE_URL`
- `SPRING_DATASOURCE_USERNAME`
- `SPRING_DATASOURCE_PASSWORD`
- `APP_AUTH_COOKIE_NAME`
- `APP_AUTH_COOKIE_DOMAIN`
- `APP_AUTH_COOKIE_SECURE`
- `APP_AUTH_COOKIE_SAME_SITE`
- `APP_AUTH_SESSION_DAYS`
- `APP_AUTH_PASSWORD_PEPPER`
- `CLOUDINARY_CLOUD_NAME`
- `CLOUDINARY_API_KEY`
- `CLOUDINARY_API_SECRET`
- existing TMDB settings

The current `SUPABASE_URL` and `SUPABASE_SERVICE_ROLE_KEY` entries should be removed from the backend example because they imply a Supabase API integration model that this design intentionally avoids.

## Migration Strategy

Because the live QuackTrack social schema is empty, the simplest and safest implementation path is to replace the current auth-coupled schema rather than attempt a compatibility bridge.

Implementation can use either:

1. a new migration that drops the auth-coupled objects and recreates the user-linked schema, or
2. replacement of the current in-repo migration files plus a matching corrective migration applied to the live Supabase project

The implementation should keep the final repository state clear and self-consistent, so a fresh clone reflects the backend-owned auth design instead of the old Supabase Auth model.

## Testing Requirements

### Database Verification

- create a user row and credentials row successfully
- verify unique email and unique handle constraints
- verify all social tables reference `public.users`
- verify comments still support one reply level
- verify activity event TV/movie validation still works
- verify session insert, lookup, revoke, and expiry behavior

### Backend Verification

- register request creates user + credentials + session cookie
- login succeeds with correct password and fails with incorrect password
- logout revokes current session
- authenticated `GET /api/auth/me` returns the current user
- protected endpoints reject missing/invalid session cookies

### Documentation Verification

- frontend `.env.example` no longer contains Supabase client auth keys
- backend `.env.example` documents datasource, session, and Cloudinary settings
- README explains that QuackTrack auth is backend-owned and cookie-session based

## Open Decisions Resolved In This Design

- Auth owner: Spring Boot
- Session type: HTTP-only cookie sessions
- Upload provider: Cloudinary
- Production assumption: future shared custom domain under `quacktrack.com`
- Client-to-database access model: no direct frontend access to Supabase

## Risks and Mitigations

### Risk: confusing temporary preview domains with final cookie behavior

Mitigation:

- keep cookie settings configurable
- document that the target production shape is `app.quacktrack.com` + `api.quacktrack.com`

### Risk: mixing backend-owned auth with Supabase-auth-specific schema remnants

Mitigation:

- remove `auth.users` dependencies completely
- remove Supabase-auth-triggered profile creation
- remove frontend Supabase auth env keys

### Risk: storing too much auth logic in public tables

Mitigation:

- keep credential and session data in the `private` schema
- keep only user/profile fields in `public.users`

## Acceptance Criteria

This design is complete when:

- QuackTrack no longer depends on Supabase Auth anywhere in the schema, docs, or env examples
- backend-owned email/password auth is the documented and implemented source of truth
- session cookies are HTTP-only and database-backed
- Cloudinary is the documented upload provider
- the repository and live Supabase project both reflect the same backend-owned auth design
