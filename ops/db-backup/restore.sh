#!/bin/sh
# Restore a dump made by backup.sh into an EMPTY database.
#
# Usage: restore.sh <dump-file> [cron-sql-file]
#
# Required:
#   TARGET_DATABASE_URL   Postgres URL of the database to restore into. The
#                         role must be `postgres` (a new Supabase project, or
#                         a plain Postgres 17 server).
#
# The whole restore runs in one transaction: it either fully applies or leaves
# the target untouched. It refuses to run if the target already has tables in
# the application schemas.
set -eu

log() { printf '%s %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*"; }
fail() { log "ERROR: $*" >&2; exit 1; }

[ "$#" -ge 1 ] || fail "usage: restore.sh <dump-file> [cron-sql-file]"
[ -n "${TARGET_DATABASE_URL:-}" ] || fail "TARGET_DATABASE_URL is required"
dump_file="$1"
cron_file="${2:-}"
[ -f "$dump_file" ] || fail "dump file not found: ${dump_file}"
{ [ -z "$cron_file" ] || [ -f "$cron_file" ]; } || fail "cron file not found: ${cron_file}"

run_sql() {
  psql --dbname="$TARGET_DATABASE_URL" --no-password -X -q -At -v ON_ERROR_STOP=1 "$@"
}

workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT

pg_restore --list "$dump_file" > "${workdir}/toc.all" || fail "dump archive is not readable"

existing="$(run_sql -c "select count(*) from pg_class c join pg_namespace n on n.oid = c.relnamespace where c.relkind in ('r', 'p') and n.nspname in ('public', 'private', 'supabase_migrations')")"
[ "$existing" = "0" ] \
  || fail "target already has ${existing} table(s) in public/private/supabase_migrations; restore into an empty database"

log "preparing roles and extensions"
run_sql <<'SQL'
do $$
declare
  role_name text;
begin
  -- Group roles the dump grants privileges to. They already exist on Supabase;
  -- on plain Postgres they are created empty so the grants apply.
  foreach role_name in array array['quacktrack_app', 'service_role'] loop
    if not exists (select 1 from pg_roles where rolname = role_name) then
      execute format('create role %I nologin', role_name);
    end if;
  end loop;
end
$$;
create schema if not exists extensions;
create extension if not exists pg_trgm with schema extensions;
SQL

# A new Supabase project grants its Data API roles (anon, authenticated) full
# access to everything created in public. The app keeps those roles locked out
# and a dump cannot express "not granted", so strip them before and after the
# restore. Without this the restored views would be readable with the anon key.
lock_out_api_roles() {
  run_sql <<'SQL'
do $$
declare
  api_role text;
  schema_name text;
begin
  foreach api_role in array array['anon', 'authenticated'] loop
    continue when not exists (select 1 from pg_roles where rolname = api_role);
    foreach schema_name in array array['public', 'private'] loop
      continue when not exists (select 1 from pg_namespace where nspname = schema_name);
      execute format('revoke all on schema %I from %I', schema_name, api_role);
      execute format('revoke all on all tables in schema %I from %I', schema_name, api_role);
      execute format('revoke all on all sequences in schema %I from %I', schema_name, api_role);
      execute format('revoke all on all functions in schema %I from %I', schema_name, api_role);
      execute format('alter default privileges in schema %I revoke all on tables from %I', schema_name, api_role);
      execute format('alter default privileges in schema %I revoke all on sequences from %I', schema_name, api_role);
      execute format('alter default privileges in schema %I revoke all on functions from %I', schema_name, api_role);
    end loop;
  end loop;
end
$$;
SQL
}
lock_out_api_roles

# Entries the restoring role cannot or must not replay:
#   - default privileges owned by supabase_admin (Supabase-managed, superuser only)
#   - CREATE SCHEMA public (it already exists in every database)
grep -v -e ' DEFAULT ACL .* supabase_admin$' -e ' SCHEMA - public ' "${workdir}/toc.all" > "${workdir}/toc.use"

log "restoring ${dump_file}"
pg_restore --dbname="$TARGET_DATABASE_URL" --no-password \
  --single-transaction --exit-on-error \
  --use-list="${workdir}/toc.use" "$dump_file"
lock_out_api_roles

if [ -n "$cron_file" ] && [ -s "$cron_file" ]; then
  log "restoring pg_cron schedules"
  run_sql -c "create extension if not exists pg_cron"
  run_sql -f "$cron_file" > /dev/null
fi

tables="$(run_sql -c "select count(*) from pg_class c join pg_namespace n on n.oid = c.relnamespace where c.relkind in ('r', 'p') and n.nspname in ('public', 'private')")"
log "restore complete: ${tables} tables in public/private"
log "next: create a LOGIN role, grant it quacktrack_app if the app uses one, and point DATABASE_URL at this database"
