-- Additive FK, covering, composite, and partial performance indexes,
-- plus missing quacktrack_app RLS policy on private.calendar_feeds.

create index if not exists reactions_user_id_created_at_idx
  on public.reactions (user_id, created_at);

create index if not exists reviews_user_id_created_at_idx
  on public.reviews (user_id, created_at);

create index if not exists media_main_non_adult_genres_gin_idx
  on public.media using gin (genres)
  where media_variant = 'main'::public.media_variant
    and is_adult = false;

create index if not exists media_main_non_adult_catalog_rank_idx
  on public.media (
    coalesce(vote_count, 0) desc,
    coalesce(rating_10, 0) desc,
    updated_at desc,
    id desc
  )
  where media_variant = 'main'::public.media_variant
    and is_adult = false;

create index if not exists library_entries_user_updated_at_idx
  on public.library_entries (user_id, updated_at desc);

create index if not exists library_entries_media_score_idx
  on public.library_entries (media_id)
  include (score)
  where score is not null;

create index if not exists episode_progress_entry_watched_desc_idx
  on public.episode_progress (library_entry_id, season_number desc, episode_number desc)
  where watched = true;

create index if not exists posts_active_user_created_id_idx
  on public.posts (user_id, created_at desc, id desc)
  where deleted_at is null;

create index if not exists comments_post_active_created_id_idx
  on public.comments (post_id, created_at desc, id desc)
  where post_id is not null and deleted_at is null;

create index if not exists notifications_recipient_created_id_idx
  on public.notifications (recipient_id, created_at desc, id desc);

create index if not exists user_sessions_revoked_at_idx
  on private.user_sessions (revoked_at)
  where revoked_at is not null;

create index if not exists admin_audit_log_action_created_id_idx
  on private.admin_audit_log (action_type, created_at desc, id desc);

create index if not exists users_staff_role_idx
  on public.users (role)
  where role <> 'user'::public.user_role;

create index if not exists users_restricted_status_idx
  on public.users (account_status)
  where account_status <> 'active'::public.account_status;

revoke all on table private.calendar_feeds from public, anon, authenticated;
grant select, insert, update, delete on table private.calendar_feeds to quacktrack_app;

do $$
begin
  if not exists (
    select 1 from pg_policies
    where schemaname = 'private'
      and tablename = 'calendar_feeds'
      and policyname = 'calendar_feeds_quacktrack_app_all'
  ) then
    create policy calendar_feeds_quacktrack_app_all
    on private.calendar_feeds
    for all
    to quacktrack_app
    using (true)
    with check (true);
  end if;
end $$;
