# Database backups

A nightly logical backup of the QuackTrack Postgres database, independent of
Supabase's own backups (which the free plan does not include).

- **What runs:** a Cloud Run Job (`quacktrack-db-backup`) triggered by Cloud
  Scheduler every day at 05:00 UTC.
- **What it saves:** a `pg_dump` custom-format archive of the `public`,
  `private` and `supabase_migrations` schemas, plus a small SQL file with the
  `pg_cron` schedules.
- **Where:** `gs://quacktrack-495916-db-backups/quacktrack/YYYY/MM/`.
- **Retention:** 30 days, then 7 more days recoverable through bucket soft delete.
- **Worst-case data loss:** everything since the last successful run (up to 24 hours).

It does not back up Supabase-managed schemas (`auth`, `storage`, `vault`,
`realtime`). The app keeps no data there. Profile images live in R2 and are
not covered either.

## Deploy

```bash
ops/db-backup/deploy.sh
```

Needs Docker running and a `gcloud` login that can administer the project.
The script builds and pushes the image, creates the bucket, a dedicated
service account, the job and the schedule, and is safe to re-run after
changing anything in this directory. The
service account can add objects to the bucket but cannot read, overwrite or
delete them, and can read only the `supabase-db-url` secret.

The job reuses the app's `supabase-db-url` secret. That URL must be a direct
or session-pooler connection (port 5432): `pg_dump` does not work through the
transaction pooler on port 6543, and the job fails with a clear message if it
sees that port. If the app uses 6543, store a session-pooler URL in a second
secret and deploy with `DATABASE_URL_SECRET=<that secret>`.

## Check that backups are happening

```bash
gcloud storage ls -l "gs://quacktrack-495916-db-backups/**" | tail -5
```

```bash
gcloud run jobs executions list --job=quacktrack-db-backup --region=europe-west3 --limit=5
```

## Alert

The Cloud Monitoring policy "QuackTrack database backup missing" emails you
when no backup run has succeeded for 25 hours, and repeats daily until one
does. Because it watches for a missing success rather than a failure, it also
fires when the job never starts or the schedule is paused or deleted. With the
run at 05:00 UTC, expect the email about an hour after a failed night.

To create it or change the recipient:

```bash
ALERT_EMAIL=you@example.com ops/db-backup/setup_alert.py
```

Add `REGION=...` if the job does not run in `europe-west3`.

When the alert arrives, read the latest execution's logs in the Cloud Run
console, fix the cause, then run the job by hand:

```bash
gcloud run jobs execute quacktrack-db-backup --region=europe-west3 --wait
```

## Restore

Restores go into an **empty** database: a new Supabase project, or any
Postgres 17 server. The restore runs in one transaction and refuses to touch a
database that already has tables in the application schemas.

1. Download a backup pair:

   ```bash
   gcloud storage cp "gs://quacktrack-495916-db-backups/quacktrack/2026/11/quacktrack-<stamp>.*" ./restore/
   ```

2. Build the tooling image (it carries the matching Postgres 17 client):

   ```bash
   docker build -t quacktrack-db-backup ops/db-backup
   ```

3. Restore, with `TARGET_DATABASE_URL` set in your shell to the `postgres`
   connection string of the empty database:

   ```bash
   docker run --rm -e TARGET_DATABASE_URL -v "$PWD/restore:/in:ro" --entrypoint /app/restore.sh quacktrack-db-backup /in/quacktrack-<stamp>.dump /in/quacktrack-<stamp>.cron.sql
   ```

   Leave out the `.cron.sql` argument when the target has no `pg_cron`; the two
   nightly jobs then need another scheduler.

4. Point the app's `supabase-db-url` secret at the new database and redeploy.

On a new Supabase project the script also removes the default access that
Supabase gives its `anon` and `authenticated` API roles, so restored tables
and views are not readable through the Data API.

Run a test restore into a scratch database every few months. A backup that has
never been restored is not yet a backup.

## Manual backup to a local folder

```bash
docker run --rm -e DATABASE_URL -e BACKUP_LOCAL_DIR=/out -v "$PWD/backups:/out" quacktrack-db-backup
```

## Upgrading Postgres

The client in the image must be the same major version as the server. When the
database moves to Postgres 18, change `postgresql17-client` in the `Dockerfile`
and redeploy; until then the job fails rather than producing a bad dump.
