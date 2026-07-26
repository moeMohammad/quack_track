package postgres

import (
	"context"
	"errors"
	"quacktrack/backend/internal/reviews"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Store) FindReviewUserByID(ctx context.Context, userID string) (reviews.User, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, username, avatar_url, role::text, is_active
		from public.users
		where id = $1::uuid
		limit 1
	`, userID)
	user, err := scanReviewUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return reviews.User{}, false, nil
	}
	if err != nil {
		return reviews.User{}, false, err
	}
	return user, true, nil
}

func (s *Store) FindReviewUserByUsername(ctx context.Context, username string) (reviews.User, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, username, avatar_url, role::text, is_active
		from public.users
		where lower(username) = lower($1)
		limit 1
	`, strings.TrimSpace(username))
	user, err := scanReviewUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return reviews.User{}, false, nil
	}
	if err != nil {
		return reviews.User{}, false, err
	}
	return user, true, nil
}

func (s *Store) FindReviewByID(ctx context.Context, reviewID string) (reviews.Review, bool, error) {
	row := s.pool.QueryRow(ctx, reviewSelectSQL()+`
		where r.id = $1::uuid
			and r.deleted_at is null
		limit 1
	`, reviewID)
	review, err := scanReview(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return reviews.Review{}, false, nil
	}
	if err != nil {
		return reviews.Review{}, false, err
	}
	return review, true, nil
}

func (s *Store) FindExistingReview(ctx context.Context, userID string, mediaID string, target reviews.ReviewTarget) (reviews.Review, bool, error) {
	row := s.pool.QueryRow(ctx, reviewSelectSQL()+`
		where r.user_id = $1::uuid
			and r.media_id = $2::uuid
			and r.target_type = $3
			and coalesce(r.season_number, 0) = $4
			and coalesce(r.episode_number, 0) = $5
			and r.deleted_at is null
		limit 1
	`, userID, mediaID, target.TargetType, intPointerValue(target.SeasonNumber), intPointerValue(target.EpisodeNumber))
	review, err := scanReview(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return reviews.Review{}, false, nil
	}
	if err != nil {
		return reviews.Review{}, false, err
	}
	return review, true, nil
}

func (s *Store) SaveReview(ctx context.Context, review reviews.Review) (reviews.Review, error) {
	var row pgx.Row
	if review.ID == "" {
		row = s.pool.QueryRow(ctx, `
			insert into public.reviews (
				user_id, media_id, target_type, season_number, episode_number, sentiment, body
			)
			values ($1::uuid, $2::uuid, $3, $4, $5, $6, $7)
			returning id::text, user_id::text, media_id::text, target_type,
				season_number, episode_number, sentiment, body, created_at, updated_at,
				coalesce(visibility::text, 'public') as visibility
		`, review.UserID, review.MediaID, review.TargetType, review.SeasonNumber, review.EpisodeNumber, review.Sentiment, review.Body)
	} else {
		row = s.pool.QueryRow(ctx, `
			update public.reviews
			set body = $1,
				sentiment = $2,
				updated_at = now()
			where id = $3::uuid
				and deleted_at is null
			returning id::text, user_id::text, media_id::text, target_type,
				season_number, episode_number, sentiment, body, created_at, updated_at,
				coalesce(visibility::text, 'public') as visibility
		`, review.Body, review.Sentiment, review.ID)
	}
	return scanReview(row)
}

func (s *Store) CreateReviewActivity(ctx context.Context, activity reviews.ReviewActivity) error {
	_, err := s.pool.Exec(ctx, `
		insert into public.activity_events (
			actor_id, activity_type, media_id, review_id, season_number, episode_number, metadata
		)
		values ($1::uuid, $2::public.activity_type, $3::uuid, $4::uuid, $5, $6, $7::jsonb)
	`, activity.ActorID, activity.ActivityType, activity.MediaID, activity.ReviewID, activity.SeasonNumber, activity.EpisodeNumber, activity.Metadata)
	return err
}

func (s *Store) ListReviewsByTarget(ctx context.Context, mediaID string, target reviews.ReviewTarget) ([]reviews.Review, error) {
	rows, err := s.pool.Query(ctx, reviewSelectSQL()+`
		where r.media_id = $1::uuid
			and r.target_type = $2
			and coalesce(r.season_number, 0) = $3
			and coalesce(r.episode_number, 0) = $4
			and r.deleted_at is null
	`, mediaID, target.TargetType, intPointerValue(target.SeasonNumber), intPointerValue(target.EpisodeNumber))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReviews(rows)
}

func (s *Store) ListReviewsByUser(ctx context.Context, userID string) ([]reviews.Review, error) {
	rows, err := s.pool.Query(ctx, reviewSelectSQL()+`
		where r.user_id = $1::uuid
			and r.deleted_at is null
		order by r.updated_at desc, r.created_at desc
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReviews(rows)
}

func (s *Store) SetReviewVote(ctx context.Context, userID string, reviewID string, vote string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	if _, err := tx.Exec(ctx, `
		delete from public.reactions
		where user_id = $1::uuid
			and review_id = $2::uuid
			and reaction_type::text in ('upvote', 'downvote')
	`, userID, reviewID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		insert into public.reactions (user_id, target_type, review_id, reaction_type)
		values ($1::uuid, 'review'::public.content_target_type, $2::uuid, $3::public.reaction_type)
	`, userID, reviewID, vote); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) ClearReviewVote(ctx context.Context, userID string, reviewID string) error {
	_, err := s.pool.Exec(ctx, `
		delete from public.reactions
		where user_id = $1::uuid
			and review_id = $2::uuid
			and reaction_type::text in ('upvote', 'downvote')
	`, userID, reviewID)
	return err
}

func (s *Store) ReviewVoteCounts(ctx context.Context, reviewID string) (int64, int64, error) {
	row := s.pool.QueryRow(ctx, `
		select
			count(*) filter (where reaction_type::text = 'upvote')::bigint as upvote_count,
			count(*) filter (where reaction_type::text = 'downvote')::bigint as downvote_count
		from public.reactions
		where review_id = $1::uuid
			and reaction_type::text in ('upvote', 'downvote')
	`, reviewID)
	var upvotes int64
	var downvotes int64
	if err := row.Scan(&upvotes, &downvotes); err != nil {
		return 0, 0, err
	}
	return upvotes, downvotes, nil
}

func (s *Store) ViewerVote(ctx context.Context, userID string, reviewID string) (*string, error) {
	row := s.pool.QueryRow(ctx, `
		select reaction_type::text
		from public.reactions
		where user_id = $1::uuid
			and review_id = $2::uuid
			and reaction_type::text in ('upvote', 'downvote')
		limit 1
	`, userID, reviewID)
	var vote string
	if err := row.Scan(&vote); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return &vote, nil
}

func scanReviewUser(row rowScanner) (reviews.User, error) {
	var user reviews.User
	err := row.Scan(
		&user.ID,
		&user.Username,
		&user.AvatarURL,
		&user.Role,
		&user.IsActive,
	)
	if err != nil {
		return reviews.User{}, err
	}
	return user, nil
}

func scanReview(row rowScanner) (reviews.Review, error) {
	var review reviews.Review
	var createdAt pgtype.Timestamptz
	var updatedAt pgtype.Timestamptz
	err := row.Scan(
		&review.ID,
		&review.UserID,
		&review.MediaID,
		&review.TargetType,
		&review.SeasonNumber,
		&review.EpisodeNumber,
		&review.Sentiment,
		&review.Body,
		&createdAt,
		&updatedAt,
		&review.Visibility,
	)
	if err != nil {
		return reviews.Review{}, err
	}
	if createdAt.Valid {
		review.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		review.UpdatedAt = updatedAt.Time
	}
	if review.Visibility == "" {
		review.Visibility = "public"
	}
	return review, nil
}

func scanReviews(rows pgx.Rows) ([]reviews.Review, error) {
	reviewsList := []reviews.Review{}
	for rows.Next() {
		review, err := scanReview(rows)
		if err != nil {
			return nil, err
		}
		reviewsList = append(reviewsList, review)
	}
	return reviewsList, rows.Err()
}

func reviewSelectSQL() string {
	return `
		select r.id::text, r.user_id::text, r.media_id::text, r.target_type,
			r.season_number, r.episode_number, r.sentiment, r.body,
			r.created_at, r.updated_at, coalesce(r.visibility::text, 'public') as visibility
		from public.reviews r
	`
}

func intPointerValue(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}
