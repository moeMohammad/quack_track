package postgres

import (
	"context"
	"errors"
	"quacktrack/backend/internal/feed"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Store) FindActor(ctx context.Context, userID string) (feed.Actor, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, username, avatar_url, role::text, is_active
		from public.users
		where id = $1::uuid
		limit 1
	`, userID)
	actor, err := scanFeedActor(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return feed.Actor{}, false, nil
	}
	if err != nil {
		return feed.Actor{}, false, err
	}
	return actor, true, nil
}

func (s *Store) PersistPost(ctx context.Context, post feed.Post) (feed.Post, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.posts (id, user_id, media_id, body, created_at)
		values ($1::uuid, $2::uuid, $3::uuid, $4, coalesce($5::timestamptz, now()))
		returning id::text, user_id::text, media_id::text, body, created_at
	`, post.ID, post.UserID, post.MediaID, post.Body, nullableTime(post.CreatedAt))
	return scanPost(row)
}

func (s *Store) ListFeed(ctx context.Context, viewerID *string, following bool, types feed.FeedTypeSet, limit int, offset int) ([]feed.FeedItem, error) {
	allTypes := types.Post && types.Review && types.Status
	var (
		query string
		args  []any
	)
	if allTypes {
		followingFilter := ""
		if following {
			followingFilter = `
				and (
					f.actor_id = $1::uuid
					or exists (
						select 1
						from public.follows fl
						where fl.follower_id = $1::uuid
							and fl.followee_id = f.actor_id
					)
				)`
		}
		query = `
		with page_items as (
			select
				f.feed_item_id, f.feed_item_type, f.actor_id, f.media_id, f.post_id,
				f.activity_event_id, f.body, f.activity_type, f.metadata,
				f.season_number, f.episode_number, f.created_at,
				u.username as actor_username, u.avatar_url as actor_avatar, u.role::text as actor_role,
				ae.review_id
			from public.feed_items_v f
			join public.users u on u.id = f.actor_id
			left join public.activity_events ae on ae.id = f.activity_event_id
			left join public.reviews rv on rv.id = ae.review_id
			where (f.feed_item_type = 'post' or f.post_id is null)
				and u.is_active = true
				and (
					f.activity_type is distinct from 'review_published'::public.activity_type
					or (rv.id is not null and rv.deleted_at is null)
				)` + followingFilter + `
			order by f.created_at desc
			limit $2 offset $3
		)
		select
			f.feed_item_id::text, f.feed_item_type, f.actor_id::text,
			f.actor_username, f.actor_avatar, f.actor_role,
			m.media_type::text as m_type, m.tmdb_id as m_tmdb, m.title as m_title, m.poster_path as m_poster,
			m.media_variant::text as m_variant,
			f.body,
			coalesce(f.activity_type, generated_post_activity.activity_type)::text as activity_type,
			f.review_id::text as review_id,
			case
				when f.activity_type = 'review_published'::public.activity_type
					and f.metadata ->> 'scope' in ('season', 'episode')
				then nullif(f.metadata ->> 'seasonNumber', '')::integer
				else f.season_number
			end as season_number,
			case
				when f.activity_type = 'review_published'::public.activity_type
					and f.metadata ->> 'scope' = 'episode'
				then nullif(f.metadata ->> 'episodeNumber', '')::integer
				else f.episode_number
			end as episode_number,
			f.created_at,
			(select count(*) from public.reactions r where r.post_id = f.post_id and r.target_type = 'post'::public.content_target_type and r.reaction_type = 'like'::public.reaction_type)::bigint as like_count,
			(
				select count(*)
				from public.comments c
				join public.users ca on ca.id = c.author_id
				where c.post_id = f.post_id
					and c.deleted_at is null
					and ca.is_active = true
			)::bigint as comment_count,
			exists (
				select 1
				from public.reactions vr
				where vr.post_id = f.post_id
					and vr.target_type = 'post'::public.content_target_type
					and vr.user_id = $1::uuid
					and vr.reaction_type = 'like'::public.reaction_type
			) as liked_by_viewer
		from page_items f
		left join public.media m on m.id = f.media_id
		left join lateral (
			select pae.activity_type
			from public.activity_events pae
			where pae.post_id = f.post_id
				and f.feed_item_type = 'post'
				and pae.activity_type <> 'post_created'::public.activity_type
			order by pae.created_at desc
			limit 1
		) generated_post_activity on true
		order by f.created_at desc`
		args = []any{viewerID, limit, offset}
	} else {
		followingFilter := ""
		if following {
			followingFilter = `
				and (
					f.actor_id = $1::uuid
					or exists (
						select 1
						from public.follows fl
						where fl.follower_id = $1::uuid
							and fl.followee_id = f.actor_id
					)
				)`
		}
		query = `
		with page_items as (
			select
				f.feed_item_id, f.feed_item_type, f.actor_id, f.media_id, f.post_id,
				f.activity_event_id, f.body, f.activity_type, f.metadata,
				f.season_number, f.episode_number, f.created_at,
				u.username as actor_username, u.avatar_url as actor_avatar, u.role::text as actor_role,
				ae.review_id,
				generated_post_activity.activity_type as generated_activity_type
			from public.feed_items_v f
			join public.users u on u.id = f.actor_id
			left join public.activity_events ae on ae.id = f.activity_event_id
			left join lateral (
				select pae.activity_type
				from public.activity_events pae
				where pae.post_id = f.post_id
					and f.feed_item_type = 'post'
					and pae.activity_type <> 'post_created'::public.activity_type
				order by pae.created_at desc
				limit 1
			) generated_post_activity on true
			left join public.reviews rv on rv.id = ae.review_id
			where (f.feed_item_type = 'post' or f.post_id is null)
				and u.is_active = true
				and (
					f.activity_type is distinct from 'review_published'::public.activity_type
					or (rv.id is not null and rv.deleted_at is null)
				)` + followingFilter + `
				and (
					($2::boolean and f.feed_item_type = 'post' and generated_post_activity.activity_type is null)
					or ($3::boolean and coalesce(f.activity_type, generated_post_activity.activity_type) = 'review_published'::public.activity_type)
					or (
						$4::boolean
						and coalesce(f.activity_type, generated_post_activity.activity_type) is distinct from 'review_published'::public.activity_type
						and not (f.feed_item_type = 'post' and generated_post_activity.activity_type is null)
					)
				)
			order by f.created_at desc
			limit $5 offset $6
		)
		select
			f.feed_item_id::text, f.feed_item_type, f.actor_id::text,
			f.actor_username, f.actor_avatar, f.actor_role,
			m.media_type::text as m_type, m.tmdb_id as m_tmdb, m.title as m_title, m.poster_path as m_poster,
			m.media_variant::text as m_variant,
			f.body,
			coalesce(f.activity_type, f.generated_activity_type)::text as activity_type,
			f.review_id::text as review_id,
			case
				when f.activity_type = 'review_published'::public.activity_type
					and f.metadata ->> 'scope' in ('season', 'episode')
				then nullif(f.metadata ->> 'seasonNumber', '')::integer
				else f.season_number
			end as season_number,
			case
				when f.activity_type = 'review_published'::public.activity_type
					and f.metadata ->> 'scope' = 'episode'
				then nullif(f.metadata ->> 'episodeNumber', '')::integer
				else f.episode_number
			end as episode_number,
			f.created_at,
			(select count(*) from public.reactions r where r.post_id = f.post_id and r.target_type = 'post'::public.content_target_type and r.reaction_type = 'like'::public.reaction_type)::bigint as like_count,
			(
				select count(*)
				from public.comments c
				join public.users ca on ca.id = c.author_id
				where c.post_id = f.post_id
					and c.deleted_at is null
					and ca.is_active = true
			)::bigint as comment_count,
			exists (
				select 1
				from public.reactions vr
				where vr.post_id = f.post_id
					and vr.target_type = 'post'::public.content_target_type
					and vr.user_id = $1::uuid
					and vr.reaction_type = 'like'::public.reaction_type
			) as liked_by_viewer
		from page_items f
		left join public.media m on m.id = f.media_id
		order by f.created_at desc`
		args = []any{viewerID, types.Post, types.Review, types.Status, limit, offset}
	}

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []feed.FeedItem{}
	for rows.Next() {
		item, err := scanFeedItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) GetPost(ctx context.Context, viewerID *string, postID string) (feed.FeedItem, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select
			p.id::text as feed_item_id, 'post' as feed_item_type, p.user_id::text as actor_id,
			u.username as actor_username, u.avatar_url as actor_avatar, u.role::text as actor_role,
			m.media_type::text as m_type, m.tmdb_id as m_tmdb, m.title as m_title, m.poster_path as m_poster,
			m.media_variant::text as m_variant,
			p.body, generated_post_activity.activity_type::text as activity_type,
			null::text as review_id, null::integer as season_number, null::integer as episode_number,
			p.created_at,
			(select count(*) from public.reactions r where r.post_id = p.id and r.reaction_type = 'like')::bigint as like_count,
			(
				select count(*)
				from public.comments c
				join public.users ca on ca.id = c.author_id
				where c.post_id = p.id
					and c.deleted_at is null
					and ca.is_active = true
			)::bigint as comment_count,
			exists (
				select 1
				from public.reactions vr
				where vr.post_id = p.id
					and vr.user_id = $1::uuid
					and vr.reaction_type = 'like'
			) as liked_by_viewer
		from public.posts p
		join public.users u on u.id = p.user_id
		left join public.media m on m.id = p.media_id
		left join lateral (
			select ae.activity_type
			from public.activity_events ae
			where ae.post_id = p.id
				and ae.activity_type <> 'post_created'::public.activity_type
			order by ae.created_at desc
			limit 1
		) generated_post_activity on true
		where p.id = $2::uuid
			and p.deleted_at is null
			and u.is_active = true
	`, viewerID, postID)
	item, err := scanFeedItem(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return feed.FeedItem{}, false, nil
	}
	if err != nil {
		return feed.FeedItem{}, false, err
	}
	return item, true, nil
}

func (s *Store) FindPostTarget(ctx context.Context, postID string) (feed.PostTarget, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select p.id::text, p.user_id::text, p.body
		from public.posts p
		join public.users u on u.id = p.user_id
		where p.id = $1::uuid
			and p.deleted_at is null
			and u.is_active = true
	`, postID)
	var target feed.PostTarget
	if err := row.Scan(&target.ID, &target.AuthorID, &target.Body); errors.Is(err, pgx.ErrNoRows) {
		return feed.PostTarget{}, false, nil
	} else if err != nil {
		return feed.PostTarget{}, false, err
	}
	return target, true, nil
}

func (s *Store) LikePost(ctx context.Context, userID string, postID string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		insert into public.reactions (user_id, target_type, post_id, reaction_type)
		values ($1::uuid, 'post'::public.content_target_type, $2::uuid, 'like'::public.reaction_type)
		on conflict do nothing
	`, userID, postID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) UnlikePost(ctx context.Context, userID string, postID string) error {
	_, err := s.pool.Exec(ctx, `
		delete from public.reactions
		where user_id = $1::uuid
			and post_id = $2::uuid
			and reaction_type = 'like'::public.reaction_type
	`, userID, postID)
	return err
}

func (s *Store) CountPostComments(ctx context.Context, postID string) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `
		select count(*)::bigint
		from public.comments c
		join public.users a on a.id = c.author_id
		where c.post_id = $1::uuid
			and c.deleted_at is null
			and a.is_active = true
	`, postID).Scan(&count)
	return count, err
}

func (s *Store) ListPostComments(ctx context.Context, postID string, limit int, offset int, recent bool) ([]feed.Comment, error) {
	direction := "asc"
	if recent {
		direction = "desc"
	}
	rows, err := s.pool.Query(ctx, `
		select
			c.id::text, c.parent_comment_id::text, c.body, c.created_at,
			a.id::text as author_id, a.username as author_username, a.avatar_url as author_avatar, a.role::text as author_role,
			r.id::text as reply_to_id, r.username as reply_to_username, r.avatar_url as reply_to_avatar, r.role::text as reply_to_role
		from public.comments c
		join public.users a on a.id = c.author_id
		left join public.users r on r.id = c.reply_to_user_id
		where c.post_id = $1::uuid
			and c.deleted_at is null
			and a.is_active = true
		order by c.created_at `+direction+`, c.id `+direction+`
		limit $2 offset $3
	`, postID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	comments := []feed.Comment{}
	for rows.Next() {
		comment, err := scanFeedComment(rows)
		if err != nil {
			return nil, err
		}
		comments = append(comments, comment)
	}
	return comments, rows.Err()
}

func (s *Store) FindCommentReplyTarget(ctx context.Context, postID string, commentID string) (feed.Actor, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select u.id::text, u.username, u.avatar_url, u.role::text, u.is_active
		from public.comments c
		join public.users u on u.id = c.author_id
		where c.id = $1::uuid
			and c.post_id = $2::uuid
			and c.deleted_at is null
			and u.is_active = true
	`, commentID, postID)
	actor, err := scanFeedActor(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return feed.Actor{}, false, nil
	}
	if err != nil {
		return feed.Actor{}, false, err
	}
	return actor, true, nil
}

func (s *Store) PersistComment(ctx context.Context, comment feed.Comment) (feed.Comment, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.comments (
			id, author_id, target_type, post_id, parent_comment_id, reply_to_user_id, body, created_at
		)
		values ($1::uuid, $2::uuid, 'post'::public.content_target_type, $3::uuid, $4::uuid, $5::uuid, $6, coalesce($7::timestamptz, now()))
		returning id::text, post_id::text, parent_comment_id::text, reply_to_user_id::text, body, created_at
	`, comment.ID, comment.Author.ID, comment.PostID, comment.ParentCommentID, comment.ReplyToUserID, comment.Body, nullableTime(comment.CreatedAt))
	saved := comment
	var createdAt pgtype.Timestamptz
	if err := row.Scan(&saved.ID, &saved.PostID, &saved.ParentCommentID, &saved.ReplyToUserID, &saved.Body, &createdAt); err != nil {
		return feed.Comment{}, err
	}
	if createdAt.Valid {
		saved.CreatedAt = createdAt.Time
	}
	return saved, nil
}

func (s *Store) CreateNotification(ctx context.Context, notification feed.Notification) error {
	if notification.RecipientID == "" || notification.RecipientID == notification.ActorID {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		insert into public.notifications (
			recipient_id, actor_id, notification_type, post_id, comment_id, preview
		)
		values ($1::uuid, $2::uuid, $3::public.notification_type, $4::uuid, $5::uuid, $6)
	`, notification.RecipientID, notification.ActorID, notification.NotificationType, notification.PostID, notification.CommentID, notification.Preview)
	return err
}

func scanFeedActor(row rowScanner) (feed.Actor, error) {
	var actor feed.Actor
	if err := row.Scan(
		&actor.ID,
		&actor.Username,
		&actor.AvatarURL,
		&actor.Role,
		&actor.IsActive,
	); err != nil {
		return feed.Actor{}, err
	}
	return actor, nil
}

func scanPost(row rowScanner) (feed.Post, error) {
	var post feed.Post
	var createdAt pgtype.Timestamptz
	if err := row.Scan(
		&post.ID,
		&post.UserID,
		&post.MediaID,
		&post.Body,
		&createdAt,
	); err != nil {
		return feed.Post{}, err
	}
	if createdAt.Valid {
		post.CreatedAt = createdAt.Time
	}
	return post, nil
}

func scanFeedItem(row rowScanner) (feed.FeedItem, error) {
	var item feed.FeedItem
	var mediaType *string
	var mediaTMDB pgtype.Int8
	var mediaTitle *string
	var mediaPoster *string
	var mediaVariant *string
	var createdAt pgtype.Timestamptz
	if err := row.Scan(
		&item.ID,
		&item.FeedItemType,
		&item.Actor.ID,
		&item.Actor.Username,
		&item.Actor.AvatarURL,
		&item.Actor.Role,
		&mediaType,
		&mediaTMDB,
		&mediaTitle,
		&mediaPoster,
		&mediaVariant,
		&item.Body,
		&item.ActivityType,
		&item.ReviewID,
		&item.SeasonNumber,
		&item.EpisodeNumber,
		&createdAt,
		&item.LikeCount,
		&item.CommentCount,
		&item.LikedByViewer,
	); err != nil {
		return feed.FeedItem{}, err
	}
	item.Actor.IsActive = true
	if createdAt.Valid {
		item.CreatedAt = createdAt.Time
	}
	if mediaType != nil {
		variant := defaultString(pointerString(mediaVariant), "main")
		item.Media = &feed.MediaSummary{
			MediaType:    *mediaType,
			TMDBID:       mediaTMDB.Int64,
			Title:        pointerString(mediaTitle),
			PosterPath:   mediaPoster,
			MediaVariant: variant,
			ParentTitle:  feedParentTitle(variant, mediaTitle),
		}
	}
	return item, nil
}

func scanFeedComment(row rowScanner) (feed.Comment, error) {
	var comment feed.Comment
	var createdAt pgtype.Timestamptz
	var replyID *string
	var replyUsername *string
	var replyAvatar *string
	var replyRole *string
	if err := row.Scan(
		&comment.ID,
		&comment.ParentCommentID,
		&comment.Body,
		&createdAt,
		&comment.Author.ID,
		&comment.Author.Username,
		&comment.Author.AvatarURL,
		&comment.Author.Role,
		&replyID,
		&replyUsername,
		&replyAvatar,
		&replyRole,
	); err != nil {
		return feed.Comment{}, err
	}
	comment.Author.IsActive = true
	if createdAt.Valid {
		comment.CreatedAt = createdAt.Time
	}
	if replyID != nil {
		comment.ReplyToUserID = replyID
		comment.ReplyToUser = &feed.Actor{
			ID:        *replyID,
			Username:  pointerString(replyUsername),
			AvatarURL: replyAvatar,
			Role:      defaultString(pointerString(replyRole), "user"),
			IsActive:  true,
		}
	}
	return comment, nil
}

func feedParentTitle(variant string, title *string) *string {
	if variant != "specials" || title == nil {
		return nil
	}
	const suffix = ": Specials"
	if !strings.HasSuffix(*title, suffix) {
		return nil
	}
	parent := strings.TrimSuffix(*title, suffix)
	return &parent
}
