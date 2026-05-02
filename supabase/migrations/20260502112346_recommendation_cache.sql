create table if not exists public.recommendation_cache_runs (
  user_id uuid primary key references public.users (id) on delete cascade,
  generated_at timestamptz not null,
  expires_at timestamptz not null,
  taste_fingerprint text not null,
  follow_fingerprint text not null
);

create table if not exists public.recommendation_cache_items (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references public.recommendation_cache_runs (user_id) on delete cascade,
  section text not null,
  rank integer not null,
  media_type public.media_type not null,
  tmdb_id bigint not null,
  title text not null,
  release_year integer,
  poster_path text,
  backdrop_path text,
  genre_names text[] not null default array[]::text[],
  rating_10 numeric(3,1),
  community_score_100 integer,
  vote_count integer,
  score numeric(9,3) not null,
  reason text not null,
  source_count integer not null default 0,
  metadata jsonb not null default '{}'::jsonb,
  created_at timestamptz not null default now(),
  constraint recommendation_cache_items_section_check
    check (section in ('personal', 'followed_watched')),
  constraint recommendation_cache_items_rank_positive
    check (rank > 0),
  constraint recommendation_cache_items_tmdb_positive
    check (tmdb_id > 0),
  constraint recommendation_cache_items_source_count_nonnegative
    check (source_count >= 0),
  constraint recommendation_cache_items_unique_media
    unique (user_id, section, media_type, tmdb_id),
  constraint recommendation_cache_items_unique_rank
    unique (user_id, section, rank)
);

create index if not exists recommendation_cache_items_user_section_rank_idx
  on public.recommendation_cache_items (user_id, section, rank);

alter table public.recommendation_cache_runs enable row level security;
alter table public.recommendation_cache_items enable row level security;
