-- Replace the row-level episode_progress_refresh_season_progress trigger with
-- statement-level transition-table triggers so bulk episode upserts/deletes
-- recompute each affected (library_entry_id, season_number) once per statement
-- instead of O(E^2) per batch.

create or replace function private.refresh_season_progress_insert()
returns trigger
language plpgsql
set search_path = ''
as $$
declare
  affected record;
begin
  for affected in
    select distinct library_entry_id, season_number
    from new_rows
  loop
    perform private.recompute_season_progress(affected.library_entry_id, affected.season_number);
  end loop;
  return null;
end;
$$;

create or replace function private.refresh_season_progress_update()
returns trigger
language plpgsql
set search_path = ''
as $$
declare
  affected record;
begin
  for affected in
    select library_entry_id, season_number from old_rows
    union
    select library_entry_id, season_number from new_rows
  loop
    perform private.recompute_season_progress(affected.library_entry_id, affected.season_number);
  end loop;
  return null;
end;
$$;

create or replace function private.refresh_season_progress_delete()
returns trigger
language plpgsql
set search_path = ''
as $$
declare
  affected record;
begin
  for affected in
    select distinct library_entry_id, season_number
    from old_rows
  loop
    perform private.recompute_season_progress(affected.library_entry_id, affected.season_number);
  end loop;
  return null;
end;
$$;

revoke all on function private.refresh_season_progress_insert() from public, anon, authenticated;
revoke all on function private.refresh_season_progress_update() from public, anon, authenticated;
revoke all on function private.refresh_season_progress_delete() from public, anon, authenticated;
grant execute on function private.refresh_season_progress_insert() to quacktrack_app;
grant execute on function private.refresh_season_progress_update() to quacktrack_app;
grant execute on function private.refresh_season_progress_delete() to quacktrack_app;

-- Atomically replaces the existing row-level episode_progress_refresh_season_progress trigger.
create or replace trigger episode_progress_refresh_season_progress
  after insert on public.episode_progress
  referencing new table as new_rows
  for each statement
  execute function private.refresh_season_progress_insert();

create or replace trigger episode_progress_refresh_season_progress_update
  after update on public.episode_progress
  referencing old table as old_rows new table as new_rows
  for each statement
  execute function private.refresh_season_progress_update();

create or replace trigger episode_progress_refresh_season_progress_delete
  after delete on public.episode_progress
  referencing old table as old_rows
  for each statement
  execute function private.refresh_season_progress_delete();
