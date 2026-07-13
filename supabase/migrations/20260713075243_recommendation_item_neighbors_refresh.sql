-- Refresh job for recommendation_item_neighbors (hybrid_v1 collaborative leg).
--
-- Computes item-to-item co-occurrence similarity from positively engaged
-- library entries (completed, favorited, or scored >= 7), keeping the top 50
-- neighbors per seed with at least 2 co-users. Similarity is the cosine of
-- the user sets: co_user_count / sqrt(seed_users * candidate_users).
--
-- Scheduled nightly via pg_cron when available; also callable on demand by
-- the backend through the admin API.

create or replace function public.refresh_recommendation_item_neighbors()
returns integer
language plpgsql
security definer
set search_path = ''
as $$
declare
  inserted_count integer;
begin
  delete from public.recommendation_item_neighbors;

  insert into public.recommendation_item_neighbors
    (seed_media_id, candidate_media_id, similarity_score, co_user_count, algorithm_version, refreshed_at)
  with positive as (
    -- Cap per-user contributions so a single power user cannot dominate pair
    -- generation (and to bound the quadratic join).
    select user_id, media_id
    from (
      select le.user_id,
        le.media_id,
        row_number() over (partition by le.user_id order by le.updated_at desc) as recency_rank
      from public.library_entries le
      join public.media m on m.id = le.media_id
      where m.media_variant = 'main'::public.media_variant
        and coalesce(m.is_adult, false) = false
        and (
          le.status = 'completed'::public.library_status
          or le.is_favorite = true
          or le.score >= 7
        )
    ) ranked
    where recency_rank <= 500
  ),
  item_users as (
    select media_id, count(*)::float8 as user_count
    from positive
    group by media_id
  ),
  pairs as (
    select a.media_id as seed_media_id,
      b.media_id as candidate_media_id,
      count(*)::integer as co_user_count
    from positive a
    join positive b on b.user_id = a.user_id and b.media_id <> a.media_id
    group by a.media_id, b.media_id
    having count(*) >= 2
  ),
  scored as (
    select p.seed_media_id,
      p.candidate_media_id,
      p.co_user_count,
      least(1.0, p.co_user_count / sqrt(seed_users.user_count * candidate_users.user_count)) as similarity_score,
      row_number() over (
        partition by p.seed_media_id
        order by p.co_user_count / sqrt(seed_users.user_count * candidate_users.user_count) desc,
          p.co_user_count desc,
          p.candidate_media_id
      ) as neighbor_rank
    from pairs p
    join item_users seed_users on seed_users.media_id = p.seed_media_id
    join item_users candidate_users on candidate_users.media_id = p.candidate_media_id
  )
  select seed_media_id,
    candidate_media_id,
    round(similarity_score::numeric, 6),
    co_user_count,
    'hybrid_v1_item_knn',
    now()
  from scored
  where neighbor_rank <= 50;

  get diagnostics inserted_count = row_count;
  return inserted_count;
end;
$$;

-- Security definer function that rewrites a whole table: restrict execution
-- to the backend role (and the owner, who runs the cron job).
revoke all on function public.refresh_recommendation_item_neighbors() from public;
grant execute on function public.refresh_recommendation_item_neighbors() to quacktrack_app;

do $$
begin
  if exists (select 1 from pg_available_extensions where name = 'pg_cron') then
    create extension if not exists pg_cron;
    perform cron.schedule(
      'refresh-recommendation-item-neighbors',
      '30 3 * * *',
      'select public.refresh_recommendation_item_neighbors()'
    );
  else
    raise notice 'pg_cron unavailable; skipping recommendation neighbors schedule';
  end if;
exception
  when insufficient_privilege then
    raise notice 'pg_cron scheduling skipped: %', sqlerrm;
end $$;
