do $$
begin
  create type public.media_variant as enum ('main', 'specials');
exception
  when duplicate_object then null;
end $$;

alter table public.media
  add column if not exists media_variant public.media_variant not null default 'main',
  add column if not exists parent_media_id uuid references public.media (id) on delete cascade,
  add column if not exists variant_season_number integer;

alter table public.media
  drop constraint if exists media_unique_source,
  drop constraint if exists media_unique_source_variant,
  drop constraint if exists media_variant_shape,
  drop constraint if exists media_specials_shape;

alter table public.media
  add constraint media_unique_source_variant unique (media_type, tmdb_id, media_variant),
  add constraint media_variant_shape check (
    (
      media_variant = 'main'
      and parent_media_id is null
      and variant_season_number is null
    )
    or (
      media_variant = 'specials'
      and media_type = 'tv'
      and parent_media_id is not null
      and variant_season_number = 0
    )
  );

create index if not exists media_parent_media_id_idx
  on public.media (parent_media_id);

with parent_shows as (
  select distinct m.*
  from public.media m
  join public.library_entries le on le.media_id = m.id
  where m.media_type = 'tv'
    and m.media_variant = 'main'
    and (
      exists (
        select 1
        from public.season_progress sp
        where sp.library_entry_id = le.id
          and sp.season_number = 0
      )
      or exists (
        select 1
        from public.episode_progress ep
        where ep.library_entry_id = le.id
          and ep.season_number = 0
      )
      or exists (
        select 1
        from public.rewatch_passes rp
        where rp.library_entry_id = le.id
          and rp.season_number = 0
      )
    )
  union
  select distinct m.*
  from public.media m
  join public.reviews r on r.media_id = m.id
  where m.media_type = 'tv'
    and m.media_variant = 'main'
    and r.season_number = 0
  union
  select distinct m.*
  from public.media m
  join public.activity_events ae on ae.media_id = m.id
  where m.media_type = 'tv'
    and m.media_variant = 'main'
    and ae.season_number = 0
)
insert into public.media (
  media_type,
  tmdb_id,
  title,
  original_title,
  overview,
  release_year,
  poster_path,
  backdrop_path,
  rating_10,
  vote_count,
  popularity,
  is_adult,
  metadata,
  media_variant,
  parent_media_id,
  variant_season_number,
  created_at,
  updated_at
)
select
  'tv'::public.media_type,
  parent.tmdb_id,
  parent.title || ': Specials',
  coalesce(parent.original_title, parent.title) || ': Specials',
  parent.overview,
  parent.release_year,
  parent.poster_path,
  parent.backdrop_path,
  parent.rating_10,
  parent.vote_count,
  parent.popularity,
  parent.is_adult,
  parent.metadata,
  'specials'::public.media_variant,
  parent.id,
  0,
  now(),
  now()
from parent_shows parent
on conflict (media_type, tmdb_id, media_variant) do nothing;

with source_entries as (
  select distinct
    le.user_id,
    le.id as parent_library_entry_id,
    specials.id as specials_media_id,
    coalesce(sp.status, le.status, 'watching'::public.library_status) as status,
    least(coalesce(sp.first_watched_at, le.started_at, le.created_at), le.created_at) as started_at,
    case
      when coalesce(sp.is_completed, false) or sp.status = 'completed'::public.library_status
      then coalesce(sp.last_watched_at, le.completed_at, le.updated_at)
      else null
    end as completed_at,
    greatest(coalesce(sp.updated_at, le.updated_at), le.updated_at) as last_interacted_at
  from public.library_entries le
  join public.media parent on parent.id = le.media_id
  join public.media specials
    on specials.media_type = parent.media_type
   and specials.tmdb_id = parent.tmdb_id
   and specials.media_variant = 'specials'
  left join public.season_progress sp
    on sp.library_entry_id = le.id
   and sp.season_number = 0
  where parent.media_type = 'tv'
    and parent.media_variant = 'main'
    and (
      sp.id is not null
      or exists (
        select 1
        from public.episode_progress ep
        where ep.library_entry_id = le.id
          and ep.season_number = 0
      )
      or exists (
        select 1
        from public.rewatch_passes rp
        where rp.library_entry_id = le.id
          and rp.season_number = 0
      )
    )
)
insert into public.library_entries (
  user_id,
  media_id,
  status,
  is_favorite,
  started_at,
  completed_at,
  last_interacted_at,
  created_at,
  updated_at
)
select
  user_id,
  specials_media_id,
  status,
  false,
  started_at,
  completed_at,
  last_interacted_at,
  now(),
  now()
from source_entries
on conflict (user_id, media_id) do nothing;

update public.season_progress sp
set library_entry_id = specials_le.id
from public.library_entries parent_le
join public.media parent on parent.id = parent_le.media_id
join public.media specials
  on specials.media_type = parent.media_type
 and specials.tmdb_id = parent.tmdb_id
 and specials.media_variant = 'specials'
join public.library_entries specials_le
  on specials_le.user_id = parent_le.user_id
 and specials_le.media_id = specials.id
where sp.library_entry_id = parent_le.id
  and sp.season_number = 0
  and parent.media_variant = 'main';

update public.episode_progress ep
set library_entry_id = specials_le.id
from public.library_entries parent_le
join public.media parent on parent.id = parent_le.media_id
join public.media specials
  on specials.media_type = parent.media_type
 and specials.tmdb_id = parent.tmdb_id
 and specials.media_variant = 'specials'
join public.library_entries specials_le
  on specials_le.user_id = parent_le.user_id
 and specials_le.media_id = specials.id
where ep.library_entry_id = parent_le.id
  and ep.season_number = 0
  and parent.media_variant = 'main';

update public.rewatch_passes rp
set library_entry_id = specials_le.id
from public.library_entries parent_le
join public.media parent on parent.id = parent_le.media_id
join public.media specials
  on specials.media_type = parent.media_type
 and specials.tmdb_id = parent.tmdb_id
 and specials.media_variant = 'specials'
join public.library_entries specials_le
  on specials_le.user_id = parent_le.user_id
 and specials_le.media_id = specials.id
where rp.library_entry_id = parent_le.id
  and rp.season_number = 0
  and parent.media_variant = 'main';

update public.reviews r
set
  media_id = specials.id,
  target_type = case when r.target_type = 'season' then 'media' else r.target_type end,
  season_number = case when r.target_type = 'season' then null else r.season_number end
from public.media parent
join public.media specials
  on specials.media_type = parent.media_type
 and specials.tmdb_id = parent.tmdb_id
 and specials.media_variant = 'specials'
where r.media_id = parent.id
  and parent.media_variant = 'main'
  and r.season_number = 0;

with activity_specials as (
  select
    ae.id as activity_event_id,
    specials.id as specials_media_id,
    specials_le.id as specials_library_entry_id
  from public.activity_events ae
  join public.media parent on parent.id = ae.media_id
  join public.media specials
    on specials.media_type = parent.media_type
   and specials.tmdb_id = parent.tmdb_id
   and specials.media_variant = 'specials'
  left join public.library_entries parent_le on parent_le.id = ae.library_entry_id
  left join public.library_entries specials_le
    on specials_le.user_id = parent_le.user_id
   and specials_le.media_id = specials.id
  where parent.media_variant = 'main'
    and (
      ae.season_number = 0
      or exists (
        select 1
        from public.reviews r
        where r.id = ae.review_id
          and r.media_id = specials.id
      )
    )
)
update public.activity_events ae
set
  media_id = activity_specials.specials_media_id,
  library_entry_id = coalesce(activity_specials.specials_library_entry_id, ae.library_entry_id)
from activity_specials
where ae.id = activity_specials.activity_event_id;

update public.posts p
set media_id = specials.id
from public.media parent
join public.media specials
  on specials.media_type = parent.media_type
 and specials.tmdb_id = parent.tmdb_id
 and specials.media_variant = 'specials'
where p.media_id = parent.id
  and parent.media_variant = 'main'
  and exists (
    select 1
    from public.activity_events ae
    where ae.post_id = p.id
      and ae.media_id = specials.id
  );
