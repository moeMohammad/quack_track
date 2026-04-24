create extension if not exists pg_trgm with schema extensions;

create index if not exists users_username_trgm_idx
  on public.users using gin (lower(username) gin_trgm_ops);

create index if not exists follows_follower_created_at_idx
  on public.follows (follower_id, created_at desc);

create index if not exists follows_followee_created_at_idx
  on public.follows (followee_id, created_at desc);
