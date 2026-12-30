#!/usr/bin/env bash
# Limits the production Cloud Build trigger to pushes that change the backend
# image or its deploy config. The trigger lives in Google Cloud rather than in
# cloudbuild.yaml, so this needs one run after merging. Safe to re-run.
#
# Run from anywhere with jq and a gcloud login that can administer the project:
#   ops/cloud-build/set-trigger-paths.sh
#
# To go back to building on every push to main:
#   INCLUDED_FILES='**' ops/cloud-build/set-trigger-paths.sh
set -euo pipefail

PROJECT_ID="${PROJECT_ID:-quacktrack-495916}"
TRIGGER_ID="${TRIGGER_ID:-7cf14a16-b1db-4568-bfb0-3af573cabd5a}"
INCLUDED_FILES="${INCLUDED_FILES:-backend/**,cloudbuild.yaml}"

g() { gcloud --project="$PROJECT_ID" --quiet "$@"; }

config="$(mktemp)"
trap 'rm -f "$config"' EXIT

# `triggers update github --included-files` sends only the changed field, which
# the API rejects with INVALID_ARGUMENT for this trigger. Send its whole config
# back instead. The id in the config makes import update it in place.
g builds triggers describe "$TRIGGER_ID" --region=global --format=json \
  | jq -e --arg files "$INCLUDED_FILES" '.includedFiles = ($files | split(","))' \
  >"$config"

echo "==> limiting trigger ${TRIGGER_ID} to: ${INCLUDED_FILES}"
g builds triggers import --region=global --source="$config"

echo "==> trigger now reads"
g builds triggers describe "$TRIGGER_ID" \
  --region=global \
  --format='yaml(name,github.push,includedFiles)'
