alter type public.reaction_type add value if not exists 'upvote';
alter type public.reaction_type add value if not exists 'downvote';

alter table public.reviews
  alter column score drop not null;

alter table public.reviews
  add column if not exists target_type text not null default 'media',
  add column if not exists season_number integer,
  add column if not exists episode_number integer,
  add column if not exists sentiment text;

update public.reviews
set target_type = 'media'
where target_type is null;

alter table public.reviews
  drop constraint if exists reviews_unique_per_user_media,
  drop constraint if exists reviews_target_type_check,
  drop constraint if exists reviews_target_scope_check,
  drop constraint if exists reviews_sentiment_check;

alter table public.reviews
  add constraint reviews_target_type_check
  check (target_type in ('media', 'season', 'episode')),
  add constraint reviews_target_scope_check
  check (
    (target_type = 'media' and season_number is null and episode_number is null)
    or (target_type = 'season' and season_number > 0 and episode_number is null)
    or (target_type = 'episode' and season_number > 0 and episode_number > 0)
  ),
  add constraint reviews_sentiment_check
  check (sentiment is null or sentiment in ('bad', 'meh', 'good'));

drop index if exists reviews_unique_user_target_idx;
create unique index reviews_unique_user_target_idx
  on public.reviews (
    user_id,
    media_id,
    target_type,
    coalesce(season_number, 0),
    coalesce(episode_number, 0)
  );

create index if not exists reviews_media_target_created_idx
  on public.reviews (
    media_id,
    target_type,
    coalesce(season_number, 0),
    coalesce(episode_number, 0),
    created_at desc
  );

drop index if exists reactions_unique_review_vote_idx;
create unique index reactions_unique_review_vote_idx
  on public.reactions (user_id, review_id)
  where review_id is not null
    and target_type = 'review';

alter table public.reviews enable row level security;
alter table public.reactions enable row level security;

grant select on public.reviews to anon, authenticated;
grant insert, update, delete on public.reviews to authenticated;

grant select on public.reactions to anon, authenticated;
grant insert, delete on public.reactions to authenticated;

drop policy if exists "reviews_select_visible" on public.reviews;
create policy "reviews_select_visible"
on public.reviews
for select
to anon, authenticated
using (true);

drop policy if exists "reviews_insert_own" on public.reviews;
create policy "reviews_insert_own"
on public.reviews
for insert
to authenticated
with check (
  (select auth.uid()) is not null
  and (select auth.uid()) = user_id
);

drop policy if exists "reviews_update_own" on public.reviews;
create policy "reviews_update_own"
on public.reviews
for update
to authenticated
using (
  (select auth.uid()) is not null
  and (select auth.uid()) = user_id
)
with check (
  (select auth.uid()) is not null
  and (select auth.uid()) = user_id
);

drop policy if exists "reviews_delete_own" on public.reviews;
create policy "reviews_delete_own"
on public.reviews
for delete
to authenticated
using (
  (select auth.uid()) is not null
  and (select auth.uid()) = user_id
);

drop policy if exists "reactions_select_review_visible" on public.reactions;
create policy "reactions_select_review_visible"
on public.reactions
for select
to anon, authenticated
using (
  target_type = 'review'
  and review_id is not null
  and exists (
    select 1
    from public.reviews r
    where r.id = reactions.review_id
  )
);

drop policy if exists "reactions_insert_own_review_vote" on public.reactions;
create policy "reactions_insert_own_review_vote"
on public.reactions
for insert
to authenticated
with check (
  (select auth.uid()) is not null
  and (select auth.uid()) = user_id
  and target_type = 'review'
  and review_id is not null
  and reaction_type::text in ('upvote', 'downvote')
);

drop policy if exists "reactions_delete_own_review_vote" on public.reactions;
create policy "reactions_delete_own_review_vote"
on public.reactions
for delete
to authenticated
using (
  (select auth.uid()) is not null
  and (select auth.uid()) = user_id
  and target_type = 'review'
  and review_id is not null
  and reaction_type::text in ('upvote', 'downvote')
);
