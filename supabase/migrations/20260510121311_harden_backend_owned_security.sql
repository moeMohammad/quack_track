-- Backend-owned security posture:
-- - anon/authenticated have no direct schema/table/function access to app data.
-- - quacktrack_app is a NOLOGIN group role for the Spring backend login role.
--   Create the actual LOGIN role out-of-band with a secret password and grant it quacktrack_app.
-- - RLS remains enabled everywhere, with a single backend policy for the app role.

do $$
begin
  if not exists (select 1 from pg_roles where rolname = 'quacktrack_app') then
    create role quacktrack_app nologin;
  end if;
end
$$;

comment on role quacktrack_app is
  'Least-privilege group role for the QuackTrack Spring backend. Create a LOGIN role with a secret password and grant this role to it.';

revoke all on schema public from public, anon, authenticated;
revoke all on schema private from public, anon, authenticated;

grant usage on schema public to quacktrack_app;
grant usage on schema private to quacktrack_app;

revoke all privileges on all tables in schema public from public, anon, authenticated;
revoke all privileges on all tables in schema private from public, anon, authenticated;
revoke all privileges on all sequences in schema public from public, anon, authenticated;
revoke all privileges on all sequences in schema private from public, anon, authenticated;
revoke execute on all functions in schema public from public, anon, authenticated;
revoke execute on all functions in schema private from public, anon, authenticated;

grant select, insert, update, delete on all tables in schema public to quacktrack_app;
grant select, insert, update, delete on all tables in schema private to quacktrack_app;
grant usage, select, update on all sequences in schema public to quacktrack_app;
grant usage, select, update on all sequences in schema private to quacktrack_app;
grant execute on all functions in schema public to quacktrack_app;
grant execute on all functions in schema private to quacktrack_app;

do $$
declare
  type_record record;
begin
  for type_record in
    select n.nspname, t.typname
    from pg_type t
    join pg_namespace n on n.oid = t.typnamespace
    where n.nspname in ('public', 'private')
      and t.typtype in ('d', 'e')
  loop
    execute format('grant usage on type %I.%I to quacktrack_app', type_record.nspname, type_record.typname);
  end loop;
end
$$;

do $$
declare
  owner_role text;
  schema_name text;
begin
  foreach owner_role in array array['postgres'] loop
    if exists (select 1 from pg_roles where rolname = owner_role) then
      foreach schema_name in array array['public', 'private'] loop
        execute format('alter default privileges for role %I in schema %I revoke all on tables from public, anon, authenticated', owner_role, schema_name);
        execute format('alter default privileges for role %I in schema %I revoke all on sequences from public, anon, authenticated', owner_role, schema_name);
        execute format('alter default privileges for role %I in schema %I revoke execute on functions from public, anon, authenticated', owner_role, schema_name);
        execute format('alter default privileges for role %I in schema %I grant select, insert, update, delete on tables to quacktrack_app', owner_role, schema_name);
        execute format('alter default privileges for role %I in schema %I grant usage, select, update on sequences to quacktrack_app', owner_role, schema_name);
        execute format('alter default privileges for role %I in schema %I grant execute on functions to quacktrack_app', owner_role, schema_name);
        execute format('alter default privileges for role %I in schema %I grant usage on types to quacktrack_app', owner_role, schema_name);
      end loop;
    end if;
  end loop;
end
$$;

do $$
declare
  policy_record record;
  table_record record;
  policy_name text;
begin
  for policy_record in
    select schemaname, tablename, policyname
    from pg_policies
    where schemaname in ('public', 'private')
  loop
    execute format(
      'drop policy if exists %I on %I.%I',
      policy_record.policyname,
      policy_record.schemaname,
      policy_record.tablename
    );
  end loop;

  for table_record in
    select schemaname, tablename
    from pg_tables
    where schemaname in ('public', 'private')
  loop
    execute format(
      'alter table %I.%I enable row level security',
      table_record.schemaname,
      table_record.tablename
    );

    policy_name := table_record.tablename || '_quacktrack_app_all';
    execute format(
      'create policy %I on %I.%I for all to quacktrack_app using (true) with check (true)',
      policy_name,
      table_record.schemaname,
      table_record.tablename
    );
  end loop;
end
$$;

grant select on public.feed_items_v to quacktrack_app;
grant select on public.profile_stats_v to quacktrack_app;
