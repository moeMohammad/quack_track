-- Stores a representative runtime (in minutes) per media row so the
-- profile "Days Watched" stat can be computed without hitting TMDB per
-- show. For movies this is the movie's runtime; for TV this is the
-- canonical episode run time pulled from TMDB's `episode_run_time`
-- array. Populated by MediaCatalogService when a title is first
-- resolved.

alter table public.media
  add column if not exists runtime_minutes integer;
