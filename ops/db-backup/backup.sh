#!/bin/sh
# Logical backup of the QuackTrack Postgres database.
#
# Dumps the application schemas with pg_dump (custom format), checks the
# archive is readable, then uploads it to a Cloud Storage bucket. The pg_cron
# schedules live outside those schemas, so they are saved as a small SQL file
# next to the dump.
#
# Required:
#   DATABASE_URL       Postgres URL for a role that owns the tables (or has
#                      BYPASSRLS). Direct or session-pooler connection only.
# One of:
#   BACKUP_BUCKET      Cloud Storage bucket name (uses the metadata server for
#                      credentials, so this only works on Google Cloud).
#   BACKUP_LOCAL_DIR   Write the files to this directory instead of uploading.
# Optional:
#   BACKUP_SCHEMAS     Space-separated schemas. Default: public private supabase_migrations
#   BACKUP_PREFIX      Object name prefix. Default: quacktrack
#   BACKUP_MIN_BYTES   Fail if the dump is smaller than this. Default: 20000
set -eu

log() { printf '%s %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*"; }
fail() { log "ERROR: $*" >&2; exit 1; }

[ -n "${DATABASE_URL:-}" ] || fail "DATABASE_URL is required"
BACKUP_SCHEMAS="${BACKUP_SCHEMAS:-public private supabase_migrations}"
BACKUP_PREFIX="${BACKUP_PREFIX:-quacktrack}"
BACKUP_MIN_BYTES="${BACKUP_MIN_BYTES:-20000}"
BACKUP_BUCKET="${BACKUP_BUCKET:-}"
BACKUP_LOCAL_DIR="${BACKUP_LOCAL_DIR:-}"

if [ -z "$BACKUP_BUCKET" ] && [ -z "$BACKUP_LOCAL_DIR" ]; then
  fail "set BACKUP_BUCKET or BACKUP_LOCAL_DIR"
fi

# Accept the same DATABASE_URL shapes as the backend (internal/config): the
# secret may end in a newline and may hold a password that is not
# percent-encoded. The credentials go to libpq through the environment, so
# they are parsed here instead of by libpq and stay out of process arguments.
url_decode() { jq -rn --arg value "$1" '$value | try @urid catch $value'; }

url="$(printf '%s' "$DATABASE_URL" | tr -d '\r\n' | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')"
case "$url" in
  postgres://*|postgresql://*) ;;
  *) fail "DATABASE_URL must start with postgres:// or postgresql://" ;;
esac
scheme="${url%%://*}"
rest="${url#*://}"
case "$rest" in
  *@*)
    user_info="${rest%@*}"
    host_and_path="${rest##*@}"
    case "$user_info" in
      *:*)
        PGPASSWORD="$(url_decode "${user_info#*:}")"
        export PGPASSWORD ;;
    esac
    PGUSER="$(url_decode "${user_info%%:*}")"
    export PGUSER ;;
  *) host_and_path="$rest" ;;
esac
conn="${scheme}://${host_and_path}"

# pg_dump needs one stable session. Supabase's transaction pooler (port 6543)
# hands each transaction to a different backend, which breaks that.
case "$host_and_path" in
  *:6543/*|*:6543\?*|*:6543)
    fail "DATABASE_URL points at the transaction pooler (port 6543); use the session pooler (port 5432) or the direct connection" ;;
esac

workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT

stamp="$(date -u +%Y%m%dT%H%M%SZ)"
folder="${BACKUP_PREFIX}/$(date -u +%Y/%m)"
dump_name="${BACKUP_PREFIX}-${stamp}.dump"
cron_name="${BACKUP_PREFIX}-${stamp}.cron.sql"
dump_file="${workdir}/${dump_name}"
cron_file="${workdir}/${cron_name}"

export PGCONNECT_TIMEOUT="${PGCONNECT_TIMEOUT:-15}"

schema_args=""
for schema in $BACKUP_SCHEMAS; do
  schema_args="${schema_args} --schema=${schema}"
done

log "dumping schemas: ${BACKUP_SCHEMAS}"
# shellcheck disable=SC2086 # schema_args is a deliberately split flag list
pg_dump --dbname="$conn" --no-password --lock-wait-timeout=30000 --format=custom $schema_args --file="$dump_file"

dump_bytes="$(wc -c < "$dump_file" | tr -d ' ')"
[ "$dump_bytes" -ge "$BACKUP_MIN_BYTES" ] \
  || fail "dump is ${dump_bytes} bytes, below BACKUP_MIN_BYTES=${BACKUP_MIN_BYTES}"

pg_restore --list "$dump_file" > "${workdir}/toc.txt" || fail "dump archive is not readable"
table_count="$(grep -c ' TABLE DATA ' "${workdir}/toc.txt" || true)"
[ "$table_count" -gt 0 ] || fail "dump contains no table data"
log "dump ok: ${dump_bytes} bytes, ${table_count} tables"

psql --dbname="$conn" --no-password -X -At -v ON_ERROR_STOP=1 <<'SQL' > "$cron_file"
select to_regclass('cron.job') is not null as has_cron \gset
\if :has_cron
  select format('select cron.schedule(%L, %L, %L);', jobname, schedule, command)
  from cron.job
  where jobname is not null
  order by jobname;
\endif
SQL
cron_lines="$(wc -l < "$cron_file" | tr -d ' ')"
if [ "$cron_lines" -gt 0 ]; then
  log "saved ${cron_lines} pg_cron schedule(s)"
else
  log "no pg_cron schedules to save"
fi

if [ -n "$BACKUP_LOCAL_DIR" ]; then
  mkdir -p "$BACKUP_LOCAL_DIR"
  cp "$dump_file" "$cron_file" "$BACKUP_LOCAL_DIR/"
  log "wrote ${BACKUP_LOCAL_DIR}/${dump_name}"
  exit 0
fi

token="$(curl -fsS --connect-timeout 10 --max-time 30 --retry 3 -H 'Metadata-Flavor: Google' \
  'http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token' \
  | jq -r '.access_token')"
{ [ -n "$token" ] && [ "$token" != "null" ]; } || fail "could not get an access token from the metadata server"

# Resumable upload streams the dump directly from disk (O(1) memory instead of
# buffering the whole archive in RAM); ifGenerationMatch=0 keeps uploads create-only.
upload() {
  local_file="$1"
  object_name="$2"
  content_type="$3"
  local_bytes="$(wc -c < "$local_file" | tr -d ' ')"
  local_md5="$(md5sum "$local_file" | awk '{print $1}')"
  encoded_name="$(jq -rn --arg name "$object_name" '$name | @uri')"
  session_headers="${workdir}/upload_headers.txt"
  curl -fsS --connect-timeout 15 --max-time 60 --retry 3 \
    -D "$session_headers" -o /dev/null \
    -X POST \
    --oauth2-bearer "$token" \
    -H "Content-Length: 0" \
    -H "X-Upload-Content-Type: ${content_type}" \
    -H "X-Upload-Content-Length: ${local_bytes}" \
    "https://storage.googleapis.com/upload/storage/v1/b/${BACKUP_BUCKET}/o?uploadType=resumable&ifGenerationMatch=0&name=${encoded_name}" \
    || fail "could not start resumable upload for ${object_name}"
  upload_url="$(awk 'tolower($1) == "location:" { sub(/\r$/, "", $2); print $2; exit }' "$session_headers")"
  [ -n "$upload_url" ] || fail "missing resumable upload Location header for ${object_name}"
  response="$(curl -fsS --connect-timeout 15 --max-time 300 --retry 3 \
    -X PUT \
    -H "Content-Type: ${content_type}" \
    -T "${local_file}" \
    "$upload_url")" \
    || fail "upload of ${object_name} failed"
  remote_bytes="$(printf '%s' "$response" | jq -r '.size')"
  [ "$remote_bytes" = "$local_bytes" ] \
    || fail "size mismatch for ${object_name}: local ${local_bytes}, bucket ${remote_bytes}"
  remote_md5_b64="$(printf '%s' "$response" | jq -r '.md5Hash // empty')"
  if [ -n "$remote_md5_b64" ]; then
    remote_md5="$(printf '%s' "$remote_md5_b64" | base64 -d | od -An -tx1 | tr -d ' \n')"
    [ "$remote_md5" = "$local_md5" ] \
      || fail "md5 mismatch for ${object_name}: local ${local_md5}, bucket ${remote_md5}"
  fi
  log "uploaded gs://${BACKUP_BUCKET}/${object_name} (${remote_bytes} bytes)"
}

upload "$cron_file" "${folder}/${cron_name}" "application/sql"
upload "$dump_file" "${folder}/${dump_name}" "application/octet-stream"
log "backup complete"
