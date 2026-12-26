-- Critic badge: a cosmetic distinction shown beside a username on profiles,
-- reviews and feed posts. It is separate from users.role on purpose, so it
-- grants no permissions and can be held alongside a staff role.

alter table public.users
  add column if not exists is_critic boolean not null default false;

comment on column public.users.is_critic is
  'Shows the critic badge beside the username. Cosmetic only; grants no permissions.';

-- First critic. Matches no rows on databases without this account.
update public.users
set is_critic = true
where lower(username) = 'criticduck';
