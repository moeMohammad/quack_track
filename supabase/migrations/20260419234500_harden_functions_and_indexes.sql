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
