-- Collapse `handle` and `display_name` into a single flexible `username` field.
-- New rules: 3-30 chars, letters / digits / underscore / dot / space, no
-- leading or trailing whitespace, no consecutive spaces. Uniqueness is
-- case-insensitive.

drop view if exists public.profile_stats_v;

alter table public.users
  drop constraint if exists users_handle_format,
  drop constraint if exists users_display_name_length;

drop index if exists public.users_handle_unique_idx;

alter table public.users
  drop column if exists handle;

alter table public.users
  rename column display_name to username;

alter table public.users
  add constraint users_username_format check (
    char_length(username) between 3 and 30
    and username ~ '^[A-Za-z0-9_. ]+$'
    and username = btrim(username)
    and username !~ '  '
  );

create unique index users_username_lower_unique_idx on public.users (lower(username));

create or replace view public.profile_stats_v
with (security_invoker = true)
as
select
  u.id,
  u.username,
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
