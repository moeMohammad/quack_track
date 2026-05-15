create table if not exists public.recommendation_events (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references public.users (id) on delete cascade,
  event_type text not null,
  media_type public.media_type not null,
  media_variant public.media_variant not null default 'main',
  tmdb_id bigint not null,
  section text,
  rank integer,
  reason_code text,
  request_id uuid,
  metadata jsonb not null default '{}'::jsonb,
  created_at timestamptz not null default now(),
  constraint recommendation_events_event_type_check
    check (event_type in ('impression', 'open', 'add_to_library', 'favorite', 'hide', 'not_interested')),
  constraint recommendation_events_tmdb_positive
    check (tmdb_id > 0),
  constraint recommendation_events_rank_positive
    check (rank is null or rank > 0)
);

create index if not exists recommendation_events_user_created_idx
  on public.recommendation_events (user_id, created_at desc, id desc);

create index if not exists recommendation_events_media_created_idx
  on public.recommendation_events (media_type, media_variant, tmdb_id, created_at desc, id desc);

create index if not exists recommendation_events_request_idx
  on public.recommendation_events (request_id)
  where request_id is not null;

create table if not exists public.recommendation_item_neighbors (
  seed_media_id uuid not null references public.media (id) on delete cascade,
  candidate_media_id uuid not null references public.media (id) on delete cascade,
  similarity_score numeric(9,6) not null,
  co_user_count integer not null,
  algorithm_version text not null default 'hybrid_v1_item_knn',
  refreshed_at timestamptz not null default now(),
  metadata jsonb not null default '{}'::jsonb,
  primary key (seed_media_id, candidate_media_id),
  constraint recommendation_item_neighbors_distinct_check
    check (seed_media_id <> candidate_media_id),
  constraint recommendation_item_neighbors_similarity_check
    check (similarity_score >= 0 and similarity_score <= 1),
  constraint recommendation_item_neighbors_co_user_count_check
    check (co_user_count >= 0)
);

create index if not exists recommendation_item_neighbors_seed_score_idx
  on public.recommendation_item_neighbors (seed_media_id, similarity_score desc, co_user_count desc);

create index if not exists recommendation_item_neighbors_candidate_idx
  on public.recommendation_item_neighbors (candidate_media_id);

alter table public.recommendation_events enable row level security;
alter table public.recommendation_item_neighbors enable row level security;

grant select, insert, update, delete on public.recommendation_events to quacktrack_app;
grant select, insert, update, delete on public.recommendation_item_neighbors to quacktrack_app;

do $$
begin
  if not exists (
    select 1 from pg_policies
    where schemaname = 'public'
      and tablename = 'recommendation_events'
      and policyname = 'recommendation_events_quacktrack_app_all'
  ) then
    create policy recommendation_events_quacktrack_app_all
    on public.recommendation_events
    for all
    to quacktrack_app
    using (true)
    with check (true);
  end if;

  if not exists (
    select 1 from pg_policies
    where schemaname = 'public'
      and tablename = 'recommendation_item_neighbors'
      and policyname = 'recommendation_item_neighbors_quacktrack_app_all'
  ) then
    create policy recommendation_item_neighbors_quacktrack_app_all
    on public.recommendation_item_neighbors
    for all
    to quacktrack_app
    using (true)
    with check (true);
  end if;
end $$;
