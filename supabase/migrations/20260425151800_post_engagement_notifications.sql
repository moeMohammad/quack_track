do $$
begin
  create type public.notification_type as enum (
    'post_liked',
    'post_commented',
    'comment_replied'
  );
exception
  when duplicate_object then null;
end $$;

create table if not exists public.notifications (
  id uuid primary key default gen_random_uuid(),
  recipient_id uuid not null references public.users (id) on delete cascade,
  actor_id uuid not null references public.users (id) on delete cascade,
  notification_type public.notification_type not null,
  post_id uuid not null references public.posts (id) on delete cascade,
  comment_id uuid references public.comments (id) on delete cascade,
  preview text,
  read_at timestamptz,
  created_at timestamptz not null default now(),
  constraint notifications_no_self check (recipient_id <> actor_id),
  constraint notifications_comment_target check (
    (notification_type = 'post_liked' and comment_id is null)
    or (notification_type in ('post_commented', 'comment_replied') and comment_id is not null)
  ),
  constraint notifications_preview_length check (preview is null or char_length(preview) <= 160)
);

create index if not exists notifications_recipient_created_at_idx
  on public.notifications (recipient_id, created_at desc);

create index if not exists notifications_recipient_unread_idx
  on public.notifications (recipient_id, created_at desc)
  where read_at is null;

create index if not exists notifications_post_id_idx
  on public.notifications (post_id);

create index if not exists notifications_comment_id_idx
  on public.notifications (comment_id)
  where comment_id is not null;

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

  if parent_record.target_type is distinct from new.target_type
     or parent_record.post_id is distinct from new.post_id
     or parent_record.review_id is distinct from new.review_id
     or parent_record.activity_event_id is distinct from new.activity_event_id then
    raise exception 'Replies must target the same content as their parent comment.';
  end if;

  new.reply_to_user_id := parent_record.author_id;
  return new;
end;
$$;

alter table public.comments enable row level security;
alter table public.reactions enable row level security;
alter table public.notifications enable row level security;

grant select, insert on public.comments to authenticated;
grant select on public.comments to anon;

grant select, insert, delete on public.reactions to authenticated;
grant select on public.reactions to anon;

grant select, update on public.notifications to authenticated;

drop policy if exists "comments_select_post_visible" on public.comments;
create policy "comments_select_post_visible"
on public.comments
for select
to anon, authenticated
using (
  target_type = 'post'
  and exists (
    select 1
    from public.posts p
    where p.id = comments.post_id
      and p.deleted_at is null
  )
);

drop policy if exists "comments_insert_own_post" on public.comments;
create policy "comments_insert_own_post"
on public.comments
for insert
to authenticated
with check (
  (select auth.uid()) is not null
  and (select auth.uid()) = author_id
  and target_type = 'post'
  and post_id is not null
);

drop policy if exists "reactions_select_post_visible" on public.reactions;
create policy "reactions_select_post_visible"
on public.reactions
for select
to anon, authenticated
using (
  target_type = 'post'
  and exists (
    select 1
    from public.posts p
    where p.id = reactions.post_id
      and p.deleted_at is null
  )
);

drop policy if exists "reactions_insert_own_post_like" on public.reactions;
create policy "reactions_insert_own_post_like"
on public.reactions
for insert
to authenticated
with check (
  (select auth.uid()) is not null
  and (select auth.uid()) = user_id
  and target_type = 'post'
  and post_id is not null
  and reaction_type = 'like'
);

drop policy if exists "reactions_delete_own_post_like" on public.reactions;
create policy "reactions_delete_own_post_like"
on public.reactions
for delete
to authenticated
using (
  (select auth.uid()) is not null
  and (select auth.uid()) = user_id
  and target_type = 'post'
  and post_id is not null
  and reaction_type = 'like'
);

drop policy if exists "notifications_select_own" on public.notifications;
create policy "notifications_select_own"
on public.notifications
for select
to authenticated
using (
  (select auth.uid()) is not null
  and (select auth.uid()) = recipient_id
);

drop policy if exists "notifications_update_own_read_state" on public.notifications;
create policy "notifications_update_own_read_state"
on public.notifications
for update
to authenticated
using (
  (select auth.uid()) is not null
  and (select auth.uid()) = recipient_id
)
with check (
  (select auth.uid()) is not null
  and (select auth.uid()) = recipient_id
);
