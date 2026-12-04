-- Drop strictly redundant, prefix-covered, or low-cardinality legacy indexes
-- already superseded by composite or sparse partial indexes.

-- Exact duplicate of recommendation_cache_items_unique_rank.
drop index if exists public.recommendation_cache_items_user_section_rank_idx;

-- Prefix-covered by composite indexes on the same leading column.
drop index if exists public.library_entries_user_id_idx;
drop index if exists public.follows_followee_id_idx;
drop index if exists public.reviews_media_id_idx;
drop index if exists public.rewatch_episode_progress_pass_watched_idx;

-- Subsumed by reactions_unique_review_vote_idx (user_id, review_id) plus
-- reactions_target_match CHECK (review_id is not null => target_type = 'review').
drop index if exists public.reactions_unique_review_like_idx;

-- Replaced by notifications_recipient_created_id_idx + notifications_recipient_unread_idx.
drop index if exists public.notifications_recipient_created_at_idx;
drop index if exists public.notifications_recipient_read_created_idx;

-- Duplicate unique token_hash lookups (and block HOT updates on user_sessions).
drop index if exists private.user_sessions_active_lookup_idx;
drop index if exists private.password_reset_tokens_active_lookup_idx;
drop index if exists private.email_verification_tokens_active_lookup_idx;

-- Low-cardinality 99%-default enum indexes (users role/status replaced by sparse partials).
drop index if exists public.users_profile_visibility_idx;
drop index if exists public.collections_visibility_idx;
drop index if exists public.reviews_visibility_idx;
drop index if exists public.users_role_idx;
drop index if exists public.users_account_status_idx;
