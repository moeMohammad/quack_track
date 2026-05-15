# QuackTrack Recommendations V2 Design

Date: 2026-05-15
Status: saved design for staged implementation and tuning

## Executive Summary

QuackTrack is a React/Vite, Spring Boot, and Supabase Postgres application for tracking movies and TV shows. Users maintain libraries, scores, favorites, rewatches, reviews, collections, follows, and profile activity. The recommendation surface lives on Browse and is served by `GET /api/recommendations/browse`.

The project has now moved from a genre-only recommender toward a pragmatic hybrid system inside the existing Spring/Postgres architecture. The first implementation target is Hybrid V1: multi-source candidates, normalized ranking, diversity reranking, feedback events, and an offline evaluator. Recommendations V2 should build on that foundation with better signal aggregation, scheduled neighbor refresh, shadow comparison, metric reporting, cache metadata analysis, and a controlled rollout path.

The goal is not to add a separate Python ML service yet. The best fit for QuackTrack is a staged hybrid recommender because the app already has strong explicit signals and a durable Postgres catalog. A Java/Postgres implementation gives the best quality-to-complexity ratio while leaving a clean path to ALS, LightFM, TensorFlow Recommenders, pgvector, or embeddings later.

## Current Project Context

The current recommendation-related code is concentrated in these files:

- `backend/src/main/java/com/quacktrack/service/RecommendationService.java`
  - Owns cache freshness, fingerprints, and the response for `GET /api/recommendations/browse`.
  - Keeps the endpoint response compatible with existing Browse UI.
  - Uses `APP_RECOMMENDATIONS_HYBRID_V1_ENABLED` through `app.recommendations.hybrid-v1-enabled` for the new Hybrid V1 path.

- `backend/src/main/java/com/quacktrack/service/BaselineRecommendationEngine.java`
  - Freezes the original recommender behavior as the baseline engine.
  - Uses library-derived genre weights, TMDB discover candidates, and followed-user candidates.
  - Gives the evaluator and feature flag a stable comparison target.

- `backend/src/main/java/com/quacktrack/service/RecommendationScorer.java`
  - Converts statuses, scores, and favorites into genre weights.
  - Provides legacy personal and social score helpers.
  - Remains useful for baseline and V1 taste affinity.

- `backend/src/main/java/com/quacktrack/service/HybridRecommendationEngine.java`
  - Builds the Hybrid V1 candidate pool from local catalog, item neighbors, followed users, and TMDB fallback.
  - Converts ranked candidates into existing cache items and response DTOs.

- `backend/src/main/java/com/quacktrack/service/RecommendationSignalBuilder.java`
  - Builds the user taste profile from library signals and recent recommendation feedback.
  - Handles negative event suppression for `hide` and `not_interested`.

- `backend/src/main/java/com/quacktrack/service/RecommendationRanker.java`
  - Applies the normalized ranking formula:
    `100 * (0.38 taste + 0.27 collaborative + 0.17 quality + 0.10 social + 0.05 freshness + 0.03 exploration) - penalties`
  - Uses Bayesian rating quality with `m = 250`.
  - Excludes negative media and fully suppressed genres.

- `backend/src/main/java/com/quacktrack/service/RecommendationDiversityReranker.java`
  - Applies top-10 diversity constraints for primary genre, media type, source type, and close-score exploration.

- `backend/src/main/java/com/quacktrack/service/RecommendationFeedbackService.java`
  - Validates and stores feedback events through `POST /api/recommendations/events`.
  - Ignores duplicate impressions with the same request, media, and rank.

- `backend/src/main/java/com/quacktrack/service/JdbcRecommendationStore.java`
  - Reads and writes recommendation cache.
  - Loads local catalog, social candidates, item-neighbor candidates, global mean rating, recent feedback events, and feedback writes.

- `backend/src/main/java/com/quacktrack/service/TmdbRecommendationCandidateProvider.java`
  - Calls TMDB discover as a fallback.
  - Caches genre maps per media type in-process to avoid repeated genre calls.

- `backend/src/main/java/com/quacktrack/controller/RecommendationController.java`
  - Exposes `GET /api/recommendations/browse`.
  - Exposes `POST /api/recommendations/events`.

- `frontend/src/pages/BrowsePage.tsx`
  - Renders recommended, followed-watched, trending, top-rated, recently added, seasonal, and live search sections.
  - Logs impressions and opens for recommendation sections.
  - Supports optimistic `Not interested` hiding.

- `frontend/src/recommendations/api.ts`
  - Defines recommendation response fields and the event logging client.

- `supabase/migrations/20260502112346_recommendation_cache.sql`
  - Existing cache tables and section constraints for `personal` and `followed_watched`.

- `supabase/migrations/20260515073744_recommendation_hybrid_v1_schema.sql`
  - Adds `recommendation_events` and `recommendation_item_neighbors`.
  - Enables RLS and grants backend role access.

## Current Algorithm Before Hybrid V1

The original recommender was useful but narrow:

1. Load the user's library.
2. Convert status, score, and favorite into genre weights.
3. Select top genres.
4. Call TMDB discover for those genres and media types.
5. Score candidates mostly by genre affinity, rating, and vote confidence.
6. Load followed-user candidates separately.
7. Cache `personal` and `followed_watched` for 12 hours.

The original system had these limitations:

- It over-relied on TMDB popularity and page-one discover results.
- It had no item-item collaborative signal beyond explicit follows.
- It had no impression, open, hide, or not-interested feedback loop.
- It could not prove quality gains because no offline evaluator existed.
- It did not explicitly manage diversity, novelty, or source balance.
- It did not reduce TMDB calls for warm users with enough local data.
- It did not preserve reason/source metadata in a structured way.

## Research-Backed Architecture Choice

The V2 direction follows the common production recommendation architecture:

1. Candidate generation
2. Scoring/ranking
3. Reranking/filtering
4. Feedback capture
5. Evaluation and rollout

Google's recommendation guidance describes the split between candidate generation, scoring, and reranking. TensorFlow Recommenders and Microsoft Recommenders provide useful long-term patterns for ranking and evaluation. LightFM and ALS are good later options for hybrid/collaborative models. Supabase pgvector is useful once semantic content embeddings are justified by metrics.

For QuackTrack now, the best fit remains Spring/Postgres Hybrid V1 because:

- Explicit user signals are already in Postgres.
- The local `media` catalog exists and is growing.
- The backend already owns auth and direct database access.
- The Browse endpoint already has a cache contract.
- A separate ML service would add operational cost before the app has enough feedback data.

## Recommendation Surface Contract

Keep `GET /api/recommendations/browse` backward compatible:

```json
{
  "generatedAt": "2026-05-15T07:00:00Z",
  "recommendedForYou": [],
  "peopleYouFollowWatched": []
}
```

Each `RecommendationItemResponse` keeps existing fields:

- `id`
- `mediaType`
- `title`
- `releaseYear`
- `posterPath`
- `backdropPath`
- `genreNames`
- `rating10`
- `communityScore100`
- `voteCount`
- `reason`
- `sourceCount`

Hybrid V1 adds optional-compatible fields:

- `reasonCode`
- `sourceTypes`
- `exploration`

The frontend should treat these fields as optional because cached baseline rows and older API responses may not carry them.

## Feedback Event Contract

Endpoint:

`POST /api/recommendations/events`

Request:

```json
{
  "eventType": "impression",
  "mediaType": "movie",
  "tmdbId": 101,
  "section": "personal",
  "rank": 1,
  "reasonCode": "because_genre",
  "requestId": "11111111-1111-1111-1111-111111111111"
}
```

Allowed events:

- `impression`
- `open`
- `add_to_library`
- `favorite`
- `hide`
- `not_interested`

Rules:

- Anonymous requests are rejected.
- Unsupported event types return bad request.
- Duplicate impressions with the same user, request id, media, variant, and rank are ignored.
- Library writes remain in existing library endpoints.

## Database Model

### `public.recommendation_events`

Purpose:

- Store event-level feedback for ranking, suppression, evaluation, and future model training.

Columns:

- `id uuid primary key default gen_random_uuid()`
- `user_id uuid not null references public.users(id) on delete cascade`
- `event_type text not null`
- `media_type public.media_type not null`
- `media_variant public.media_variant not null default 'main'`
- `tmdb_id bigint not null`
- `section text`
- `rank integer`
- `reason_code text`
- `request_id uuid`
- `metadata jsonb not null default '{}'::jsonb`
- `created_at timestamptz not null default now()`

Indexes:

- `(user_id, created_at desc, id desc)` for signal loading.
- `(media_type, media_variant, tmdb_id, created_at desc, id desc)` for item feedback analytics.
- Partial `(request_id)` for duplicate detection and request analysis.

### `public.recommendation_item_neighbors`

Purpose:

- Store aggregate item-item collaborative neighbors generated from co-consumption/co-like patterns.

Columns:

- `seed_media_id uuid not null references public.media(id) on delete cascade`
- `candidate_media_id uuid not null references public.media(id) on delete cascade`
- `similarity_score numeric(9,6) not null`
- `co_user_count integer not null`
- `algorithm_version text not null default 'hybrid_v1_item_knn'`
- `refreshed_at timestamptz not null default now()`
- `metadata jsonb not null default '{}'::jsonb`

Indexes:

- Primary key `(seed_media_id, candidate_media_id)`.
- `(seed_media_id, similarity_score desc, co_user_count desc)` for candidate generation.
- `(candidate_media_id)` for diagnostics and reverse lookup.

### RLS And Grants

Both new tables have RLS enabled. QuackTrack uses backend-owned auth and direct database access, so policies grant all operations only to `quacktrack_app`. No browser Supabase access is introduced.

## Candidate Generation

V2 should continue four candidate sources.

### Local Catalog

Source:

- `public.media`

Filters:

- `media_variant = 'main'`
- not adult
- not in viewer library
- not explicitly hidden or not interested

Ranking before shared ranker:

- high vote count
- high rating
- recent update as a tie breaker

Role:

- Main warm-path content source.
- Reduces TMDB dependency.

### Collaborative Item Neighbors

Source:

- `public.recommendation_item_neighbors`

Seeds:

- liked titles from library
- titles opened or added from recommendations
- favorites
- completed titles with high scores

Candidate filter:

- exclude viewer library
- exclude negative signals
- only `co_user_count >= 3` in refresh job output

Role:

- Capture "people who liked this also liked that" behavior without a full ML service.

### Social Candidates

Source:

- followed users' positive library items

Positive social signals:

- completed
- favorite
- score >= 7

Ordering:

- follower support
- average score
- favorite support
- recency

Role:

- Keep the existing social value proposition.
- Preserve personalized reasons like "Watched by Goose Fan".

### TMDB Fallback

Source:

- TMDB discover

Rules:

- Use only when local plus collaborative pools are sparse.
- Limit to top 3 genres.
- Query movie and TV.
- One page per genre/media type.
- Cache genre maps.

Role:

- Cold-start and sparse-catalog fallback, not the primary warm path.

## Signal Builder

Positive signals:

- favorite
- score >= 7
- completed
- rewatch
- recommendation open
- recommendation add-to-library
- recommendation favorite

Negative signals:

- dropped
- score <= 4
- hide
- not_interested

Weighting:

- Keep explicit library signals stronger than implicit recommendation events.
- Apply a 180-day half-life for future event aggregation.
- Treat hide/not-interested as item-level suppressions first.
- Treat repeated negative signals in a genre as a genre penalty only after there is enough support.

Future V2 improvement:

- Add event-derived genre adjustments by joining events to `public.media`.
- Add season-level and rewatch signals directly to the profile.
- Add review sentiment and review target type to taste profile.

## Shared Ranker

Formula:

`100 * (0.38 taste + 0.27 collaborative + 0.17 quality + 0.10 social + 0.05 freshness + 0.03 exploration) - penalties`

Components:

- `taste`: normalized genre affinity from the user taste profile.
- `collaborative`: item-neighbor similarity and co-user support.
- `quality`: Bayesian rating with `m = 250` and global mean from local media.
- `social`: follower support, friend scores, favorite support, and recency.
- `freshness`: recent release/current-year boost.
- `exploration`: small boost for plausible but less obvious picks.

Penalties:

- low vote confidence
- repeated source type
- repeated primary genre
- known negative item
- fully suppressed genre
- already tracked title

## Diversity Reranking

V2 should use MMR-style reranking, but the current deterministic constraint pass is a good first approximation.

Top-10 constraints:

- max 3 items from the same primary genre when the pool has enough alternatives
- max 7 from the same media type when both movie and TV candidates exist
- max 6 from the same source type when alternatives exist
- include at least one explore item if its score is within 15 percent of rank 10

Future V2 improvement:

- Replace simple constraints with a true MMR objective:
  - relevance score from ranker
  - novelty penalty for same genre/media/source
  - optional popularity penalty
  - optional creator/cast/network diversity once those are local fields

## Cache Design

Keep the existing cache tables:

- `recommendation_cache_runs`
- `recommendation_cache_items`

Keep existing sections for now:

- `personal`
- `followed_watched`

Do not create a third cached section until the frontend needs a separate Explore shelf. For now, exploration is an item-level flag in `recommendedForYou`.

Metadata:

- store `reasonCode`
- store `sourceTypes`
- store `exploration`

Future V2 improvement:

- store algorithm version
- store candidate counts by source
- store ranker component scores for debugging
- store generation latency and TMDB call count
- store shadow comparison metrics

## Frontend UX

Browse should remain visually stable.

Current V1 behavior:

- Logs impressions when recommendation cards render in the visible filtered recommendation sections.
- Logs `open` when a recommendation card is clicked.
- Adds `Not interested` only on recommendation cards.
- Optimistically removes not-interested cards.
- Invalidates `['recommendations', 'browse']` after feedback.

V2 UX improvements:

- Add a compact overflow action instead of always-visible text if the card feels crowded.
- Add a lightweight "Undo" affordance after hiding.
- Consider reason labels driven by `reasonCode`, not raw server text.
- Keep public catalog cards free of recommendation feedback controls.

## Offline Evaluation

Users eligible for evaluation:

- at least 8 positive interactions

Holdout:

- hide the most recent 20 percent positive interactions

Metrics:

- Recall@10
- NDCG@10
- HitRate@10
- catalog coverage
- primary genre diversity
- average popularity
- p95 generation time
- TMDB calls per refresh

Acceptance threshold:

- V2 must beat baseline on Recall@10 or NDCG@10.
- V2 must not reduce coverage or genre diversity.
- Warm authenticated Browse generation p95 should stay under 750ms.
- TMDB calls per refresh should decrease for warm users.

## Shadow Rollout

Flags:

- `APP_RECOMMENDATIONS_HYBRID_V1_ENABLED=true`
- `APP_RECOMMENDATIONS_SHADOW_COMPARE=false`

Rollout stages:

1. Baseline only, collect feedback.
2. Shadow Hybrid V1 generation, return baseline.
3. Write shadow metrics and compare.
4. Enable Hybrid V1 for internal/admin users.
5. Enable Hybrid V1 for a small percentage of active users.
6. Enable Hybrid V1 generally after metrics pass.

Logging per refresh:

- user id hash
- cache hit/miss
- generation ms
- candidate counts by source
- final source mix
- top reason codes
- TMDB call count
- baseline vs Hybrid V1 metric summary when shadow mode is active

## Scheduled Item Neighbor Refresh

V2 needs a safe aggregate refresh routine.

Inputs:

- positive library entries
- favorites
- high scores
- completed rewatches
- add-to-library from recommendation events

Candidate pairs:

- item pairs liked by the same users
- require at least 3 co-users
- compute similarity with co-user support and optional cosine/Jaccard-style normalization

Storage:

- upsert into `recommendation_item_neighbors`
- set `algorithm_version`
- set `refreshed_at`
- include aggregate debug metadata

Safety:

- no user-level raw data in neighbor table
- no destructive refresh until an additive temp-table strategy is reviewed
- if replacing rows, prefer transaction-scoped staging plus upsert/delete only for a specific `algorithm_version`

## Test Plan

Backend:

- baseline engine preserves existing recommendation behavior
- Hybrid V1 flag uses hybrid engine and avoids TMDB fallback when local/collaborative pool is warm
- ranker prefers strong collaborative similarity over generic popularity
- ranker suppresses negative media signals
- reranker limits repeated genre/source/media type when possible
- feedback endpoint rejects anonymous requests
- feedback service rejects invalid event types
- duplicate impressions are ignored
- evaluator computes Recall@10, HitRate@10, NDCG@10, coverage, and diversity
- JDBC store SQL covers local catalog, item neighbors, event loading, and event writes

Frontend:

- authenticated Browse logs impressions
- recommendation open logs `open`
- Not interested hides item and posts feedback
- anonymous Browse does not request personalized recommendations
- filters still apply to personalized sections
- public catalog cards do not show recommendation feedback controls

Database:

- migration applies locally first
- migration applies remotely only after local verification
- tables exist
- RLS enabled
- policies present
- grants present
- indexes present
- security advisors clean
- performance advisor findings on new unused indexes are treated as expected until workload exists

## Non-Goals

- No Python ML service in this phase.
- No TensorFlow, LightFM, Merlin, or ALS deployment yet.
- No pgvector embeddings yet.
- No browser-side Supabase access.
- No edge caching of personalized recommendations.
- No destructive migration history repair.
- No dropping existing recommendation cache tables or constraints in the schema-prep pass.

## Future ML Path

Move beyond Hybrid V1 only after there is enough feedback volume.

Candidate future steps:

1. Export event and library signals into an offline training dataset.
2. Try ALS or LightFM for collaborative/hybrid retrieval.
3. Compare against current Hybrid V1 with Recall@10 and NDCG@10.
4. Add pgvector title/content embeddings for semantic fallback if content gaps remain.
5. Introduce a lightweight model artifact loaded by Spring before adding a separate service.
6. Add a separate ML service only if model size, retraining, or latency requires it.

## Sources

- Google recommendation architecture: https://developers.google.com/machine-learning/recommendation/overview/types
- Google scoring guidance: https://developers.google.com/machine-learning/recommendation/dnn/scoring
- TensorFlow Recommenders: https://www.tensorflow.org/recommenders
- Microsoft Recommenders metrics: https://microsoft-recommenders.readthedocs.io/en/latest/evaluation.html
- LightFM docs: https://making.lyst.com/lightfm/docs/
- Implicit ALS docs: https://benfred.github.io/implicit/api/models/cpu/als.html
- Supabase pgvector docs: https://supabase.com/docs/guides/database/extensions/pgvector
- Supabase Cron docs: https://supabase.com/docs/guides/cron
