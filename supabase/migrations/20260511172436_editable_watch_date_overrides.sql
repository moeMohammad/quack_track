alter table public.season_progress
  add column if not exists started_at_override timestamptz,
  add column if not exists completed_at_override timestamptz;

do $$
begin
  if not exists (
    select 1
    from pg_constraint
    where conname = 'season_progress_completed_override_not_before_started_override'
      and conrelid = 'public.season_progress'::regclass
  ) then
    alter table public.season_progress
      add constraint season_progress_completed_override_not_before_started_override
      check (
        completed_at_override is null
        or started_at_override is null
        or completed_at_override >= started_at_override
      );
  end if;
end $$;
