alter type public.activity_type add value if not exists 'movie_rewatched';
alter type public.activity_type add value if not exists 'episode_rewatched';
alter type public.activity_type add value if not exists 'season_rewatched';
alter type public.activity_type add value if not exists 'show_rewatched';

create type public.rewatch_scope as enum ('movie', 'season');
create type public.rewatch_status as enum ('active', 'completed');

create table public.rewatch_passes (
  id uuid primary key default gen_random_uuid(),
  library_entry_id uuid not null references public.library_entries (id) on delete cascade,
  media_type public.media_type not null,
  scope public.rewatch_scope not null,
  season_number integer,
  status public.rewatch_status not null,
  started_at timestamptz not null default now(),
  completed_at timestamptz,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint rewatch_passes_season_positive check (season_number is null or season_number > 0),
  constraint rewatch_passes_shape check (
    (scope = 'movie' and media_type = 'movie' and season_number is null and status = 'completed')
    or (scope = 'season' and media_type = 'tv' and season_number is not null)
  ),
  constraint rewatch_passes_completed_at_required check (
    (status = 'active' and completed_at is null)
    or (status = 'completed' and completed_at is not null)
  )
);

create table public.rewatch_episode_progress (
  id uuid primary key default gen_random_uuid(),
  rewatch_pass_id uuid not null references public.rewatch_passes (id) on delete cascade,
  season_number integer not null,
  episode_number integer not null,
  watched boolean not null default false,
  watched_at timestamptz,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint rewatch_episode_progress_unique_episode unique (rewatch_pass_id, season_number, episode_number),
  constraint rewatch_episode_progress_season_positive check (season_number > 0),
  constraint rewatch_episode_progress_episode_positive check (episode_number > 0),
  constraint rewatch_episode_progress_watched_at check (not watched or watched_at is not null)
);

create unique index rewatch_passes_one_active_season_idx
  on public.rewatch_passes (library_entry_id, season_number)
  where scope = 'season' and status = 'active';

create index rewatch_passes_library_entry_id_idx
  on public.rewatch_passes (library_entry_id);

create index rewatch_passes_completed_lookup_idx
  on public.rewatch_passes (library_entry_id, scope, season_number, completed_at)
  where status = 'completed';

create index rewatch_episode_progress_pass_watched_idx
  on public.rewatch_episode_progress (rewatch_pass_id, watched);

create or replace function private.validate_rewatch_pass_context()
returns trigger
language plpgsql
set search_path = ''
as $$
declare
  entry_media_type public.media_type;
begin
  select m.media_type
  into entry_media_type
  from public.library_entries le
  join public.media m on m.id = le.media_id
  where le.id = new.library_entry_id;

  if entry_media_type is null then
    raise exception 'Rewatch pass requires an existing library entry.';
  end if;

  if entry_media_type is distinct from new.media_type then
    raise exception 'Rewatch pass media_type must match the library entry media type.';
  end if;

  if new.scope = 'movie' and entry_media_type is distinct from 'movie' then
    raise exception 'Movie rewatch passes require a movie library entry.';
  end if;

  if new.scope = 'season' and entry_media_type is distinct from 'tv' then
    raise exception 'Season rewatch passes require a TV library entry.';
  end if;

  return new;
end;
$$;

create or replace function private.validate_rewatch_episode_progress_context()
returns trigger
language plpgsql
set search_path = ''
as $$
declare
  pass_scope public.rewatch_scope;
  pass_season integer;
begin
  select rp.scope, rp.season_number
  into pass_scope, pass_season
  from public.rewatch_passes rp
  where rp.id = new.rewatch_pass_id;

  if pass_scope is distinct from 'season' then
    raise exception 'Rewatch episode progress requires a season rewatch pass.';
  end if;

  if pass_season is distinct from new.season_number then
    raise exception 'Rewatch episode season must match the rewatch pass season.';
  end if;

  return new;
end;
$$;

create trigger rewatch_passes_set_updated_at
before update on public.rewatch_passes
for each row execute function private.set_updated_at();

create trigger rewatch_episode_progress_set_updated_at
before update on public.rewatch_episode_progress
for each row execute function private.set_updated_at();

create trigger rewatch_passes_validate_context
before insert or update on public.rewatch_passes
for each row execute function private.validate_rewatch_pass_context();

create trigger rewatch_episode_progress_validate_context
before insert or update on public.rewatch_episode_progress
for each row execute function private.validate_rewatch_episode_progress_context();

alter table public.rewatch_passes enable row level security;
alter table public.rewatch_episode_progress enable row level security;

revoke all on table public.rewatch_passes from anon, authenticated;
revoke all on table public.rewatch_episode_progress from anon, authenticated;
