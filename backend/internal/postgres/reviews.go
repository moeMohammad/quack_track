package postgres

import (
	"context"
	"errors"
	"quacktrack/backend/internal/library"
	"quacktrack/backend/internal/reviews"
	"strings"
	"time"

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

const reviewWilsonSQL = `
	case
		when coalesce(v.upvote_count, 0) + coalesce(v.downvote_count, 0) = 0 then 0.0::float8
		else (
			(
				(coalesce(v.upvote_count, 0)::float8 / (coalesce(v.upvote_count, 0) + coalesce(v.downvote_count, 0)))
				+ 3.8416 / (2.0 * (coalesce(v.upvote_count, 0) + coalesce(v.downvote_count, 0)))
				- 1.96 * sqrt(
					(
						(coalesce(v.upvote_count, 0)::float8 / (coalesce(v.upvote_count, 0) + coalesce(v.downvote_count, 0)))
						* (1.0 - (coalesce(v.upvote_count, 0)::float8 / (coalesce(v.upvote_count, 0) + coalesce(v.downvote_count, 0))))
						+ 3.8416 / (4.0 * (coalesce(v.upvote_count, 0) + coalesce(v.downvote_count, 0)))
					) / (coalesce(v.upvote_count, 0) + coalesce(v.downvote_count, 0))
				)
			) / (1.0 + 3.8416 / (coalesce(v.upvote_count, 0) + coalesce(v.downvote_count, 0)))
		)
	end
`

func (s *Store) ListReviewPageByTarget(ctx context.Context, viewerID *string, media library.Media, target reviews.ReviewTarget, sortField string, limit int, offset int) ([]reviews.ReviewListRow, int64, error) {
	orderBy := reviewWilsonSQL + ` desc, coalesce(v.upvote_count, 0) desc, r.updated_at desc, r.id desc`
	if strings.EqualFold(sortField, "recent") {
		orderBy = `r.updated_at desc, r.id desc`
	}
	rows, err := s.pool.Query(ctx, `
		select
			r.id::text, r.user_id::text, r.media_id::text, r.target_type,
			r.season_number, r.episode_number, r.sentiment, r.body,
			r.created_at, r.updated_at, coalesce(r.visibility::text, 'public') as visibility,
			u.id::text, u.username, u.avatar_url, u.role::text, u.is_active,
			coalesce(v.upvote_count, 0)::bigint,
			coalesce(v.downvote_count, 0)::bigint,
			v.viewer_vote,
			count(*) over()::bigint as total_count
		from public.reviews r
		join public.users u on u.id = r.user_id and u.is_active = true
		left join lateral (
			select
				count(*) filter (where rx.reaction_type = 'upvote'::public.reaction_type)::bigint as upvote_count,
				count(*) filter (where rx.reaction_type = 'downvote'::public.reaction_type)::bigint as downvote_count,
				max(rx.reaction_type::text) filter (where $5::uuid is not null and rx.user_id = $5::uuid) as viewer_vote
			from public.reactions rx
			where rx.review_id = r.id
				and rx.target_type = 'review'::public.content_target_type
				and rx.reaction_type in ('upvote'::public.reaction_type, 'downvote'::public.reaction_type)
		) v on true
		where r.media_id = $1::uuid
			and r.target_type = $2
			and coalesce(r.season_number, 0) = $3
			and coalesce(r.episode_number, 0) = $4
			and r.deleted_at is null
		order by `+orderBy+`
		limit $6 offset $7
	`, media.ID, target.TargetType, intPointerValue(target.SeasonNumber), intPointerValue(target.EpisodeNumber), viewerID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []reviews.ReviewListRow{}
	var total int64
	for rows.Next() {
		var row reviews.ReviewListRow
		var createdAt pgtype.Timestamptz
		var updatedAt pgtype.Timestamptz
		if err := rows.Scan(
			&row.Review.ID,
			&row.Review.UserID,
			&row.Review.MediaID,
			&row.Review.TargetType,
			&row.Review.SeasonNumber,
			&row.Review.EpisodeNumber,
			&row.Review.Sentiment,
			&row.Review.Body,
			&createdAt,
			&updatedAt,
			&row.Review.Visibility,
			&row.Author.ID,
			&row.Author.Username,
			&row.Author.AvatarURL,
			&row.Author.Role,
			&row.Author.IsActive,
			&row.UpvoteCount,
			&row.DownvoteCount,
			&row.ViewerVote,
			&total,
		); err != nil {
			return nil, 0, err
		}
		if createdAt.Valid {
			row.Review.CreatedAt = createdAt.Time
		}
		if updatedAt.Valid {
			row.Review.UpdatedAt = updatedAt.Time
		}
		if row.Review.Visibility == "" {
			row.Review.Visibility = "public"
		}
		row.Media = media
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(items) == 0 && offset > 0 {
		if err := s.pool.QueryRow(ctx, `
			select count(*)
			from public.reviews r
			join public.users u on u.id = r.user_id and u.is_active = true
			where r.media_id = $1::uuid
				and r.target_type = $2
				and coalesce(r.season_number, 0) = $3
				and coalesce(r.episode_number, 0) = $4
				and r.deleted_at is null
		`, media.ID, target.TargetType, intPointerValue(target.SeasonNumber), intPointerValue(target.EpisodeNumber)).Scan(&total); err != nil {
			return nil, 0, err
		}
	}
	return items, total, nil
}

func (s *Store) ListReviewPageByUser(ctx context.Context, viewerID *string, author reviews.User, limit int, offset int) ([]reviews.ReviewListRow, int64, error) {
	rows, err := s.pool.Query(ctx, `
		select
			r.id::text, r.user_id::text, r.media_id::text, r.target_type,
			r.season_number, r.episode_number, r.sentiment, r.body,
			r.created_at, r.updated_at, coalesce(r.visibility::text, 'public') as visibility,
			m.id::text, m.media_type::text, m.tmdb_id, m.media_variant::text,
			m.parent_media_id::text, m.variant_season_number, m.title,
			m.release_date::text, m.release_year, m.poster_path, m.backdrop_path,
			m.rating_10::float8, m.genres,
			coalesce(v.upvote_count, 0)::bigint,
			coalesce(v.downvote_count, 0)::bigint,
			v.viewer_vote,
			count(*) over()::bigint as total_count
		from public.reviews r
		join public.media m on m.id = r.media_id
		left join lateral (
			select
				count(*) filter (where rx.reaction_type = 'upvote'::public.reaction_type)::bigint as upvote_count,
				count(*) filter (where rx.reaction_type = 'downvote'::public.reaction_type)::bigint as downvote_count,
				max(rx.reaction_type::text) filter (where $2::uuid is not null and rx.user_id = $2::uuid) as viewer_vote
			from public.reactions rx
			where rx.review_id = r.id
				and rx.target_type = 'review'::public.content_target_type
				and rx.reaction_type in ('upvote'::public.reaction_type, 'downvote'::public.reaction_type)
		) v on true
		where r.user_id = $1::uuid
			and r.deleted_at is null
		order by r.updated_at desc, r.created_at desc, r.id desc
		limit $3 offset $4
	`, author.ID, viewerID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []reviews.ReviewListRow{}
	var total int64
	for rows.Next() {
		var row reviews.ReviewListRow
		var createdAt pgtype.Timestamptz
		var updatedAt pgtype.Timestamptz
		var releaseDate *string
		if err := rows.Scan(
			&row.Review.ID,
			&row.Review.UserID,
			&row.Review.MediaID,
			&row.Review.TargetType,
			&row.Review.SeasonNumber,
			&row.Review.EpisodeNumber,
			&row.Review.Sentiment,
			&row.Review.Body,
			&createdAt,
			&updatedAt,
			&row.Review.Visibility,
			&row.Media.ID,
			&row.Media.MediaType,
			&row.Media.TMDBID,
			&row.Media.Variant,
			&row.Media.ParentMediaID,
			&row.Media.VariantSeasonNumber,
			&row.Media.Title,
			&releaseDate,
			&row.Media.ReleaseYear,
			&row.Media.PosterPath,
			&row.Media.BackdropPath,
			&row.Media.Rating10,
			&row.Media.Genres,
			&row.UpvoteCount,
			&row.DownvoteCount,
			&row.ViewerVote,
			&total,
		); err != nil {
			return nil, 0, err
		}
		if createdAt.Valid {
			row.Review.CreatedAt = createdAt.Time
		}
		if updatedAt.Valid {
			row.Review.UpdatedAt = updatedAt.Time
		}
		if row.Review.Visibility == "" {
			row.Review.Visibility = "public"
		}
		if releaseDate != nil && *releaseDate != "" {
			if parsed, err := time.Parse(time.DateOnly, *releaseDate); err == nil {
				row.Media.ReleaseDate = &parsed
			}
		}
		if row.Media.Genres == nil {
			row.Media.Genres = []string{}
		}
		row.Author = author
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(items) == 0 && offset > 0 {
		if err := s.pool.QueryRow(ctx, `
			select count(*)
			from public.reviews r
			join public.media m on m.id = r.media_id
			where r.user_id = $1::uuid
				and r.deleted_at is null
		`, author.ID).Scan(&total); err != nil {
			return nil, 0, err
		}
	}
	return items, total, nil
}

func (s *Store) SetReviewVote(ctx context.Context, userID string, reviewID string, vote string) error {
	_, err := s.pool.Exec(ctx, `
		insert into public.reactions (user_id, target_type, review_id, reaction_type)
		values ($1::uuid, 'review'::public.content_target_type, $2::uuid, $3::public.reaction_type)
		on conflict (user_id, review_id) where review_id is not null and target_type = 'review'
		do update set reaction_type = excluded.reaction_type
	`, userID, reviewID, vote)
	return err
}

func (s *Store) ClearReviewVote(ctx context.Context, userID string, reviewID string) error {
	_, err := s.pool.Exec(ctx, `
		delete from public.reactions
		where user_id = $1::uuid
			and review_id = $2::uuid
			and target_type = 'review'::public.content_target_type
			and reaction_type in ('upvote'::public.reaction_type, 'downvote'::public.reaction_type)
	`, userID, reviewID)
	return err
}

func (s *Store) ReviewVoteCounts(ctx context.Context, reviewID string) (int64, int64, error) {
	row := s.pool.QueryRow(ctx, `
		select
			count(*) filter (where reaction_type = 'upvote'::public.reaction_type)::bigint as upvote_count,
			count(*) filter (where reaction_type = 'downvote'::public.reaction_type)::bigint as downvote_count
		from public.reactions
		where review_id = $1::uuid
			and target_type = 'review'::public.content_target_type
			and reaction_type in ('upvote'::public.reaction_type, 'downvote'::public.reaction_type)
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
			and target_type = 'review'::public.content_target_type
			and reaction_type in ('upvote'::public.reaction_type, 'downvote'::public.reaction_type)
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
