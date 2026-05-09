create index if not exists posts_active_created_id_idx
  on public.posts (created_at desc, id desc)
  where deleted_at is null;

create index if not exists activity_events_created_id_idx
  on public.activity_events (created_at desc, id desc);

create index if not exists library_entries_user_status_last_interacted_idx
  on public.library_entries (user_id, status, last_interacted_at desc, id desc);

create index if not exists library_entries_user_last_interacted_idx
  on public.library_entries (user_id, last_interacted_at desc, id desc);

create index if not exists episode_progress_entry_season_watched_episode_idx
  on public.episode_progress (library_entry_id, season_number, watched, episode_number);

create index if not exists rewatch_episode_progress_pass_season_watched_episode_idx
  on public.rewatch_episode_progress (rewatch_pass_id, season_number, watched, episode_number);

create index if not exists reviews_media_target_active_updated_idx
  on public.reviews (
    media_id,
    target_type,
    coalesce(season_number, 0),
    coalesce(episode_number, 0),
    updated_at desc,
    id desc
  )
  where deleted_at is null;

create index if not exists reviews_user_active_updated_idx
  on public.reviews (user_id, updated_at desc, id desc)
  where deleted_at is null;

create index if not exists notifications_recipient_read_created_idx
  on public.notifications (recipient_id, read_at, created_at desc, id desc);
