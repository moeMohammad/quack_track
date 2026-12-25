#!/usr/bin/env python3
"""Create or update the "backup missing" alert in Cloud Monitoring.

The alert opens when no backup run has succeeded within the window (25 hours
by default), which covers a failed run, a run that never started, and a
deleted or paused schedule alike. It emails ALERT_EMAIL and repeats daily
until a backup succeeds again.

Uses the Monitoring REST API with the caller's gcloud login, so it needs no
extra gcloud components. Safe to re-run.

Environment:
  ALERT_EMAIL            required
  PROJECT_ID             default quacktrack-495916
  REGION                 default europe-west3
  JOB_NAME               default quacktrack-db-backup
  ALERT_WINDOW_SECONDS   default 90000 (25 hours)
  ALERT_POLICY_NAME      default "QuackTrack database backup missing"
"""

import json
import os
import subprocess
import sys
import urllib.error
import urllib.request

PROJECT_ID = os.environ.get("PROJECT_ID", "quacktrack-495916")
REGION = os.environ.get("REGION", "europe-west3")
JOB_NAME = os.environ.get("JOB_NAME", "quacktrack-db-backup")
ALERT_EMAIL = os.environ.get("ALERT_EMAIL", "").strip()
WINDOW_SECONDS = int(os.environ.get("ALERT_WINDOW_SECONDS", "90000"))
POLICY_NAME = os.environ.get("ALERT_POLICY_NAME", "QuackTrack database backup missing")
CHANNEL_NAME = "QuackTrack backup alerts"
API = f"https://monitoring.googleapis.com/v3/projects/{PROJECT_ID}"


def call(method, url, body=None, token=None):
    request = urllib.request.Request(
        url,
        method=method,
        data=json.dumps(body).encode() if body is not None else None,
        headers={"Authorization": f"Bearer {token}", "Content-Type": "application/json"},
    )
    try:
        with urllib.request.urlopen(request) as response:
            return json.load(response)
    except urllib.error.HTTPError as error:
        sys.exit(f"{method} {url} failed: {error.code} {error.read().decode()}")


def main():
    if not ALERT_EMAIL:
        sys.exit("ALERT_EMAIL is required")
    token = subprocess.run(
        ["gcloud", "auth", "print-access-token"], check=True, capture_output=True, text=True
    ).stdout.strip()

    channels = call("GET", f"{API}/notificationChannels", token=token).get("notificationChannels", [])
    channel = next(
        (c for c in channels if c["type"] == "email" and c["labels"].get("email_address") == ALERT_EMAIL),
        None,
    )
    if channel is None:
        channel = call(
            "POST",
            f"{API}/notificationChannels",
            {"type": "email", "displayName": CHANNEL_NAME, "labels": {"email_address": ALERT_EMAIL}},
            token,
        )
        print(f"created email channel for {ALERT_EMAIL}")

    hours = WINDOW_SECONDS / 3600
    policy = {
        "displayName": POLICY_NAME,
        "combiner": "OR",
        "severity": "ERROR",
        "notificationChannels": [channel["name"]],
        "documentation": {
            "mimeType": "text/markdown",
            "content": (
                f"No run of the Cloud Run Job `{JOB_NAME}` has succeeded in the last {hours:g} hours, "
                "so the newest database backup is older than that.\n\n"
                f"1. Open the job's executions in the Cloud Run console (project `{PROJECT_ID}`) "
                "and read the logs of the latest run.\n"
                f"2. If there was no run, check that the Cloud Scheduler job `{JOB_NAME}-nightly` is enabled.\n"
                f"3. After fixing it, run `gcloud run jobs execute {JOB_NAME} --region={REGION} --wait`.\n\n"
                "See `ops/db-backup/README.md` in the repository."
            ),
        },
        "conditions": [
            {
                "displayName": f"No successful backup in the last {hours:g} hours",
                "conditionThreshold": {
                    "filter": (
                        'resource.type = "cloud_run_job" '
                        f'AND resource.labels.job_name = "{JOB_NAME}" '
                        'AND metric.type = "run.googleapis.com/job/completed_execution_count" '
                        'AND metric.labels.result = "succeeded"'
                    ),
                    "aggregations": [
                        {
                            "alignmentPeriod": f"{WINDOW_SECONDS}s",
                            "perSeriesAligner": "ALIGN_SUM",
                            "crossSeriesReducer": "REDUCE_SUM",
                        }
                    ],
                    "comparison": "COMPARISON_LT",
                    "thresholdValue": 1,
                    "duration": "60s",
                    "trigger": {"count": 1},
                    # The metric stops reporting when the job stops running; count that as failing.
                    "evaluationMissingData": "EVALUATION_MISSING_DATA_ACTIVE",
                },
            }
        ],
        "alertStrategy": {
            "notificationChannelStrategy": [
                {"notificationChannelNames": [channel["name"]], "renotifyInterval": "86400s"}
            ]
        },
    }

    policies = call("GET", f"{API}/alertPolicies", token=token).get("alertPolicies", [])
    existing = next((p for p in policies if p.get("displayName") == POLICY_NAME), None)
    if existing is None:
        created = call("POST", f"{API}/alertPolicies", policy, token)
        print(f"created alert policy: {created['name']}")
    else:
        policy["name"] = existing["name"]
        call("PATCH", f"https://monitoring.googleapis.com/v3/{existing['name']}", policy, token)
        print(f"updated alert policy: {existing['name']}")


if __name__ == "__main__":
    main()
