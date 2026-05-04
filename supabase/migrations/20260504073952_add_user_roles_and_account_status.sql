create type public.user_role as enum ('user', 'moderator', 'admin', 'owner');
create type public.account_status as enum ('active', 'suspended', 'banned');

alter table public.users
  add column role public.user_role not null default 'user'::public.user_role,
  add column account_status public.account_status not null default 'active'::public.account_status,
  add column suspended_until timestamptz,
  add column moderation_reason text,
  add constraint users_moderation_reason_length check (
    moderation_reason is null
    or char_length(btrim(moderation_reason)) between 1 and 1000
  ),
  add constraint users_moderation_reason_required_when_restricted check (
    account_status = 'active'::public.account_status
    or moderation_reason is not null
  ),
  add constraint users_suspended_until_matches_account_status check (
    (
      account_status = 'suspended'::public.account_status
      and suspended_until is not null
    )
    or (
      account_status <> 'suspended'::public.account_status
      and suspended_until is null
    )
  );

comment on type public.user_role is 'Authorization role ordered by privilege: user < moderator < admin < owner.';
comment on column public.users.role is 'Authorization role ordered by privilege: user < moderator < admin < owner.';
comment on column public.users.account_status is 'Moderation status for login and account access decisions.';
comment on column public.users.suspended_until is 'Required when account_status is suspended; null for active and banned accounts.';
comment on column public.users.moderation_reason is 'Reason for the current suspended or banned status.';

create index users_role_idx on public.users (role);
create index users_account_status_idx on public.users (account_status);
create index users_suspended_until_idx
  on public.users (suspended_until)
  where account_status = 'suspended'::public.account_status;
