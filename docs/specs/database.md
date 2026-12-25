# Database Schema, Security & Migration Spec

Authoritative specification of QuackTrack's **PostgreSQL 17** database (`supabase/config.toml` `major_version = 17`), reconstructed from all **43** migrations in `supabase/migrations/` (`20260419234300` through `20261225120000`).

---

## 1. Schemas, Extensions & Custom Enums

### Schemas & Extensions
- `public`: 23 domain tables, 13 enum types, 2 `security_invoker` views, 1 `SECURITY DEFINER` function (`refresh_recommendation_item_neighbors`).
- `private`: 8 internal auth, moderation, audit, and calendar-token tables; 13 functions (12 trigger/helper functions + 1 `SECURITY DEFINER` cleanup function).
- `extensions`: holds `pg_trgm` (for `users_username_trgm_idx`).
- `cron`: created conditionally when `pg_cron` is available.
- `supabase_migrations`: CLI migration metadata (included in backups).

### Custom Enum Types (13, all in `public`)
| Enum | Values |
|---|---|
| `media_type` | `'movie'`, `'tv'` |
| `media_variant` | `'main'`, `'specials'` |
| `library_status` | `'watching'`, `'completed'`, `'planning'`, `'paused'`, `'dropped'` |
| `activity_type` | `'post_created'`, `'followed_user'`, `'status_changed'`, `'movie_watched'`, `'episode_watched'`, `'review_published'`, `'rated_media'`, `'favorite_toggled'`, `'movie_rewatched'`, `'episode_rewatched'`, `'season_rewatched'`, `'show_rewatched'` |
| `content_target_type` | `'post'`, `'review'`, `'activity_event'` |
| `reaction_type` | `'like'`, `'upvote'`, `'downvote'` |
| `notification_type` | `'post_liked'`, `'post_commented'`, `'comment_replied'`, `'post_deleted'`, `'review_deleted'`, `'account_warning'`, `'account_suspended'`, `'account_banned'`, `'account_reinstated'` |
| `rewatch_scope` | `'movie'`, `'season'` |
| `rewatch_status` | `'active'`, `'completed'` |
| `user_role` | `'user'`, `'moderator'`, `'admin'`, `'owner'` |
| `account_status` | `'active'`, `'suspended'`, `'banned'` |
| `announcement_status` | `'draft'`, `'scheduled'`, `'published'`, `'unpublished'` |
| `content_visibility` | `'public'`, `'friends_only'`, `'private'` |

---

## 2. Effective Table Inventory (31 Tables)

### 2.1 `public` Schema (23 Tables)

| Table | Primary Key / Unique Keys | Key Columns & Notable Constraints |
|---|---|---|
| `public.users` | PK `id uuid`; UNIQUE `(lower(email))`, `(lower(username))` | `email`, `username` (3..30 chars, `^[A-Za-z0-9_. ]+$`, trimmed, no double space), `bio` (`<=280`), `avatar_url`, `banner_url`, `is_active`, `age_confirmed_at`, `terms_accepted_at`, `email_verified_at`, `role`, `account_status`, `suspended_until`, `moderation_reason` (`1..1000`), `restriction_started_at`, `restriction_actioned_by` (FK `users SET NULL`), `ban_delete_after`, `profile_visibility`. Paired CHECKs enforce exact nullability of restriction columns per `account_status`. Trigram GIN index on `lower(username)`. |
| `public.media` | PK `id`; UNIQUE `(media_type, tmdb_id, media_variant)` | `media_type`, `tmdb_id (>0)`, `title`, `original_title`, `overview`, `release_year (1800..2100)`, `release_date (date)`, `poster_path`, `backdrop_path`, `rating_10 (0..10)`, `vote_count (>=0)`, `popularity`, `is_adult`, `metadata (jsonb)`, `genres (text[])`, `runtime_minutes`, `media_variant`, `parent_media_id` (FK `media CASCADE`), `variant_season_number`, `metadata_synced_at (timestamptz)`. CHECK `media_variant_shape`: `main` requires parent/season NULL; `specials` requires `media_type='tv'`, `parent_media_id IS NOT NULL`, `variant_season_number=0`. Indexed on `(metadata_synced_at asc nulls first, updated_at asc)` for periodic TMDB refresh. |
| `public.tags` | PK `id`; UNIQUE `slug`, `(lower(name))` | `slug` (kebab-case), `name (1..80)`. |
| `public.media_tags` | PK `(media_id, tag_id)` | Both FKs `ON DELETE CASCADE`; index on `(tag_id)`. |
| `public.library_entries` | PK `id`; UNIQUE `(user_id, media_id)` | `user_id`/`media_id` (`CASCADE`), `status`, `score (0..10)`, `is_favorite`, `favorited_at`, `started_at`, `completed_at`, `last_interacted_at`. Composite indexes on `(user_id, status, last_interacted_at desc, id desc)` and `(user_id, last_interacted_at desc, id desc)`. |
| `public.episode_progress` | PK `id`; UNIQUE `(library_entry_id, season_number, episode_number)` | `season_number (>=0)`, `episode_number (>0)`, `watched`, `watch_count (>=0)`, `first_watched_at`, `last_watched_at`. TV-only trigger + 3 statement-level AFTER transition-table triggers syncing `season_progress`. Covering watched-recency index `(library_entry_id, last_watched_at desc, season_number desc, episode_number desc) WHERE watched = true`. |
| `public.season_progress` | PK `id`; UNIQUE `(library_entry_id, season_number)` | `season_number (>=0)`, `watched_episode_count (>=0)`, `total_episode_count (>=0)`, `is_completed`, `last_watched_episode_number (>0)`, `first_watched_at`, `last_watched_at`, `status`, `score (0..10)`, `rewatches (>=0)`, `started_at_override`, `completed_at_override` (CHECK `completed >= started`). TV-only + completion-sync triggers. |
| `public.reviews` | PK `id`; partial UNIQUE `(user_id, media_id, target_type, coalesce(season_number,0), coalesce(episode_number,0)) WHERE deleted_at IS NULL` | `score (nullable, 0..10)`, `body (1..5000)`, `contains_spoilers`, `target_type ('media','season','episode')`, `season_number (>=0)`, `episode_number (>0)`, `sentiment ('bad','meh','good')`, `visibility`, soft-delete cols (`deleted_at`, `deleted_by`, `deletion_reason` — nullable on self-delete `deleted_by = user_id`, required `1..1000` on staff delete). |
| `public.posts` | PK `id` | `user_id (CASCADE)`, `media_id (SET NULL)`, `body (1..280)`, soft-delete cols (`deleted_at`, `deleted_by`, `deletion_reason` — nullable on self-delete, required `1..1000` on staff delete). Partial index `(created_at desc, id desc) WHERE deleted_at IS NULL`. |
| `public.follows` | PK `(follower_id, followee_id)` | CHECK `follower_id <> followee_id`; indexes for follower/followee recency. |
| `public.activity_events` | PK `id` | `actor_id (CASCADE)`, `activity_type`, nullable FKs `media_id`, `library_entry_id`, `review_id`, `post_id` (all `SET NULL`), paired `season_number (>=0)` / `episode_number (>0)`, `metadata (jsonb)`. Trigger validates `review_id`/`post_id` exclusivity and TV-only episodes. |
| `public.comments` | PK `id` | `author_id (CASCADE)`, polymorphic `target_type` + exclusive FK (`post_id` \| `review_id` \| `activity_event_id`, `CASCADE`), `parent_comment_id (CASCADE)`, `reply_to_user_id (SET NULL)`, `body (1..1000)`, soft-delete cols. Trigger validates parent target match and sets `reply_to_user_id = parent.author_id`. |
| `public.reactions` | PK `id`; partial UNIQUEs per target+type + UNIQUE `(user_id, review_id) WHERE review_id IS NOT NULL AND target_type = 'review'` | `user_id (CASCADE)`, polymorphic exclusive FK (`post_id` \| `review_id` \| `activity_event_id`, `CASCADE`), `reaction_type ('like','upvote','downvote')`. |
| `public.notifications` | PK `id` | `recipient_id (CASCADE)`, nullable `actor_id`, `post_id`, `comment_id`, `review_id` (`CASCADE`), `notification_type`, `preview (<=160)`, `read_at`. CHECKs forbid self-notify and enforce exact target FK combinations per `notification_type`. |
| `public.rewatch_passes` | PK `id`; partial UNIQUE `(library_entry_id, season_number) WHERE scope='season' AND status='active'` | `library_entry_id (CASCADE)`, `media_type`, `scope ('movie','season')`, `season_number (>=0)`, `status ('active','completed')`, `started_at`, `completed_at`. CHECKs + trigger enforce movie/season shape & media type match. |
| `public.rewatch_episode_progress` | PK `id`; UNIQUE `(rewatch_pass_id, season_number, episode_number)` | `rewatch_pass_id (CASCADE)`, `season_number (>=0)`, `episode_number (>0)`, `watched`, `watched_at` (required if `watched`). Trigger checks pass scope/season match. |
| `public.recommendation_cache_runs` | PK `user_id` (FK `users CASCADE`) | `generated_at`, `expires_at`, `taste_fingerprint`, `follow_fingerprint`. |
| `public.recommendation_cache_items` | PK `id`; UNIQUE `(user_id, section, media_type, tmdb_id)`, `(user_id, section, rank)` | `user_id` (FK `recommendation_cache_runs CASCADE`), `section ('personal','followed_watched')`, `rank (>0)`, `media_type`, `tmdb_id (>0)`, denormalized media display fields, `score`, `reason`, `source_count (>=0)`, `metadata (jsonb)`. |
| `public.collections` | PK `id`; UNIQUE `(user_id, slug)` | `user_id (CASCADE)`, `name (1..80)`, `slug` (kebab-case), `description (<=500)`, `visibility`. |
| `public.collection_items` | PK `id`; UNIQUE `(collection_id, media_id)` | `collection_id (CASCADE)`, `media_id (CASCADE)`, `position (>=0)`, `added_at`. Indexes on `(collection_id, position, added_at)` and `(media_id)`. |
| `public.announcements` | PK `id` | `title (1..120)`, `body (1..3000)`, `placements (text[], non-empty subset of ['home','social'])`, `status`, `starts_at`, `expires_at (> starts_at)`, `published_at`, `unpublished_at`, `created_by`/`updated_by (SET NULL)`. GIN index on `placements`. |
| `public.recommendation_events` | PK `id` | `user_id (CASCADE)`, `event_type`, `media_type`, `media_variant`, `tmdb_id (>0)`, `section`, `rank (>0)`, `reason_code`, `request_id (uuid)`, `metadata (jsonb)`. |
| `public.recommendation_item_neighbors` | PK `(seed_media_id, candidate_media_id)` | Both FKs `media CASCADE`, `seed <> candidate`, `similarity_score (0..1)`, `co_user_count (>=0)`, `algorithm_version`, `refreshed_at`, `metadata (jsonb)`. |

### 2.2 `private` Schema (8 Tables)

| Table | Primary Key / Unique Keys | Purpose & Notable Constraints |
|---|---|---|
| `private.user_credentials` | PK `user_id` (FK `users CASCADE`) | `password_hash`, `password_updated_at`, `failed_login_attempts (>=0)`, `locked_until`. |
| `private.user_sessions` | PK `id`; UNIQUE `token_hash` | `user_id (CASCADE)`, `token_hash`, `expires_at`, `last_seen_at`, `revoked_at`, `ip_address`, `user_agent`. Partial active lookup index `WHERE revoked_at IS NULL`. |
| `private.password_reset_tokens` | PK `id`; UNIQUE `token_hash` | `user_id (CASCADE)`, `token_hash`, `expires_at`, `used_at`. Partial index `WHERE used_at IS NULL`. |
| `private.email_verification_tokens` | PK `id`; UNIQUE `token_hash` | Same structure & indexes as `password_reset_tokens`. |
| `private.reports` | PK `id`; 4 partial UNIQUEs `(reporter_id, <fk>) WHERE status='open' AND <fk> IS NOT NULL` | `reporter_id (CASCADE)`, `target_type ('post','review','comment','user')`, exclusive target FK (`post_id` \| `review_id` \| `comment_id` \| `reported_user_id`, `CASCADE`), `reason (1..1000)`, `status ('open','reviewed','dismissed','actioned')`. |
| `private.moderation_warnings` | PK `id` | `user_id (CASCADE)`, `issued_by (SET NULL)`, `source_type ('post','review','comment','user')`, exclusive optional source FKs (`SET NULL`), `reason (1..1000)`. |
| `private.admin_audit_log` | PK `id` | `actor_id (SET NULL)`, `actor_role ('admin','owner')`, `action_type`, `target_type`, `target_id (uuid)`, `reason (<=1000)`, `metadata (jsonb)`, `ip_address`, `user_agent`. |
| `private.calendar_feeds` | PK `user_id` (FK `users CASCADE`); UNIQUE `token_hash` | `token_hash`, `created_at`. One active feed hash per user. |

---

## 3. Views, Functions, Triggers & `pg_cron` Jobs

### Views (`public`, both `security_invoker = true`)
- `public.feed_items_v`: `UNION ALL` of live `public.posts` (`deleted_at IS NULL`) and `public.activity_events` excluding `activity_type = 'post_created' AND post_id IS NOT NULL` (avoids duplicating manual posts). Used by `backend/internal/postgres/feed.go`.
- `public.profile_stats_v`: Per-user aggregate counts across follows, library statuses, reviews, and active posts. *(Caveat: `reviews` subquery does not filter `deleted_at IS NULL`; live app profile stats are computed by `backend/internal/postgres/social.go` rather than this view.)*

### Functions (14 total — all `plpgsql` with `set search_path = ''`)
- **Trigger helpers (`private`, `SECURITY INVOKER`)**: `set_updated_at()`, `ensure_library_entry_is_tv()`, `sync_season_progress_completion()`, `recompute_season_progress(uuid, integer)`, `refresh_season_progress()` (legacy helper), `refresh_season_progress_insert()`, `refresh_season_progress_update()`, `refresh_season_progress_delete()` (statement-level transition-table triggers deduplicating affected `(library_entry_id, season_number)` pairs per batch), `validate_activity_event_context()`, `validate_comment_reply_depth()` (allows arbitrary reply depth; auto-fills `reply_to_user_id = parent.author_id`), `validate_rewatch_pass_context()`, `validate_rewatch_episode_progress_context()`.
- **`public.refresh_recommendation_item_neighbors() -> integer` (`SECURITY DEFINER`)**: Serialized via `pg_advisory_xact_lock`, computes undirected item-item cosine similarity (`a.media_id < b.media_id`, expanded symmetrically via `CROSS JOIN LATERAL`) from positively engaged `main` non-adult library entries (`completed`, `is_favorite`, or `score >= 7`, max 500 most recent per user), requiring `co_user_count >= 2` and keeping top 50 neighbors per seed, then applies a `MATERIALIZED` CTE diff (`DELETE` stale + `INSERT ... ON CONFLICT DO UPDATE WHERE ... IS DISTINCT FROM ...`) to minimize table bloat.
- **`private.purge_expired_auth_rows() -> void` (`SECURITY DEFINER`)**: Deletes `private.user_sessions` expired or revoked `> 30` days ago, plus `password_reset_tokens` and `email_verification_tokens` expired `> 7` days ago.

### Triggers (25 total)
- **15 `BEFORE UPDATE` `set_updated_at` triggers**: `users`, `user_credentials`, `media` (guarded by a `WHEN` clause on content/metadata columns so `metadata_synced_at`-only check marks do not churn `updated_at` or sitemap `<lastmod>`), `tags`, `library_entries`, `episode_progress`, `season_progress`, `reviews`, `posts`, `comments`, `rewatch_passes`, `rewatch_episode_progress`, `collections`, `reports`, `announcements`.
- **10 domain integrity triggers**: `episode_progress_tv_only`, `season_progress_tv_only`, `season_progress_sync_completion`, `episode_progress_refresh_season_progress_insert`, `episode_progress_refresh_season_progress_update`, `episode_progress_refresh_season_progress_delete` (all 3 `FOR EACH STATEMENT` with transition tables), `activity_events_validate_context`, `comments_validate_reply_depth` (on insert, or update of the parent/target columns only, so user deletion can null `reply_to_user_id`), `rewatch_passes_validate_context`, `rewatch_episode_progress_validate_context`.

### Performance Index Strategy (`20261204071239`, `20261204074843`)
- **`20261204071239_additive_performance_indexes_and_calendar_rls.sql`** added 14 targeted indexes covering foreign keys and hot read paths:
  - FK coverage: `media(parent_media_id)`, `posts(media_id)`, `activity_events(post_id, review_id, library_entry_id)`, `notifications(actor_id, comment_id, post_id, review_id)`, `comments(reply_to_user_id)`, `moderation_warnings(issued_by)`.
  - Covering/hot-path indexes: `media` main non-adult popularity/rating rank partial index & GIN `genres` index, `library_entries(media_id, score) WHERE score IS NOT NULL`, `library_entries(user_id, updated_at desc)`, `episode_progress` watched recency partial index, `reviews` public sitemap/media partial indexes, and `recommendation_events` dedup/window index.
- **`20261204074843_drop_redundant_indexes.sql`** drops 16 strictly redundant, duplicate, or low-cardinality legacy indexes (retaining full FK coverage) to reduce write amplification and vacuum overhead.

### `pg_cron` Scheduled Jobs (2)
| Job | Schedule (UTC) | Command |
|---|---|---|
| `refresh-recommendation-item-neighbors` | `30 3 * * *` (`03:30`) | `select public.refresh_recommendation_item_neighbors()` |
| `purge-expired-auth-rows` | `15 4 * * *` (`04:15`) | `select private.purge_expired_auth_rows()` |

---

## 4. Backend-Owned Security Model (`20260510121311_harden_backend_owned_security.sql`)

1. **Zero Supabase Data API access**: `REVOKE ALL` on schemas `public` and `private`, and on all tables, sequences, and functions in both schemas from `PUBLIC`, `anon`, and `authenticated`. `ALTER DEFAULT PRIVILEGES FOR ROLE postgres` enforces the same revocations for future objects.
2. **Application role `quacktrack_app` (`NOLOGIN`)**: Granted `USAGE` on `public`/`private`, DML on all tables, sequence usage, function `EXECUTE`, type `USAGE`, and `SELECT` on views.
3. **RLS enabled on all 31 tables**: All **31** tables (including `private.calendar_feeds`, completed in `20261204071239`) carry a permissive `<table_name>_quacktrack_app_all` policy (`FOR ALL TO quacktrack_app USING (true) WITH CHECK (true)`), passing Supabase Security Advisors with zero lints.
4. **Never add `auth.uid()` RLS policies**: Earlier migrations that used `auth.uid()` were permanently wiped in `20260510121311`.

---

## 5. Migration Authoring Checklist

When creating a new file in `supabase/migrations/`:

1. **Naming**: `YYYYMMDDHHMMSS_<snake_case_description>.sql` (14-digit UTC timestamp).
2. **Idempotency**: Use `if not exists` for schemas/tables/columns/indexes; wrap new enums in `do $$ begin ... exception when duplicate_object then null; end $$;`; use `alter type ... add value if not exists '...'`; drop constraints/triggers/policies `if exists` before recreating.
3. **Enum value transaction caveat**: Never reference a newly added enum literal directly in the same migration transaction without casting (`::text`), as Postgres rejects uncommitted enum values in CHECK/policy expressions.
4. **Explicit indexes**: Add indexes for all new foreign keys (partial `WHERE col IS NOT NULL` for nullable FKs) and active-row filters (`WHERE deleted_at IS NULL` / `WHERE read_at IS NULL`).
5. **Mandatory security boilerplate for every new table**:
   ```sql
   alter table <schema>.<table> enable row level security;
   revoke all on table <schema>.<table> from public, anon, authenticated;
   grant select, insert, update, delete on table <schema>.<table> to quacktrack_app;
   create policy <table>_quacktrack_app_all
     on <schema>.<table> for all to quacktrack_app using (true) with check (true);
   ```
6. **Mandatory function boilerplate**: Always include `set search_path = ''` and qualify every table/type with its schema (`public.`, `private.`). For `SECURITY DEFINER` functions, explicitly `revoke all ... from public` and only grant `execute` where strictly required.
7. **Safe `pg_cron` blocks**: Always guard `create extension if not exists pg_cron` and `cron.schedule(...)` inside a `do $$` checking `pg_available_extensions` and catching `insufficient_privilege` so local/CI Postgres resets succeed without `pg_cron`.
8. **Verification**: Run `npx supabase db reset` locally and verify the migration applies cleanly from scratch.
