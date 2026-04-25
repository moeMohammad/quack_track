drop policy if exists "avatars_and_banners_select_authenticated" on storage.objects;
drop policy if exists "avatars_and_banners_insert_owner_folder" on storage.objects;
drop policy if exists "avatars_and_banners_update_owner_folder" on storage.objects;
drop policy if exists "avatars_and_banners_delete_owner" on storage.objects;

create schema if not exists private;

do $$
begin
  if exists (
    select 1
    from information_schema.tables
    where table_schema = 'public'
      and table_name in ('profiles', 'users')
  ) then
    drop view if exists public.feed_items_v cascade;
    drop view if exists public.profile_stats_v cascade;
    drop table if exists public.reactions cascade;
    drop table if exists public.comments cascade;
    drop table if exists public.activity_events cascade;
    drop table if exists public.follows cascade;
    drop table if exists public.posts cascade;
    drop table if exists public.reviews cascade;
    drop table if exists public.season_progress cascade;
    drop table if exists public.episode_progress cascade;
    drop table if exists public.library_entries cascade;
    drop table if exists public.media_tags cascade;
    drop table if exists public.tags cascade;
    drop table if exists public.media cascade;
    drop table if exists private.user_sessions cascade;
    drop table if exists private.user_credentials cascade;
    drop table if exists public.users cascade;
    drop table if exists public.profiles cascade;
    drop function if exists private.validate_comment_reply_depth() cascade;
    drop function if exists private.validate_activity_event_context() cascade;
    drop function if exists private.refresh_season_progress() cascade;
    drop function if exists private.recompute_season_progress(uuid, integer) cascade;
    drop function if exists private.sync_season_progress_completion() cascade;
    drop function if exists private.ensure_library_entry_is_tv() cascade;
    drop function if exists private.handle_new_user() cascade;
    drop function if exists private.set_updated_at() cascade;
    drop type if exists public.reaction_type cascade;
    drop type if exists public.content_target_type cascade;
    drop type if exists public.activity_type cascade;
    drop type if exists public.library_status cascade;
    drop type if exists public.media_type cascade;
  end if;
end
$$;

create type public.media_type as enum ('movie', 'tv');
create type public.library_status as enum ('watching', 'completed', 'planning', 'paused', 'dropped');
create type public.activity_type as enum (
  'post_created',
  'followed_user',
  'status_changed',
  'movie_watched',
  'episode_watched',
  'review_published',
  'rated_media',
  'favorite_toggled'
);
create type public.content_target_type as enum ('post', 'review', 'activity_event');
create type public.reaction_type as enum ('like');

create table public.users (
  id uuid primary key default gen_random_uuid(),
  email text not null,
  handle text not null,
  display_name text not null,
  bio text not null default '',
  avatar_url text,
  banner_url text,
  is_active boolean not null default true,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint users_email_not_blank check (char_length(btrim(email)) > 3),
  constraint users_handle_format check (handle = lower(handle) and handle ~ '^[a-z0-9_]{3,24}$'),
  constraint users_display_name_length check (char_length(btrim(display_name)) between 1 and 80),
  constraint users_bio_length check (char_length(bio) <= 280)
);

create unique index users_email_lower_unique_idx on public.users (lower(email));
create unique index users_handle_unique_idx on public.users (handle);

create table private.user_credentials (
  user_id uuid primary key references public.users (id) on delete cascade,
  password_hash text not null,
  password_updated_at timestamptz not null default now(),
  failed_login_attempts integer not null default 0,
  locked_until timestamptz,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint user_credentials_failed_login_attempts_nonnegative check (failed_login_attempts >= 0)
);

create table private.user_sessions (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references public.users (id) on delete cascade,
  token_hash text not null unique,
  expires_at timestamptz not null,
  last_seen_at timestamptz not null default now(),
  revoked_at timestamptz,
  created_at timestamptz not null default now(),
  ip_address text,
  user_agent text
);

create table public.media (
  id uuid primary key default gen_random_uuid(),
  media_type public.media_type not null,
  tmdb_id bigint not null,
  title text not null,
  original_title text,
  overview text,
  release_year integer,
  poster_path text,
  backdrop_path text,
  rating_10 numeric(3,1),
  vote_count integer,
  popularity numeric(10,3),
  is_adult boolean not null default false,
  metadata jsonb not null default '{}'::jsonb,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint media_tmdb_id_positive check (tmdb_id > 0),
  constraint media_release_year_range check (release_year is null or release_year between 1800 and 2100),
  constraint media_rating_range check (rating_10 is null or rating_10 between 0 and 10),
  constraint media_vote_count_nonnegative check (vote_count is null or vote_count >= 0),
  constraint media_unique_source unique (media_type, tmdb_id)
);

create table public.tags (
  id uuid primary key default gen_random_uuid(),
  slug text not null unique,
  name text not null,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint tags_slug_format check (slug = lower(slug) and slug ~ '^[a-z0-9]+(?:-[a-z0-9]+)*$'),
  constraint tags_name_length check (char_length(btrim(name)) between 1 and 80)
);

create unique index tags_name_lower_unique_idx on public.tags (lower(name));

create table public.media_tags (
  media_id uuid not null references public.media (id) on delete cascade,
  tag_id uuid not null references public.tags (id) on delete cascade,
  created_at timestamptz not null default now(),
  primary key (media_id, tag_id)
);

create table public.library_entries (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references public.users (id) on delete cascade,
  media_id uuid not null references public.media (id) on delete cascade,
  status public.library_status not null,
  score numeric(3,1),
  is_favorite boolean not null default false,
  started_at timestamptz,
  completed_at timestamptz,
  last_interacted_at timestamptz not null default now(),
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint library_entries_score_range check (score is null or score between 0 and 10),
  constraint library_entries_unique_per_user_media unique (user_id, media_id)
);

create table public.episode_progress (
  id uuid primary key default gen_random_uuid(),
  library_entry_id uuid not null references public.library_entries (id) on delete cascade,
  season_number integer not null,
  episode_number integer not null,
  watched boolean not null default false,
  watch_count integer not null default 0,
  first_watched_at timestamptz,
  last_watched_at timestamptz,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint episode_progress_unique_episode unique (library_entry_id, season_number, episode_number),
  constraint episode_progress_season_positive check (season_number > 0),
  constraint episode_progress_episode_positive check (episode_number > 0),
  constraint episode_progress_watch_count_nonnegative check (watch_count >= 0)
);

create table public.season_progress (
  id uuid primary key default gen_random_uuid(),
  library_entry_id uuid not null references public.library_entries (id) on delete cascade,
  season_number integer not null,
  watched_episode_count integer not null default 0,
  total_episode_count integer,
  is_completed boolean not null default false,
  last_watched_episode_number integer,
  first_watched_at timestamptz,
  last_watched_at timestamptz,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint season_progress_unique_season unique (library_entry_id, season_number),
  constraint season_progress_season_positive check (season_number > 0),
  constraint season_progress_watched_count_nonnegative check (watched_episode_count >= 0),
  constraint season_progress_total_count_nonnegative check (total_episode_count is null or total_episode_count >= 0),
  constraint season_progress_last_episode_positive check (
    last_watched_episode_number is null or last_watched_episode_number > 0
  )
);

create table public.reviews (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references public.users (id) on delete cascade,
  media_id uuid not null references public.media (id) on delete cascade,
  score numeric(3,1) not null,
  body text not null,
  contains_spoilers boolean not null default false,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint reviews_score_range check (score between 0 and 10),
  constraint reviews_body_not_blank check (char_length(btrim(body)) between 1 and 5000),
  constraint reviews_unique_per_user_media unique (user_id, media_id)
);

create table public.posts (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references public.users (id) on delete cascade,
  media_id uuid references public.media (id) on delete set null,
  body text not null,
  deleted_at timestamptz,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint posts_body_not_blank check (char_length(btrim(body)) between 1 and 500)
);

create table public.follows (
  follower_id uuid not null references public.users (id) on delete cascade,
  followee_id uuid not null references public.users (id) on delete cascade,
  created_at timestamptz not null default now(),
  primary key (follower_id, followee_id),
  constraint follows_no_self_follow check (follower_id <> followee_id)
);

create table public.activity_events (
  id uuid primary key default gen_random_uuid(),
  actor_id uuid not null references public.users (id) on delete cascade,
  activity_type public.activity_type not null,
  media_id uuid references public.media (id) on delete set null,
  library_entry_id uuid references public.library_entries (id) on delete set null,
  review_id uuid references public.reviews (id) on delete set null,
  post_id uuid references public.posts (id) on delete set null,
  season_number integer,
  episode_number integer,
  metadata jsonb not null default '{}'::jsonb,
  created_at timestamptz not null default now(),
  constraint activity_events_episode_pair check (
    (season_number is null and episode_number is null)
    or (season_number is not null and episode_number is not null)
  ),
  constraint activity_events_season_positive check (season_number is null or season_number > 0),
  constraint activity_events_episode_positive check (episode_number is null or episode_number > 0)
);

create table public.comments (
  id uuid primary key default gen_random_uuid(),
  author_id uuid not null references public.users (id) on delete cascade,
  target_type public.content_target_type not null,
  post_id uuid references public.posts (id) on delete cascade,
  review_id uuid references public.reviews (id) on delete cascade,
  activity_event_id uuid references public.activity_events (id) on delete cascade,
  parent_comment_id uuid references public.comments (id) on delete cascade,
  reply_to_user_id uuid references public.users (id) on delete set null,
  body text not null,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint comments_body_not_blank check (char_length(btrim(body)) between 1 and 1000),
  constraint comments_target_match check (
    (target_type = 'post' and post_id is not null and review_id is null and activity_event_id is null)
    or (target_type = 'review' and review_id is not null and post_id is null and activity_event_id is null)
    or (
      target_type = 'activity_event'
      and activity_event_id is not null
      and post_id is null
      and review_id is null
    )
  )
);

create table public.reactions (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references public.users (id) on delete cascade,
  target_type public.content_target_type not null,
  post_id uuid references public.posts (id) on delete cascade,
  review_id uuid references public.reviews (id) on delete cascade,
  activity_event_id uuid references public.activity_events (id) on delete cascade,
  reaction_type public.reaction_type not null default 'like',
  created_at timestamptz not null default now(),
  constraint reactions_target_match check (
    (target_type = 'post' and post_id is not null and review_id is null and activity_event_id is null)
    or (target_type = 'review' and review_id is not null and post_id is null and activity_event_id is null)
    or (
      target_type = 'activity_event'
      and activity_event_id is not null
      and post_id is null
      and review_id is null
    )
  )
);

create index media_tags_tag_id_idx on public.media_tags (tag_id);
create index library_entries_user_id_idx on public.library_entries (user_id);
create index library_entries_media_id_idx on public.library_entries (media_id);
create index posts_media_id_idx on public.posts (media_id);
create index posts_user_created_at_idx on public.posts (user_id, created_at desc);
create index follows_followee_id_idx on public.follows (followee_id);
create index activity_events_actor_created_at_idx on public.activity_events (actor_id, created_at desc);
create index activity_events_media_created_at_idx on public.activity_events (media_id, created_at desc);
create index comments_post_id_created_at_idx on public.comments (post_id, created_at desc) where post_id is not null;
create index comments_review_id_created_at_idx on public.comments (review_id, created_at desc) where review_id is not null;
create index comments_activity_event_id_created_at_idx
  on public.comments (activity_event_id, created_at desc)
  where activity_event_id is not null;
create index comments_author_id_idx on public.comments (author_id);
create index reactions_post_id_idx on public.reactions (post_id) where post_id is not null;
create index reactions_review_id_idx on public.reactions (review_id) where review_id is not null;
create index reactions_activity_event_id_idx
  on public.reactions (activity_event_id)
  where activity_event_id is not null;
create unique index reactions_unique_post_like_idx
  on public.reactions (user_id, reaction_type, post_id)
  where post_id is not null;
create unique index reactions_unique_review_like_idx
  on public.reactions (user_id, reaction_type, review_id)
  where review_id is not null;
create unique index reactions_unique_activity_like_idx
  on public.reactions (user_id, reaction_type, activity_event_id)
  where activity_event_id is not null;

create or replace function private.set_updated_at()
returns trigger
language plpgsql
as $$
begin
  new.updated_at = now();
  return new;
end;
$$;

create or replace function private.ensure_library_entry_is_tv()
returns trigger
language plpgsql
as $$
declare
  entry_media_type public.media_type;
begin
  select m.media_type
  into entry_media_type
  from public.library_entries le
  join public.media m on m.id = le.media_id
  where le.id = new.library_entry_id;

  if entry_media_type is distinct from 'tv' then
    raise exception 'Season and episode progress is only valid for TV library entries.';
  end if;

  return new;
end;
$$;

create or replace function private.sync_season_progress_completion()
returns trigger
language plpgsql
as $$
begin
  new.is_completed := new.total_episode_count is not null
    and new.watched_episode_count >= new.total_episode_count;
  return new;
end;
$$;

create or replace function private.recompute_season_progress(
  p_library_entry_id uuid,
  p_season_number integer
)
returns void
language plpgsql
as $$
declare
  total_rows integer;
  watched_rows integer;
  last_episode integer;
  first_watch timestamptz;
  last_watch timestamptz;
  preserved_total integer;
begin
  if p_library_entry_id is null or p_season_number is null then
    return;
  end if;

  select count(*),
         count(*) filter (where watched),
         max(episode_number) filter (where watched),
         min(first_watched_at) filter (where watched),
         max(last_watched_at) filter (where watched)
  into total_rows, watched_rows, last_episode, first_watch, last_watch
  from public.episode_progress
  where library_entry_id = p_library_entry_id
    and season_number = p_season_number;

  if total_rows = 0 then
    delete from public.season_progress
    where library_entry_id = p_library_entry_id
      and season_number = p_season_number;
    return;
  end if;

  select total_episode_count
  into preserved_total
  from public.season_progress
  where library_entry_id = p_library_entry_id
    and season_number = p_season_number;

  insert into public.season_progress (
    library_entry_id,
    season_number,
    watched_episode_count,
    total_episode_count,
    is_completed,
    last_watched_episode_number,
    first_watched_at,
    last_watched_at
  )
  values (
    p_library_entry_id,
    p_season_number,
    watched_rows,
    preserved_total,
    preserved_total is not null and watched_rows >= preserved_total,
    last_episode,
    first_watch,
    last_watch
  )
  on conflict (library_entry_id, season_number)
  do update set
    watched_episode_count = excluded.watched_episode_count,
    total_episode_count = coalesce(public.season_progress.total_episode_count, excluded.total_episode_count),
    is_completed = coalesce(public.season_progress.total_episode_count, excluded.total_episode_count) is not null
      and excluded.watched_episode_count >= coalesce(public.season_progress.total_episode_count, excluded.total_episode_count),
    last_watched_episode_number = excluded.last_watched_episode_number,
    first_watched_at = excluded.first_watched_at,
    last_watched_at = excluded.last_watched_at,
    updated_at = now();
end;
$$;

create or replace function private.refresh_season_progress()
returns trigger
language plpgsql
as $$
begin
  if tg_op = 'DELETE' then
    perform private.recompute_season_progress(old.library_entry_id, old.season_number);
    return old;
  end if;

  if tg_op = 'UPDATE' and (
    old.library_entry_id is distinct from new.library_entry_id
    or old.season_number is distinct from new.season_number
  ) then
    perform private.recompute_season_progress(old.library_entry_id, old.season_number);
  end if;

  perform private.recompute_season_progress(new.library_entry_id, new.season_number);
  return new;
end;
$$;

create or replace function private.validate_activity_event_context()
returns trigger
language plpgsql
as $$
declare
  event_media_type public.media_type;
begin
  if (new.review_id is not null and new.post_id is not null) then
    raise exception 'Activity events can reference at most one source object.';
  end if;

  if new.season_number is not null then
    if new.media_id is not null then
      select media_type into event_media_type
      from public.media
      where id = new.media_id;
    elsif new.library_entry_id is not null then
      select m.media_type
      into event_media_type
      from public.library_entries le
      join public.media m on m.id = le.media_id
      where le.id = new.library_entry_id;
    else
      raise exception 'Episode activity requires a media or library entry reference.';
    end if;

    if event_media_type is distinct from 'tv' then
      raise exception 'Season and episode activity is only valid for TV media.';
    end if;
  end if;

  return new;
end;
$$;

create or replace function private.validate_comment_reply_depth()
returns trigger
language plpgsql
as $$
declare
  parent_record public.comments%rowtype;
begin
  if new.parent_comment_id is null then
    new.reply_to_user_id := null;
    return new;
  end if;

  select *
  into parent_record
  from public.comments
  where id = new.parent_comment_id;

  if not found then
    raise exception 'Parent comment does not exist.';
  end if;

  if parent_record.parent_comment_id is not null then
    raise exception 'Comments only support one reply level.';
  end if;

  if parent_record.target_type is distinct from new.target_type
     or parent_record.post_id is distinct from new.post_id
     or parent_record.review_id is distinct from new.review_id
     or parent_record.activity_event_id is distinct from new.activity_event_id then
    raise exception 'Replies must target the same content as their parent comment.';
  end if;

  if new.reply_to_user_id is null then
    new.reply_to_user_id := parent_record.author_id;
  end if;

  return new;
end;
$$;

create trigger users_set_updated_at
before update on public.users
for each row execute function private.set_updated_at();

create trigger user_credentials_set_updated_at
before update on private.user_credentials
for each row execute function private.set_updated_at();

create trigger media_set_updated_at
before update on public.media
for each row execute function private.set_updated_at();

create trigger tags_set_updated_at
before update on public.tags
for each row execute function private.set_updated_at();

create trigger library_entries_set_updated_at
before update on public.library_entries
for each row execute function private.set_updated_at();

create trigger episode_progress_set_updated_at
before update on public.episode_progress
for each row execute function private.set_updated_at();

create trigger season_progress_set_updated_at
before update on public.season_progress
for each row execute function private.set_updated_at();

create trigger reviews_set_updated_at
before update on public.reviews
for each row execute function private.set_updated_at();

create trigger posts_set_updated_at
before update on public.posts
for each row execute function private.set_updated_at();

create trigger comments_set_updated_at
before update on public.comments
for each row execute function private.set_updated_at();

create trigger episode_progress_tv_only
before insert or update on public.episode_progress
for each row execute function private.ensure_library_entry_is_tv();

create trigger season_progress_tv_only
before insert or update on public.season_progress
for each row execute function private.ensure_library_entry_is_tv();

create trigger season_progress_sync_completion
before insert or update on public.season_progress
for each row execute function private.sync_season_progress_completion();

create trigger episode_progress_refresh_season_progress
after insert or update or delete on public.episode_progress
for each row execute function private.refresh_season_progress();

create trigger activity_events_validate_context
before insert or update on public.activity_events
for each row execute function private.validate_activity_event_context();

create trigger comments_validate_reply_depth
before insert or update on public.comments
for each row execute function private.validate_comment_reply_depth();

create or replace view public.profile_stats_v
with (security_invoker = true)
as
select
  u.id,
  u.handle,
  u.display_name,
  u.bio,
  u.avatar_url,
  u.banner_url,
  u.created_at,
  u.updated_at,
  coalesce(followers.followers_count, 0)::bigint as followers_count,
  coalesce(following.following_count, 0)::bigint as following_count,
  coalesce(library.library_count, 0)::bigint as library_count,
  coalesce(library.watching_count, 0)::bigint as watching_count,
  coalesce(library.completed_count, 0)::bigint as completed_count,
  coalesce(library.planning_count, 0)::bigint as planning_count,
  coalesce(library.paused_count, 0)::bigint as paused_count,
  coalesce(library.dropped_count, 0)::bigint as dropped_count,
  coalesce(reviews.review_count, 0)::bigint as review_count,
  coalesce(posts.post_count, 0)::bigint as post_count
from public.users u
left join (
  select followee_id, count(*) as followers_count
  from public.follows
  group by followee_id
) followers on followers.followee_id = u.id
left join (
  select follower_id, count(*) as following_count
  from public.follows
  group by follower_id
) following on following.follower_id = u.id
left join (
  select
    user_id,
    count(*) as library_count,
    count(*) filter (where status = 'watching') as watching_count,
    count(*) filter (where status = 'completed') as completed_count,
    count(*) filter (where status = 'planning') as planning_count,
    count(*) filter (where status = 'paused') as paused_count,
    count(*) filter (where status = 'dropped') as dropped_count
  from public.library_entries
  group by user_id
) library on library.user_id = u.id
left join (
  select user_id, count(*) as review_count
  from public.reviews
  group by user_id
) reviews on reviews.user_id = u.id
left join (
  select user_id, count(*) as post_count
  from public.posts
  where deleted_at is null
  group by user_id
) posts on posts.user_id = u.id;

create or replace view public.feed_items_v
with (security_invoker = true)
as
select
  p.id as feed_item_id,
  'post'::text as feed_item_type,
  p.user_id as actor_id,
  p.media_id,
  p.id as post_id,
  null::uuid as activity_event_id,
  p.body,
  null::public.activity_type as activity_type,
  null::integer as season_number,
  null::integer as episode_number,
  '{}'::jsonb as metadata,
  p.created_at
from public.posts p
where p.deleted_at is null

union all

select
  ae.id as feed_item_id,
  'activity_event'::text as feed_item_type,
  ae.actor_id,
  ae.media_id,
  ae.post_id,
  ae.id as activity_event_id,
  null::text as body,
  ae.activity_type,
  ae.season_number,
  ae.episode_number,
  ae.metadata,
  ae.created_at
from public.activity_events ae
where not (ae.activity_type = 'post_created' and ae.post_id is not null);

alter table public.users enable row level security;
alter table public.media enable row level security;
alter table public.tags enable row level security;
alter table public.media_tags enable row level security;
alter table public.library_entries enable row level security;
alter table public.episode_progress enable row level security;
alter table public.season_progress enable row level security;
alter table public.reviews enable row level security;
alter table public.posts enable row level security;
alter table public.follows enable row level security;
alter table public.activity_events enable row level security;
alter table public.comments enable row level security;
alter table public.reactions enable row level security;

revoke all on schema private from public;
revoke all on schema private from anon;
revoke all on schema private from authenticated;
revoke all on all tables in schema private from anon;
revoke all on all tables in schema private from authenticated;
revoke all on all tables in schema public from anon;
revoke all on all tables in schema public from authenticated;

create index if not exists activity_events_library_entry_id_idx
  on public.activity_events (library_entry_id)
  where library_entry_id is not null;

create index if not exists activity_events_post_id_idx
  on public.activity_events (post_id)
  where post_id is not null;

create index if not exists activity_events_review_id_idx
  on public.activity_events (review_id)
  where review_id is not null;

create index if not exists comments_parent_comment_id_idx
  on public.comments (parent_comment_id)
  where parent_comment_id is not null;

create index if not exists comments_reply_to_user_id_idx
  on public.comments (reply_to_user_id)
  where reply_to_user_id is not null;

create index if not exists reviews_media_id_idx
  on public.reviews (media_id);

create index if not exists user_sessions_user_id_idx
  on private.user_sessions (user_id);

create index if not exists user_sessions_expires_at_idx
  on private.user_sessions (expires_at);

create index if not exists user_sessions_active_lookup_idx
  on private.user_sessions (token_hash, expires_at)
  where revoked_at is null;

create index if not exists user_credentials_locked_until_idx
  on private.user_credentials (locked_until)
  where locked_until is not null;

create or replace function private.set_updated_at()
returns trigger
language plpgsql
set search_path = ''
as $$
begin
  new.updated_at = now();
  return new;
end;
$$;

create or replace function private.ensure_library_entry_is_tv()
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

  if entry_media_type is distinct from 'tv' then
    raise exception 'Season and episode progress is only valid for TV library entries.';
  end if;

  return new;
end;
$$;

create or replace function private.sync_season_progress_completion()
returns trigger
language plpgsql
set search_path = ''
as $$
begin
  new.is_completed := new.total_episode_count is not null
    and new.watched_episode_count >= new.total_episode_count;
  return new;
end;
$$;

create or replace function private.recompute_season_progress(
  p_library_entry_id uuid,
  p_season_number integer
)
returns void
language plpgsql
set search_path = ''
as $$
declare
  total_rows integer;
  watched_rows integer;
  last_episode integer;
  first_watch timestamptz;
  last_watch timestamptz;
  preserved_total integer;
begin
  if p_library_entry_id is null or p_season_number is null then
    return;
  end if;

  select count(*),
         count(*) filter (where watched),
         max(episode_number) filter (where watched),
         min(first_watched_at) filter (where watched),
         max(last_watched_at) filter (where watched)
  into total_rows, watched_rows, last_episode, first_watch, last_watch
  from public.episode_progress
  where library_entry_id = p_library_entry_id
    and season_number = p_season_number;

  if total_rows = 0 then
    delete from public.season_progress
    where library_entry_id = p_library_entry_id
      and season_number = p_season_number;
    return;
  end if;

  select total_episode_count
  into preserved_total
  from public.season_progress
  where library_entry_id = p_library_entry_id
    and season_number = p_season_number;

  insert into public.season_progress (
    library_entry_id,
    season_number,
    watched_episode_count,
    total_episode_count,
    is_completed,
    last_watched_episode_number,
    first_watched_at,
    last_watched_at
  )
  values (
    p_library_entry_id,
    p_season_number,
    watched_rows,
    preserved_total,
    preserved_total is not null and watched_rows >= preserved_total,
    last_episode,
    first_watch,
    last_watch
  )
  on conflict (library_entry_id, season_number)
  do update set
    watched_episode_count = excluded.watched_episode_count,
    total_episode_count = coalesce(public.season_progress.total_episode_count, excluded.total_episode_count),
    is_completed = coalesce(public.season_progress.total_episode_count, excluded.total_episode_count) is not null
      and excluded.watched_episode_count >= coalesce(public.season_progress.total_episode_count, excluded.total_episode_count),
    last_watched_episode_number = excluded.last_watched_episode_number,
    first_watched_at = excluded.first_watched_at,
    last_watched_at = excluded.last_watched_at,
    updated_at = now();
end;
$$;

create or replace function private.refresh_season_progress()
returns trigger
language plpgsql
set search_path = ''
as $$
begin
  if tg_op = 'DELETE' then
    perform private.recompute_season_progress(old.library_entry_id, old.season_number);
    return old;
  end if;

  if tg_op = 'UPDATE' and (
    old.library_entry_id is distinct from new.library_entry_id
    or old.season_number is distinct from new.season_number
  ) then
    perform private.recompute_season_progress(old.library_entry_id, old.season_number);
  end if;

  perform private.recompute_season_progress(new.library_entry_id, new.season_number);
  return new;
end;
$$;

create or replace function private.validate_activity_event_context()
returns trigger
language plpgsql
set search_path = ''
as $$
declare
  event_media_type public.media_type;
begin
  if (new.review_id is not null and new.post_id is not null) then
    raise exception 'Activity events can reference at most one source object.';
  end if;

  if new.season_number is not null then
    if new.media_id is not null then
      select media_type into event_media_type
      from public.media
      where id = new.media_id;
    elsif new.library_entry_id is not null then
      select m.media_type
      into event_media_type
      from public.library_entries le
      join public.media m on m.id = le.media_id
      where le.id = new.library_entry_id;
    else
      raise exception 'Episode activity requires a media or library entry reference.';
    end if;

    if event_media_type is distinct from 'tv' then
      raise exception 'Season and episode activity is only valid for TV media.';
    end if;
  end if;

  return new;
end;
$$;

create or replace function private.validate_comment_reply_depth()
returns trigger
language plpgsql
set search_path = ''
as $$
declare
  parent_record public.comments%rowtype;
begin
  if new.parent_comment_id is null then
    new.reply_to_user_id := null;
    return new;
  end if;

  select *
  into parent_record
  from public.comments
  where id = new.parent_comment_id;

  if not found then
    raise exception 'Parent comment does not exist.';
  end if;

  if parent_record.parent_comment_id is not null then
    raise exception 'Comments only support one reply level.';
  end if;

  if parent_record.target_type is distinct from new.target_type
     or parent_record.post_id is distinct from new.post_id
     or parent_record.review_id is distinct from new.review_id
     or parent_record.activity_event_id is distinct from new.activity_event_id then
    raise exception 'Replies must target the same content as their parent comment.';
  end if;

  if new.reply_to_user_id is null then
    new.reply_to_user_id := parent_record.author_id;
  end if;

  return new;
end;
$$;
