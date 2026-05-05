# Email Verification Design

## Goal

Send users an email verification link after signup and keep a persistent notification visible while their email is unverified. Users can continue using QuackTrack normally while unverified. After verification, the notification disappears and the profile can show a compact verified state without disrupting supported screen sizes.

## Scope

- Add backend-owned email verification to the existing Spring Boot auth model.
- Continue using HTTP-only session cookies and backend API calls only from the frontend.
- Send verification email through the existing Resend email infrastructure.
- Store verification state in `public.users`.
- Store verification tokens privately as hashes, following the password reset token pattern.
- Add a synthetic verification notification derived from current auth state, not a persisted social notification row.
- Show a compact profile verification indicator only when the viewed user is verified.
- Do not block login, browsing, posting, profile editing, library tracking, or social actions for unverified users.

## Supabase Migration Process

Schema changes must be applied locally first through the `supabase-local` MCP. Only after the local migration succeeds should the same migration be applied to the remote Supabase project through the remote Supabase MCP.

The migration will add:

- `public.users.email_verified_at timestamptz`.
- `private.email_verification_tokens` with `user_id`, `token_hash`, `expires_at`, `used_at`, `created_at`, and supporting indexes.

No token values will be stored in plaintext.

## Backend Design

`UserEntity` will expose `emailVerifiedAt` and an `isEmailVerified()` helper. `AuthUserResponse` and `UserProfileResponse` will include `emailVerified` so the navbar, notifications, and profile header can render from existing queries.

Signup will:

- Create the user with `email_verified_at = null`.
- Save credentials as it does today.
- Issue the normal session cookie.
- Generate a verification token and send the verification email.

Email verification will use a dedicated service:

- Generate high-entropy URL-safe tokens.
- Hash tokens with SHA-256 before storage.
- Expire tokens after a configurable window.
- Mark a matching unused token as used.
- Set `public.users.email_verified_at` when verification succeeds.
- Treat already verified users as successful when appropriate.

Endpoints:

- `POST /api/auth/resend-verification-email`: authenticated, no content on success, rejects already verified users.
- `GET /api/auth/verify-email?token=...`: verifies the token, then redirects to the configured frontend base URL with a status query parameter.

Email delivery will use a small verification email sender interface plus a Resend implementation, mirroring the current password reset email structure.

## Notification Design

The email verification notice is not inserted into `public.notifications`. It is derived from the authenticated user:

- Label: `Please verify your email address`.
- It appears above normal notifications in the navbar dropdown and notifications page while `me.emailVerified === false`.
- It contributes to the unread badge as one unread item while unverified.
- It does not become read or disappear from `mark all as read`.
- It disappears when `/api/auth/me` returns `emailVerified: true`.

Clicking the verification notice opens a modal confirming that a verification email will be sent to the account email address. Clicking `Okay` calls `POST /api/auth/resend-verification-email`, refreshes `me`, and shows a compact success or error message.

## Profile UI

Profiles will render a small checkmark plus `Verified` text beside the username and role tag when `profile.emailVerified` is true. The indicator will be:

- Non-blocking and compact.
- Wrapped within the existing `.profile-title-row`.
- Sized for phone, tablet, and desktop layouts without forcing overflow.
- Hidden for unverified users.

## Frontend Data Flow

Auth types will add `emailVerified` to `AuthUser`. User profile types will add `emailVerified` to `UserProfile`.

The frontend will add:

- `resendVerificationEmail()` API helper.
- A React Query mutation for resending verification.
- A synthetic verification notification helper shared by `Navbar` and `NotificationsPage`.
- A reusable confirmation modal or scoped modal component for the resend confirmation.
- Handling for verification redirect status query parameters on the frontend entry route.

After successful resend, notification state remains visible because the account is still unverified. After successful verification, refreshing `me` removes the notice and allows the profile verified indicator to render.

## Error Handling

- Signup still succeeds if email sending fails. The backend logs the delivery failure, the user remains unverified, and the persistent notification lets the user retry sending the message later.
- Resend rejects missing auth with `401`.
- Resend rejects already verified users with a clear client-safe message.
- Invalid or expired verify links redirect to the frontend with a failure status.
- Reusing a verification link after the account is verified redirects as a success.

## Testing

Backend tests will cover:

- Signup creates an unverified user and requests a verification email.
- Resend sends for unverified authenticated users.
- Resend rejects already verified users.
- Verify token marks the user verified.
- Invalid or expired token handling.
- Auth and profile responses include `emailVerified`.

Frontend tests will cover:

- The persistent verification notification appears for unverified users.
- Clicking it opens the confirmation modal.
- Clicking `Okay` calls the resend endpoint.
- The notice is absent for verified users.
- The profile verified indicator appears only for verified profiles.
- Responsive CSS keeps the notification and profile title row usable on supported screen sizes.

Final verification will run focused backend tests, focused frontend tests, frontend build, and the local Supabase migration check before any remote migration is attempted.
