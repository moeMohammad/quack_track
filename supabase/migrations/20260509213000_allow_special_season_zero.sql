-- TMDB stores special episodes under season 0.
-- Allow that season number anywhere users can track, rewatch, review, or post
-- episode activity, while preserving positive episode numbers.

alter table public.episode_progress
  drop constraint if exists episode_progress_season_positive,
  drop constraint if exists episode_progress_season_nonnegative;

alter table public.episode_progress
  add constraint episode_progress_season_nonnegative
  check (season_number >= 0);

alter table public.season_progress
  drop constraint if exists season_progress_season_positive,
  drop constraint if exists season_progress_season_nonnegative;

alter table public.season_progress
  add constraint season_progress_season_nonnegative
  check (season_number >= 0);

alter table public.activity_events
  drop constraint if exists activity_events_season_positive,
  drop constraint if exists activity_events_season_nonnegative;

alter table public.activity_events
  add constraint activity_events_season_nonnegative
  check (season_number is null or season_number >= 0);

alter table public.rewatch_passes
  drop constraint if exists rewatch_passes_season_positive,
  drop constraint if exists rewatch_passes_season_nonnegative;

alter table public.rewatch_passes
  add constraint rewatch_passes_season_nonnegative
  check (season_number is null or season_number >= 0);

alter table public.rewatch_episode_progress
  drop constraint if exists rewatch_episode_progress_season_positive,
  drop constraint if exists rewatch_episode_progress_season_nonnegative;

alter table public.rewatch_episode_progress
  add constraint rewatch_episode_progress_season_nonnegative
  check (season_number >= 0);

alter table public.reviews
  drop constraint if exists reviews_target_scope_check;

alter table public.reviews
  add constraint reviews_target_scope_check
  check (
    (target_type = 'media' and season_number is null and episode_number is null)
    or (target_type = 'season' and season_number >= 0 and episode_number is null)
    or (target_type = 'episode' and season_number >= 0 and episode_number > 0)
  );
