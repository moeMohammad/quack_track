create schema if not exists private;

alter table public.posts
  add column if not exists deleted_by uuid references public.users (id) on delete set null,
  add column if not exists deletion_reason text;

update public.posts
set deletion_reason = 'Deleted before moderation reasons were tracked'
where deleted_at is not null
  and deletion_reason is null;

alter table public.posts
  drop constraint if exists posts_deletion_reason_required,
  drop constraint if exists posts_deletion_metadata_matches_deleted_state;

alter table public.posts
  add constraint posts_deletion_reason_required
  check (
    deleted_at is null
    or (
      deletion_reason is not null
      and char_length(btrim(deletion_reason)) between 1 and 1000
    )
  ),
  add constraint posts_deletion_metadata_matches_deleted_state
  check (
    deleted_at is not null
    or (
      deleted_by is null
      and deletion_reason is null
    )
  );

create index if not exists posts_deleted_by_idx
  on public.posts (deleted_by)
  where deleted_by is not null;

alter table public.reviews
  add column if not exists deleted_at timestamptz,
  add column if not exists deleted_by uuid references public.users (id) on delete set null,
  add column if not exists deletion_reason text;

update public.reviews
set deletion_reason = 'Deleted before moderation reasons were tracked'
where deleted_at is not null
  and deletion_reason is null;

alter table public.reviews
  drop constraint if exists reviews_deletion_reason_required,
  drop constraint if exists reviews_deletion_metadata_matches_deleted_state;

alter table public.reviews
  add constraint reviews_deletion_reason_required
  check (
    deleted_at is null
    or (
      deletion_reason is not null
      and char_length(btrim(deletion_reason)) between 1 and 1000
    )
  ),
  add constraint reviews_deletion_metadata_matches_deleted_state
  check (
    deleted_at is not null
    or (
      deleted_by is null
      and deletion_reason is null
    )
  );

drop index if exists reviews_unique_user_target_idx;
create unique index reviews_unique_user_target_idx
  on public.reviews (
    user_id,
    media_id,
    target_type,
    coalesce(season_number, 0),
    coalesce(episode_number, 0)
  )
  where deleted_at is null;

drop index if exists reviews_media_target_active_created_idx;
create index reviews_media_target_active_created_idx
  on public.reviews (
    media_id,
    target_type,
    coalesce(season_number, 0),
    coalesce(episode_number, 0),
    created_at desc
  )
  where deleted_at is null;

create index if not exists reviews_deleted_by_idx
  on public.reviews (deleted_by)
  where deleted_by is not null;

create table if not exists private.reports (
  id uuid primary key default gen_random_uuid(),
  reporter_id uuid not null references public.users (id) on delete cascade,
  target_type text not null,
  post_id uuid references public.posts (id) on delete cascade,
  review_id uuid references public.reviews (id) on delete cascade,
  reported_user_id uuid references public.users (id) on delete cascade,
  reason text not null,
  status text not null default 'open',
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint reports_target_type_check check (target_type in ('post', 'review', 'user')),
  constraint reports_status_check check (status in ('open', 'reviewed', 'dismissed', 'actioned')),
  constraint reports_reason_length check (char_length(btrim(reason)) between 1 and 1000),
  constraint reports_target_match check (
    (
      target_type = 'post'
      and post_id is not null
      and review_id is null
      and reported_user_id is null
    )
    or (
      target_type = 'review'
      and review_id is not null
      and post_id is null
      and reported_user_id is null
    )
    or (
      target_type = 'user'
      and reported_user_id is not null
      and post_id is null
      and review_id is null
    )
  )
);

create index if not exists reports_reporter_id_idx
  on private.reports (reporter_id);

create index if not exists reports_status_created_at_idx
  on private.reports (status, created_at desc);

create index if not exists reports_post_id_idx
  on private.reports (post_id)
  where post_id is not null;

create index if not exists reports_review_id_idx
  on private.reports (review_id)
  where review_id is not null;

create index if not exists reports_reported_user_id_idx
  on private.reports (reported_user_id)
  where reported_user_id is not null;

create unique index if not exists reports_open_post_reporter_unique_idx
  on private.reports (reporter_id, post_id)
  where status = 'open' and post_id is not null;

create unique index if not exists reports_open_review_reporter_unique_idx
  on private.reports (reporter_id, review_id)
  where status = 'open' and review_id is not null;

create unique index if not exists reports_open_user_reporter_unique_idx
  on private.reports (reporter_id, reported_user_id)
  where status = 'open' and reported_user_id is not null;

drop trigger if exists reports_set_updated_at on private.reports;
create trigger reports_set_updated_at
before update on private.reports
for each row execute function private.set_updated_at();

revoke all on table private.reports from anon, authenticated;

create table if not exists private.moderation_warnings (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references public.users (id) on delete cascade,
  issued_by uuid references public.users (id) on delete set null,
  source_type text not null,
  source_post_id uuid references public.posts (id) on delete set null,
  source_review_id uuid references public.reviews (id) on delete set null,
  reason text not null,
  created_at timestamptz not null default now(),
  constraint moderation_warnings_source_type_check check (source_type in ('post', 'review')),
  constraint moderation_warnings_reason_length check (char_length(btrim(reason)) between 1 and 1000),
  constraint moderation_warnings_source_match check (
    (
      source_type = 'post'
      and source_post_id is not null
      and source_review_id is null
    )
    or (
      source_type = 'review'
      and source_review_id is not null
      and source_post_id is null
    )
  )
);

create index if not exists moderation_warnings_user_created_at_idx
  on private.moderation_warnings (user_id, created_at desc);

create index if not exists moderation_warnings_issued_by_idx
  on private.moderation_warnings (issued_by)
  where issued_by is not null;

create index if not exists moderation_warnings_source_post_id_idx
  on private.moderation_warnings (source_post_id)
  where source_post_id is not null;

create index if not exists moderation_warnings_source_review_id_idx
  on private.moderation_warnings (source_review_id)
  where source_review_id is not null;

revoke all on table private.moderation_warnings from anon, authenticated;

do $$
begin
  alter type public.notification_type add value if not exists 'post_deleted';
  alter type public.notification_type add value if not exists 'review_deleted';
end $$;

alter table public.notifications
  add column if not exists review_id uuid references public.reviews (id) on delete cascade;

alter table public.notifications
  alter column actor_id drop not null,
  alter column post_id drop not null;

alter table public.notifications
  drop constraint if exists notifications_no_self,
  drop constraint if exists notifications_comment_target,
  drop constraint if exists notifications_target_match;

alter table public.notifications
  add constraint notifications_no_self
  check (actor_id is null or recipient_id <> actor_id),
  add constraint notifications_target_match
  check (
    (
      notification_type::text = 'post_liked'
      and actor_id is not null
      and post_id is not null
      and comment_id is null
      and review_id is null
    )
    or (
      notification_type::text in ('post_commented', 'comment_replied')
      and actor_id is not null
      and post_id is not null
      and comment_id is not null
      and review_id is null
    )
    or (
      notification_type::text = 'post_deleted'
      and post_id is not null
      and comment_id is null
      and review_id is null
    )
    or (
      notification_type::text = 'review_deleted'
      and review_id is not null
      and post_id is null
      and comment_id is null
    )
  );

create index if not exists notifications_review_id_idx
  on public.notifications (review_id)
  where review_id is not null;

alter table public.users
  add column if not exists restriction_started_at timestamptz,
  add column if not exists restriction_actioned_by uuid references public.users (id) on delete set null,
  add column if not exists ban_delete_after timestamptz;

update public.users
set moderation_reason = null,
    suspended_until = null,
    restriction_started_at = null,
    restriction_actioned_by = null,
    ban_delete_after = null
where account_status = 'active'::public.account_status;

update public.users
set restriction_started_at = coalesce(restriction_started_at, updated_at, now())
where account_status <> 'active'::public.account_status;

update public.users
set ban_delete_after = coalesce(ban_delete_after, coalesce(restriction_started_at, now()) + interval '1 month'),
    suspended_until = null
where account_status = 'banned'::public.account_status;

alter table public.users
  drop constraint if exists users_moderation_reason_required_when_restricted,
  drop constraint if exists users_suspended_until_matches_account_status,
  drop constraint if exists users_restriction_metadata_matches_account_status;

alter table public.users
  add constraint users_moderation_reason_required_when_restricted
  check (
    (
      account_status = 'active'::public.account_status
      and moderation_reason is null
    )
    or (
      account_status <> 'active'::public.account_status
      and moderation_reason is not null
    )
  ),
  add constraint users_suspended_until_matches_account_status
  check (
    (
      account_status = 'suspended'::public.account_status
      and suspended_until is not null
      and ban_delete_after is null
    )
    or (
      account_status <> 'suspended'::public.account_status
      and suspended_until is null
    )
  ),
  add constraint users_restriction_metadata_matches_account_status
  check (
    (
      account_status = 'active'::public.account_status
      and restriction_started_at is null
      and restriction_actioned_by is null
      and ban_delete_after is null
      and moderation_reason is null
    )
    or (
      account_status = 'suspended'::public.account_status
      and restriction_started_at is not null
      and suspended_until is not null
      and ban_delete_after is null
      and moderation_reason is not null
    )
    or (
      account_status = 'banned'::public.account_status
      and restriction_started_at is not null
      and suspended_until is null
      and ban_delete_after is not null
      and moderation_reason is not null
    )
  );

create index if not exists users_restriction_actioned_by_idx
  on public.users (restriction_actioned_by)
  where restriction_actioned_by is not null;

create index if not exists users_ban_delete_after_idx
  on public.users (ban_delete_after)
  where account_status = 'banned'::public.account_status;
