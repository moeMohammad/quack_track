-- Adds per-season status, score, and rewatches to season_progress so TV
-- shows can be tracked and rated on a per-season basis in addition to
-- the show-level library_entries row.

alter table public.season_progress
  add column if not exists status public.library_status,
  add column if not exists score numeric(3,1),
  add column if not exists rewatches integer not null default 0;

alter table public.season_progress
  drop constraint if exists season_progress_score_range;

alter table public.season_progress
  add constraint season_progress_score_range
  check (score is null or score between 0 and 10);

alter table public.season_progress
  drop constraint if exists season_progress_rewatches_nonnegative;

alter table public.season_progress
  add constraint season_progress_rewatches_nonnegative
  check (rewatches >= 0);
