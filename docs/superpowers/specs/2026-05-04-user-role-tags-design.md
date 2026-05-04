# User Role Tags Beta Design

## Goal

Show lightweight role tags for moderators, admins, and owners in post bylines and profile headers. Regular users keep the current untagged experience.

## Scope

- Use the existing `public.users.role` enum values: `user`, `moderator`, `admin`, and `owner`.
- Do not add role management UI, moderation workflows, or a new Supabase migration.
- Surface role data through the existing backend responses that already power posts and profiles.
- Render tags only for `moderator`, `admin`, and `owner`.

## Backend Design

`UserEntity` will expose `role` as a read-only string mapped from `public.users.role`, defaulting to `user` when absent. Response DTOs that represent a visible user identity will include role data:

- `ActorSummaryResponse` for feed posts, post detail, comments, notifications, and reviews.
- `UserProfileResponse` for the profile header.
- `AuthUserResponse` and `SessionPrincipal` so self-profile fallbacks keep the same shape.
- `UserSummaryResponse` for existing summary endpoints without introducing a second user summary contract.

JDBC queries that build actors will select `role::text` where they join `public.users`. Existing three-argument constructors will remain where useful and default to `user` to keep unrelated tests and call sites stable.

## Frontend Design

The frontend will add a shared `UserRoleTag` component and role helpers. The component returns nothing for `user`, `null`, or unknown roles, and renders a compact badge for `moderator`, `admin`, and `owner`.

Posts will render the tag beside the actor username in `ActivityCard`. Profiles will render the tag beside the profile display name in `ProfilePage`. The tag will be responsive, non-wrapping, and styled with role-specific accent colors while staying consistent with the current compact UI.

## Testing

- Backend service tests will cover role selection and role propagation for profile and newly created post responses.
- Frontend component/page tests will cover visible privileged tags and hidden regular-user tags.
- Final verification will run focused backend and frontend tests, then build the frontend if focused tests pass.
