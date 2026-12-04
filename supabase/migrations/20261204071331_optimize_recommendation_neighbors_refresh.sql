-- Optimize public.refresh_recommendation_item_neighbors():
-- - Transaction-scoped advisory lock prevents concurrent refresh races
-- - Computes undirected pairs (a.media_id < b.media_id) once before expanding
--   symmetric directed pairs (halves self-join and hash-aggregation work)
-- - Materializes the next neighbor set before diff-applying DELETE + UPSERT,
--   avoiding full-table delete-then-reinsert bloat and reducing lock duration.

create or replace function public.refresh_recommendation_item_neighbors()
returns integer
language plpgsql
security definer
set search_path = ''
as $$
declare
  active_count integer;
  refreshed_ts timestamptz := pg_catalog.now();
begin
  perform pg_catalog.pg_advisory_xact_lock(
    pg_catalog.hashtextextended('public.refresh_recommendation_item_neighbors', 0)
  );

  with positive as (
    select user_id, media_id
    from (
      select le.user_id,
        le.media_id,
        row_number() over (partition by le.user_id order by le.updated_at desc) as recency_rank
      from public.library_entries le
      join public.media m on m.id = le.media_id
      where m.media_variant = 'main'::public.media_variant
        and m.is_adult = false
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
  undirected_pairs as (
    select a.media_id as media_a,
      b.media_id as media_b,
      count(*)::integer as co_user_count
    from positive a
    join positive b on b.user_id = a.user_id and a.media_id < b.media_id
    group by a.media_id, b.media_id
    having count(*) >= 2
  ),
  directed_pairs as (
    select dir.seed_media_id,
      dir.candidate_media_id,
      up.co_user_count
    from undirected_pairs up
    cross join lateral (
      values
        (up.media_a, up.media_b),
        (up.media_b, up.media_a)
    ) as dir(seed_media_id, candidate_media_id)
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
    from directed_pairs p
    join item_users seed_users on seed_users.media_id = p.seed_media_id
    join item_users candidate_users on candidate_users.media_id = p.candidate_media_id
  ),
  next_neighbors as materialized (
    select seed_media_id,
      candidate_media_id,
      round(similarity_score::numeric, 6) as similarity_score,
      co_user_count,
      'hybrid_v1_item_knn'::text as algorithm_version
    from scored
    where neighbor_rank <= 50
  ),
  removed as (
    delete from public.recommendation_item_neighbors existing
    where not exists (
      select 1
      from next_neighbors nxt
      where nxt.seed_media_id = existing.seed_media_id
        and nxt.candidate_media_id = existing.candidate_media_id
    )
  ),
  upserted as (
    insert into public.recommendation_item_neighbors
      (seed_media_id, candidate_media_id, similarity_score, co_user_count, algorithm_version, refreshed_at)
    select seed_media_id,
      candidate_media_id,
      similarity_score,
      co_user_count,
      algorithm_version,
      refreshed_ts
    from next_neighbors
    on conflict (seed_media_id, candidate_media_id) do update
    set similarity_score = excluded.similarity_score,
        co_user_count = excluded.co_user_count,
        algorithm_version = excluded.algorithm_version,
        refreshed_at = excluded.refreshed_at
    where public.recommendation_item_neighbors.similarity_score is distinct from excluded.similarity_score
       or public.recommendation_item_neighbors.co_user_count is distinct from excluded.co_user_count
       or public.recommendation_item_neighbors.algorithm_version is distinct from excluded.algorithm_version
  )
  select count(*)::integer
  into active_count
  from next_neighbors;

  return active_count;
end;
$$;

revoke all on function public.refresh_recommendation_item_neighbors() from public, anon, authenticated;
grant execute on function public.refresh_recommendation_item_neighbors() to quacktrack_app;
