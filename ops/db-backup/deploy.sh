#!/usr/bin/env bash
# One-time setup (and later redeploys) of the nightly database backup on
# Google Cloud: bucket, service account, Cloud Run Job and Cloud Scheduler
# trigger. Safe to re-run; existing resources are left in place and the job is
# rebuilt from this directory.
#
# Run from anywhere with a gcloud login that can administer the project:
#   ops/db-backup/deploy.sh
#
# Set ALERT_EMAIL to also create or update the "backup missing" email alert:
#   ALERT_EMAIL=you@example.com ops/db-backup/deploy.sh
set -euo pipefail

PROJECT_ID="${PROJECT_ID:-quacktrack-495916}"
REGION="${REGION:-europe-west3}"
BUCKET="${BUCKET:-${PROJECT_ID}-db-backups}"
JOB_NAME="${JOB_NAME:-quacktrack-db-backup}"
SERVICE_ACCOUNT_NAME="${SERVICE_ACCOUNT_NAME:-quacktrack-db-backup}"
DATABASE_URL_SECRET="${DATABASE_URL_SECRET:-supabase-db-url}"
IMAGE_REPOSITORY="${IMAGE_REPOSITORY:-cloud-run-source-deploy}"
# 05:00 UTC: after the pg_cron jobs at 03:30 and 04:15 UTC have finished.
SCHEDULE="${SCHEDULE:-0 5 * * *}"

service_account="${SERVICE_ACCOUNT_NAME}@${PROJECT_ID}.iam.gserviceaccount.com"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
g() { gcloud --project="$PROJECT_ID" --quiet "$@"; }

echo "==> enabling Cloud Scheduler API"
g services enable cloudscheduler.googleapis.com

echo "==> bucket gs://${BUCKET}"
if ! g storage buckets describe "gs://${BUCKET}" >/dev/null 2>&1; then
  g storage buckets create "gs://${BUCKET}" \
    --location="$REGION" \
    --default-storage-class=NEARLINE \
    --uniform-bucket-level-access \
    --public-access-prevention
fi
# Backups older than 30 days are deleted; deleted objects stay recoverable for 7 more days.
g storage buckets update "gs://${BUCKET}" \
  --lifecycle-file="${here}/lifecycle.json" \
  --soft-delete-duration=7d

echo "==> service account ${service_account}"
if ! g iam service-accounts describe "$service_account" >/dev/null 2>&1; then
  g iam service-accounts create "$SERVICE_ACCOUNT_NAME" \
    --display-name="QuackTrack database backup"
fi
# objectCreator can add backups but cannot read, overwrite or delete them.
g storage buckets add-iam-policy-binding "gs://${BUCKET}" \
  --member="serviceAccount:${service_account}" \
  --role=roles/storage.objectCreator >/dev/null
g secrets add-iam-policy-binding "$DATABASE_URL_SECRET" \
  --member="serviceAccount:${service_account}" \
  --role=roles/secretmanager.secretAccessor >/dev/null

echo "==> building and pushing image"
# The image is built locally and pushed, because Cloud Build's service account
# in this project cannot read source uploaded from a workstation (so
# `gcloud run jobs deploy --source` fails). The registry login uses a
# short-lived token in a throwaway Docker config, leaving ~/.docker untouched.
registry="${REGION}-docker.pkg.dev"
image="${registry}/${PROJECT_ID}/${IMAGE_REPOSITORY}/${JOB_NAME}:$(date -u +%Y%m%d%H%M%S)"
docker build --platform=linux/amd64 -t "$image" "$here"
docker_host="$(docker context inspect --format '{{.Endpoints.docker.Host}}')"
docker_config="$(mktemp -d)"
trap 'rm -rf "$docker_config"' EXIT
g auth print-access-token \
  | docker --config "$docker_config" login -u oauth2accesstoken --password-stdin "https://${registry}"
docker --config "$docker_config" --host "$docker_host" push "$image"

echo "==> Cloud Run Job ${JOB_NAME}"
g run jobs deploy "$JOB_NAME" \
  --image="$image" \
  --region="$REGION" \
  --service-account="$service_account" \
  --set-secrets="DATABASE_URL=${DATABASE_URL_SECRET}:latest" \
  --set-env-vars="BACKUP_BUCKET=${BUCKET}" \
  --memory=1Gi \
  --cpu=1 \
  --tasks=1 \
  --max-retries=1 \
  --task-timeout=20m
g run jobs add-iam-policy-binding "$JOB_NAME" \
  --region="$REGION" \
  --member="serviceAccount:${service_account}" \
  --role=roles/run.invoker >/dev/null

echo "==> Cloud Scheduler trigger (${SCHEDULE} UTC)"
scheduler_args=(
  --location="$REGION"
  --schedule="$SCHEDULE"
  --time-zone=Etc/UTC
  --uri="https://run.googleapis.com/v2/projects/${PROJECT_ID}/locations/${REGION}/jobs/${JOB_NAME}:run"
  --http-method=POST
  --oauth-service-account-email="$service_account"
)
if g scheduler jobs describe "${JOB_NAME}-nightly" --location="$REGION" >/dev/null 2>&1; then
  g scheduler jobs update http "${JOB_NAME}-nightly" "${scheduler_args[@]}"
else
  g scheduler jobs create http "${JOB_NAME}-nightly" "${scheduler_args[@]}"
fi

if [ -n "${ALERT_EMAIL:-}" ]; then
  echo "==> alert when backups stop succeeding"
  PROJECT_ID="$PROJECT_ID" REGION="$REGION" JOB_NAME="$JOB_NAME" ALERT_EMAIL="$ALERT_EMAIL" "${here}/setup_alert.py"
else
  echo "==> ALERT_EMAIL not set; leaving the backup alert as it is"
fi

cat <<EOF

Deployed. Run the first backup now and check it landed:
  gcloud run jobs execute ${JOB_NAME} --project=${PROJECT_ID} --region=${REGION} --wait
  gcloud storage ls -l "gs://${BUCKET}/**"
EOF
