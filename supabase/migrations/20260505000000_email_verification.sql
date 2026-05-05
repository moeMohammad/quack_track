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
