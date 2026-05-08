do $$
begin
  create type public.content_visibility as enum ('public', 'friends_only', 'private');
exception
  when duplicate_object then null;
end $$;

alter table public.users
  add column if not exists profile_visibility public.content_visibility not null default 'public';

alter table public.collections
  add column if not exists visibility public.content_visibility not null default 'public';

alter table public.reviews
  add column if not exists visibility public.content_visibility not null default 'public';

create index if not exists users_profile_visibility_idx
  on public.users (profile_visibility);

create index if not exists collections_visibility_idx
  on public.collections (visibility);

create index if not exists reviews_visibility_idx
  on public.reviews (visibility);
