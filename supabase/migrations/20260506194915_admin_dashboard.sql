create schema if not exists private;

do $$
begin
  create type public.announcement_status as enum ('draft', 'scheduled', 'published', 'unpublished');
exception
  when duplicate_object then null;
end $$;

create table if not exists public.announcements (
  id uuid primary key default gen_random_uuid(),
  title text not null,
  body text not null,
  placements text[] not null default array['home', 'social']::text[],
  status public.announcement_status not null default 'draft'::public.announcement_status,
  starts_at timestamptz,
  expires_at timestamptz,
  published_at timestamptz,
  unpublished_at timestamptz,
  created_by uuid references public.users (id) on delete set null,
  updated_by uuid references public.users (id) on delete set null,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint announcements_title_length check (char_length(btrim(title)) between 1 and 120),
  constraint announcements_body_length check (char_length(btrim(body)) between 1 and 3000),
  constraint announcements_placements_not_empty check (array_length(placements, 1) > 0),
  constraint announcements_placements_allowed check (placements <@ array['home', 'social']::text[]),
  constraint announcements_schedule_order check (expires_at is null or starts_at is null or expires_at > starts_at)
);

create index if not exists announcements_status_schedule_idx
  on public.announcements (status, starts_at, expires_at);

create index if not exists announcements_placements_idx
  on public.announcements using gin (placements);

create index if not exists announcements_updated_at_idx
  on public.announcements (updated_at desc);

drop trigger if exists announcements_set_updated_at on public.announcements;
create trigger announcements_set_updated_at
before update on public.announcements
for each row execute function private.set_updated_at();

alter table public.announcements enable row level security;
revoke all on table public.announcements from anon, authenticated;

create table if not exists private.admin_audit_log (
  id uuid primary key default gen_random_uuid(),
  actor_id uuid references public.users (id) on delete set null,
  actor_role text not null,
  action_type text not null,
  target_type text not null,
  target_id uuid,
  reason text,
  metadata jsonb not null default '{}'::jsonb,
  ip_address text,
  user_agent text,
  created_at timestamptz not null default now(),
  constraint admin_audit_log_actor_role_check check (actor_role in ('admin', 'owner')),
  constraint admin_audit_log_reason_length check (
    reason is null or char_length(btrim(reason)) between 1 and 1000
  )
);

create index if not exists admin_audit_log_created_at_idx
  on private.admin_audit_log (created_at desc);

create index if not exists admin_audit_log_actor_idx
  on private.admin_audit_log (actor_id, created_at desc)
  where actor_id is not null;

create index if not exists admin_audit_log_target_idx
  on private.admin_audit_log (target_type, target_id, created_at desc)
  where target_id is not null;

revoke all on table private.admin_audit_log from anon, authenticated;

alter table private.reports
  add column if not exists comment_id uuid references public.comments (id) on delete cascade;

alter table private.reports
  drop constraint if exists reports_target_type_check,
  drop constraint if exists reports_target_match;

alter table private.reports
  add constraint reports_target_type_check check (target_type in ('post', 'review', 'comment', 'user')),
  add constraint reports_target_match check (
    (
      target_type = 'post'
      and post_id is not null
      and review_id is null
      and comment_id is null
      and reported_user_id is null
    )
    or (
      target_type = 'review'
      and review_id is not null
      and post_id is null
      and comment_id is null
      and reported_user_id is null
    )
    or (
      target_type = 'comment'
      and comment_id is not null
      and post_id is null
      and review_id is null
      and reported_user_id is null
    )
    or (
      target_type = 'user'
      and reported_user_id is not null
      and post_id is null
      and review_id is null
      and comment_id is null
    )
  );

create index if not exists reports_comment_id_idx
  on private.reports (comment_id)
  where comment_id is not null;

create unique index if not exists reports_open_comment_reporter_unique_idx
  on private.reports (reporter_id, comment_id)
  where status = 'open' and comment_id is not null;

alter table public.comments
  add column if not exists deleted_at timestamptz,
  add column if not exists deleted_by uuid references public.users (id) on delete set null,
  add column if not exists deletion_reason text;

alter table public.comments
  drop constraint if exists comments_deletion_reason_required,
  drop constraint if exists comments_deletion_metadata_matches_deleted_state;

alter table public.comments
  add constraint comments_deletion_reason_required
  check (
    deleted_at is null
    or (
      deleted_by = author_id
      and deletion_reason is null
    )
    or (
      deletion_reason is not null
      and char_length(btrim(deletion_reason)) between 1 and 1000
    )
  ),
  add constraint comments_deletion_metadata_matches_deleted_state
  check (
    deleted_at is not null
    or (
      deleted_by is null
      and deletion_reason is null
    )
  );

create index if not exists comments_deleted_by_idx
  on public.comments (deleted_by)
  where deleted_by is not null;

drop policy if exists "comments_select_post_visible" on public.comments;
create policy "comments_select_post_visible"
on public.comments
for select
to anon, authenticated
using (
  target_type = 'post'
  and deleted_at is null
  and exists (
    select 1
    from public.posts p
    where p.id = comments.post_id
      and p.deleted_at is null
  )
);

alter table public.library_entries
  add column if not exists favorited_at timestamptz;

update public.library_entries
set favorited_at = coalesce(favorited_at, updated_at, now())
where is_favorite = true
  and favorited_at is null;

update public.library_entries
set favorited_at = null
where is_favorite = false
  and favorited_at is not null;

create index if not exists library_entries_favorited_at_idx
  on public.library_entries (favorited_at desc)
  where favorited_at is not null;

alter table private.moderation_warnings
  add column if not exists source_comment_id uuid references public.comments (id) on delete set null;

alter table private.moderation_warnings
  drop constraint if exists moderation_warnings_source_type_check,
  drop constraint if exists moderation_warnings_source_match;

alter table private.moderation_warnings
  add constraint moderation_warnings_source_type_check check (source_type in ('post', 'review', 'comment', 'user')),
  add constraint moderation_warnings_source_match check (
    (
      source_type = 'post'
      and source_post_id is not null
      and source_review_id is null
      and source_comment_id is null
    )
    or (
      source_type = 'review'
      and source_review_id is not null
      and source_post_id is null
      and source_comment_id is null
    )
    or (
      source_type = 'comment'
      and source_comment_id is not null
      and source_post_id is null
      and source_review_id is null
    )
    or (
      source_type = 'user'
      and source_post_id is null
      and source_review_id is null
      and source_comment_id is null
    )
  );

create index if not exists moderation_warnings_source_comment_id_idx
  on private.moderation_warnings (source_comment_id)
  where source_comment_id is not null;

do $$
begin
  alter type public.notification_type add value if not exists 'account_warning';
  alter type public.notification_type add value if not exists 'account_suspended';
  alter type public.notification_type add value if not exists 'account_banned';
  alter type public.notification_type add value if not exists 'account_reinstated';
end $$;

alter table public.notifications
  drop constraint if exists notifications_target_match;

alter table public.notifications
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
    or (
      notification_type::text in (
        'account_warning',
        'account_suspended',
        'account_banned',
        'account_reinstated'
      )
      and actor_id is null
      and post_id is null
      and review_id is null
      and comment_id is null
      and preview is not null
    )
  );
