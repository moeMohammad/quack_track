-- One private calendar link per user. Calendar apps can't log in, so the link
-- is the credential, and only its hash is stored.
create table if not exists private.calendar_feeds (
  user_id uuid primary key references public.users (id) on delete cascade,
  token_hash text not null unique,
  created_at timestamptz not null default now()
);

alter table private.calendar_feeds enable row level security;

revoke all on table private.calendar_feeds from anon, authenticated;
