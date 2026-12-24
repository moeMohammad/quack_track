#!/usr/bin/env bash
# Limits the production Cloud Build trigger to pushes that change the backend
# image or its deploy config. The trigger lives in Google Cloud rather than in
# cloudbuild.yaml, so this needs one run after merging. Safe to re-run.
#
# Run from anywhere with a gcloud login that can administer the project:
#   ops/cloud-build/set-trigger-paths.sh
#
# To go back to building on every push to main:
#   INCLUDED_FILES='**' ops/cloud-build/set-trigger-paths.sh
set -euo pipefail

PROJECT_ID="${PROJECT_ID:-quacktrack-495916}"
TRIGGER_ID="${TRIGGER_ID:-7cf14a16-b1db-4568-bfb0-3af573cabd5a}"
INCLUDED_FILES="${INCLUDED_FILES:-backend/**,cloudbuild.yaml}"

g() { gcloud --project="$PROJECT_ID" --quiet "$@"; }

echo "==> limiting trigger ${TRIGGER_ID} to: ${INCLUDED_FILES}"
g builds triggers update github "$TRIGGER_ID" \
  --region=global \
  --included-files="$INCLUDED_FILES"

echo "==> trigger now reads"
g builds triggers describe "$TRIGGER_ID" \
  --region=global \
  --format='yaml(name,github.push,includedFiles)'
