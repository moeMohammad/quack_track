package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// listAsJSON wraps a query so an empty result is [] rather than null.
func listAsJSON(query string) string {
	return `select coalesce(json_agg(t), '[]'::json)::text from (` + query + `) t`
}

// exportSections lists what a user gets when they download their data. Columns
// are named one by one so a new column isn't exported by accident: password
// hashes, token hashes, and staff identities must never appear here.
var exportSections = []struct {
	name  string
	query string
}{
	{"profile", `select row_to_json(t)::text from (
		select id, email, username, bio, avatar_url, banner_url, role, is_critic, account_status,
			profile_visibility, email_verified_at, age_confirmed_at, terms_accepted_at,
			created_at, updated_at
		from public.users where id = $1::uuid
	) t`},
	{"library", listAsJSON(`
		select m.media_type, m.tmdb_id, m.media_variant, m.title, m.release_year,
			e.status, e.score, e.is_favorite, e.started_at, e.completed_at, e.favorited_at,
			e.created_at, e.updated_at
		from public.library_entries e
		join public.media m on m.id = e.media_id
		where e.user_id = $1::uuid
		order by e.created_at`)},
	{"seasons", listAsJSON(`
		select m.tmdb_id, m.title, p.season_number, p.status, p.score, p.watched_episode_count,
			p.total_episode_count, p.is_completed, p.rewatches, p.first_watched_at, p.last_watched_at
		from public.season_progress p
		join public.library_entries e on e.id = p.library_entry_id
		join public.media m on m.id = e.media_id
		where e.user_id = $1::uuid
		order by m.title, p.season_number`)},
	{"episodes", listAsJSON(`
		select m.tmdb_id, m.title, p.season_number, p.episode_number, p.watched, p.watch_count,
			p.first_watched_at, p.last_watched_at
		from public.episode_progress p
		join public.library_entries e on e.id = p.library_entry_id
		join public.media m on m.id = e.media_id
		where e.user_id = $1::uuid
		order by m.title, p.season_number, p.episode_number`)},
	{"rewatches", listAsJSON(`
		select m.tmdb_id, m.title, r.media_type, r.scope, r.season_number, r.status,
			r.started_at, r.completed_at
		from public.rewatch_passes r
		join public.library_entries e on e.id = r.library_entry_id
		join public.media m on m.id = e.media_id
		where e.user_id = $1::uuid
		order by r.started_at`)},
	{"reviews", listAsJSON(`
		select m.media_type, m.tmdb_id, m.title, r.target_type, r.season_number, r.episode_number,
			r.score, r.sentiment, r.body, r.contains_spoilers, r.visibility,
			r.created_at, r.updated_at, r.deleted_at
		from public.reviews r
		join public.media m on m.id = r.media_id
		where r.user_id = $1::uuid
		order by r.created_at`)},
	{"posts", listAsJSON(`
		select p.id, m.tmdb_id, m.title, p.body, p.created_at, p.updated_at, p.deleted_at
		from public.posts p
		left join public.media m on m.id = p.media_id
		where p.user_id = $1::uuid
		order by p.created_at`)},
	{"comments", listAsJSON(`
		select id, target_type, post_id, review_id, activity_event_id, parent_comment_id, body,
			created_at, updated_at, deleted_at
		from public.comments
		where author_id = $1::uuid
		order by created_at`)},
	{"reactions", listAsJSON(`
		select target_type, reaction_type, post_id, review_id, activity_event_id, created_at
		from public.reactions
		where user_id = $1::uuid
		order by created_at`)},
	{"following", listAsJSON(`
		select u.username, f.created_at
		from public.follows f
		join public.users u on u.id = f.followee_id
		where f.follower_id = $1::uuid
		order by f.created_at`)},
	{"followers", listAsJSON(`
		select u.username, f.created_at
		from public.follows f
		join public.users u on u.id = f.follower_id
		where f.followee_id = $1::uuid
		order by f.created_at`)},
	{"collections", listAsJSON(`
		select c.name, c.slug, c.description, c.visibility, c.created_at, c.updated_at,
			coalesce((
				select json_agg(json_build_object(
					'mediaType', m.media_type, 'tmdbId', m.tmdb_id, 'title', m.title,
					'position', i.position, 'addedAt', i.added_at
				) order by i.position)
				from public.collection_items i
				join public.media m on m.id = i.media_id
				where i.collection_id = c.id
			), '[]'::json) as items
		from public.collections c
		where c.user_id = $1::uuid
		order by c.created_at`)},
	{"notifications", listAsJSON(`
		select notification_type, preview, read_at, created_at
		from public.notifications
		where recipient_id = $1::uuid
		order by created_at`)},
	{"reportsSubmitted", listAsJSON(`
		select target_type, reason, status, created_at
		from private.reports
		where reporter_id = $1::uuid
		order by created_at`)},
	{"moderationWarnings", listAsJSON(`
		select source_type, reason, created_at
		from private.moderation_warnings
		where user_id = $1::uuid
		order by created_at`)},
	{"sessions", listAsJSON(`
		select created_at, last_seen_at, expires_at, revoked_at, ip_address, user_agent
		from private.user_sessions
		where user_id = $1::uuid
		order by created_at`)},
}

func (s *Store) ExportUserData(ctx context.Context, userID string) (map[string]json.RawMessage, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	if _, err := tx.Exec(ctx, `set local statement_timeout = '60s'`); err != nil {
		return nil, err
	}
	var batch pgx.Batch
	for _, section := range exportSections {
		batch.Queue(section.query, userID)
	}
	results := tx.SendBatch(ctx, &batch)
	sections := make(map[string]json.RawMessage, len(exportSections))
	for _, section := range exportSections {
		var payload string
		if err := results.QueryRow().Scan(&payload); err != nil {
			_ = results.Close()
			return nil, fmt.Errorf("export %s: %w", section.name, err)
		}
		sections[section.name] = json.RawMessage(payload)
	}
	if err := results.Close(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return sections, nil
}
