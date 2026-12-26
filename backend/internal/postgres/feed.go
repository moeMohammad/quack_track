package postgres

import (
	"context"
	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/feed"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Store) FindActor(ctx context.Context, userID string) (feed.Actor, bool, error) {
	return s.findActor(ctx, `id = $1::uuid`, userID)
}

// findActor backs the public user lookups of the feed, reviews and collections
// stores, whose user types all convert from feed.Actor.
func (s *Store) findActor(ctx context.Context, condition string, arg string) (feed.Actor, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select id::text, username, avatar_url, role::text, is_critic, is_active
		from public.users
		where `+condition+`
		limit 1
	`, arg)
	actor, err := scanFeedActor(row)
	if isUserLookupMiss(err) {
		return feed.Actor{}, false, nil
	}
	return actor, err == nil, err
}

func (s *Store) PersistPost(ctx context.Context, post feed.Post) (feed.Post, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.posts (id, user_id, body, created_at)
		values ($1::uuid, $2::uuid, $3, $4)
		returning id::text, user_id::text, body, created_at
	`, post.ID, post.UserID, post.Body, post.CreatedAt)
	return scanPost(row)
}

func (s *Store) ListFeed(ctx context.Context, viewerID *string, following bool, types feed.FeedTypeSet, limit int, offset int) ([]feed.FeedItem, error) {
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
	args := []any{viewerID, limit, offset}
	typeJoin, typeFilter := "", ""
	if !(types.Post && types.Review && types.Status) {
		args = append(args, types.Post, types.Review, types.Status)
		typeJoin = `
			left join lateral (
				select pae.activity_type
				from public.activity_events pae
				where pae.post_id = f.post_id
					and f.feed_item_type = 'post'
					and pae.activity_type <> 'post_created'::public.activity_type
				order by pae.created_at desc
				limit 1
			) generated_post_activity on true`
		typeFilter = `
				and (
					($4::boolean and f.feed_item_type = 'post' and generated_post_activity.activity_type is null)
					or ($5::boolean and coalesce(f.activity_type, generated_post_activity.activity_type) = 'review_published'::public.activity_type)
					or (
						$6::boolean
						and coalesce(f.activity_type, generated_post_activity.activity_type) is distinct from 'review_published'::public.activity_type
						and not (f.feed_item_type = 'post' and generated_post_activity.activity_type is null)
					)
				)`
	}

	rows, err := s.pool.Query(ctx, `
		with page_items as (
			select
				f.feed_item_id, f.feed_item_type, f.actor_id, f.media_id, f.post_id,
				f.activity_event_id, f.body, f.activity_type, f.metadata,
				f.season_number, f.episode_number, f.created_at,
				u.username as actor_username, u.avatar_url as actor_avatar, u.role::text as actor_role, u.is_critic as actor_is_critic,
				ae.review_id
			from public.feed_items_v f
			join public.users u on u.id = f.actor_id
			left join public.activity_events ae on ae.id = f.activity_event_id
			left join public.reviews rv on rv.id = ae.review_id`+typeJoin+`
			where (f.feed_item_type = 'post' or f.post_id is null)
				and u.is_active = true
				and (
					f.activity_type is distinct from 'review_published'::public.activity_type
					or (rv.id is not null and rv.deleted_at is null)
				)`+followingFilter+typeFilter+`
			order by f.created_at desc
			limit $2 offset $3
		)
		select
			f.feed_item_id::text, f.feed_item_type, f.actor_id::text,
			f.actor_username, f.actor_avatar, f.actor_role, f.actor_is_critic,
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
		order by f.created_at desc
	`, args...)
	return collect(rows, err, scanFeedItem)
}

func (s *Store) GetPost(ctx context.Context, viewerID *string, postID string) (feed.FeedItem, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select
			p.id::text as feed_item_id, 'post' as feed_item_type, p.user_id::text as actor_id,
			u.username as actor_username, u.avatar_url as actor_avatar, u.role::text as actor_role, u.is_critic as actor_is_critic,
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
	return found(scanFeedItem(row))
}

func (s *Store) FindPostTarget(ctx context.Context, postID string) (feed.PostTarget, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select p.user_id::text
		from public.posts p
		join public.users u on u.id = p.user_id
		where p.id = $1::uuid
			and p.deleted_at is null
			and u.is_active = true
	`, postID)
	var target feed.PostTarget
	err := row.Scan(&target.AuthorID)
	return found(target, err)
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
			a.id::text as author_id, a.username as author_username, a.avatar_url as author_avatar, a.role::text as author_role, a.is_critic as author_is_critic,
			r.id::text as reply_to_id, r.username as reply_to_username, r.avatar_url as reply_to_avatar, r.role::text as reply_to_role, r.is_critic as reply_to_is_critic
		from public.comments c
		join public.users a on a.id = c.author_id
		left join public.users r on r.id = c.reply_to_user_id
		where c.post_id = $1::uuid
			and c.deleted_at is null
			and a.is_active = true
		order by c.created_at `+direction+`, c.id `+direction+`
		limit $2 offset $3
	`, postID, limit, offset)
	return collect(rows, err, scanFeedComment)
}

func (s *Store) FindCommentReplyTarget(ctx context.Context, postID string, commentID string) (feed.Actor, bool, error) {
	row := s.pool.QueryRow(ctx, `
		select u.id::text, u.username, u.avatar_url, u.role::text, u.is_critic, u.is_active
		from public.comments c
		join public.users u on u.id = c.author_id
		where c.id = $1::uuid
			and c.post_id = $2::uuid
			and c.deleted_at is null
			and u.is_active = true
	`, commentID, postID)
	return found(scanFeedActor(row))
}

func (s *Store) PersistComment(ctx context.Context, comment feed.Comment) (feed.Comment, error) {
	row := s.pool.QueryRow(ctx, `
		insert into public.comments (
			id, author_id, target_type, post_id, parent_comment_id, reply_to_user_id, body, created_at
		)
		values ($1::uuid, $2::uuid, 'post'::public.content_target_type, $3::uuid, $4::uuid, $5::uuid, $6, $7)
		returning id::text, post_id::text, parent_comment_id::text, reply_to_user_id::text, body, created_at
	`, comment.ID, comment.Author.ID, comment.PostID, comment.ParentCommentID, comment.ReplyToUserID, comment.Body, comment.CreatedAt)
	saved := comment
	if err := row.Scan(&saved.ID, &saved.PostID, &saved.ParentCommentID, &saved.ReplyToUserID, &saved.Body, &saved.CreatedAt); err != nil {
		return feed.Comment{}, err
	}
	return saved, nil
}

// CreateNotification does nothing when the same notification already exists, so
// liking a post again doesn't notify its author twice.
func (s *Store) CreateNotification(ctx context.Context, notification feed.Notification) error {
	_, err := s.pool.Exec(ctx, `
		insert into public.notifications (
			recipient_id, actor_id, notification_type, post_id, comment_id, preview
		)
		select $1::uuid, $2::uuid, $3::public.notification_type, $4::uuid, $5::uuid, $6::text
		where not exists (
			select 1
			from public.notifications
			where recipient_id = $1::uuid
				and actor_id = $2::uuid
				and notification_type = $3::public.notification_type
				and post_id = $4::uuid
				and comment_id is not distinct from $5::uuid
		)
	`, notification.RecipientID, notification.ActorID, notification.NotificationType, notification.PostID, notification.CommentID, notification.Preview)
	return err
}

func scanFeedActor(row pgx.Row) (feed.Actor, error) {
	var actor feed.Actor
	if err := row.Scan(
		&actor.ID,
		&actor.Username,
		&actor.AvatarURL,
		&actor.Role,
		&actor.IsCritic,
		&actor.IsActive,
	); err != nil {
		return feed.Actor{}, err
	}
	return actor, nil
}

func scanPost(row pgx.Row) (feed.Post, error) {
	var post feed.Post
	if err := row.Scan(
		&post.ID,
		&post.UserID,
		&post.Body,
		&post.CreatedAt,
	); err != nil {
		return feed.Post{}, err
	}
	return post, nil
}

func scanFeedItem(row pgx.Row) (feed.FeedItem, error) {
	var item feed.FeedItem
	var mediaType *string
	var mediaTMDB pgtype.Int8
	var mediaTitle *string
	var mediaPoster *string
	var mediaVariant *string
	if err := row.Scan(
		&item.ID,
		&item.FeedItemType,
		&item.Actor.ID,
		&item.Actor.Username,
		&item.Actor.AvatarURL,
		&item.Actor.Role,
		&item.Actor.IsCritic,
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
		&item.CreatedAt,
		&item.LikeCount,
		&item.CommentCount,
		&item.LikedByViewer,
	); err != nil {
		return feed.FeedItem{}, err
	}
	item.Actor.IsActive = true
	if mediaType != nil {
		variant := defaultString(pointerString(mediaVariant), "main")
		item.Media = &feed.MediaSummary{
			MediaType:    *mediaType,
			TMDBID:       mediaTMDB.Int64,
			Title:        pointerString(mediaTitle),
			PosterPath:   mediaPoster,
			MediaVariant: variant,
			ParentTitle:  catalog.SpecialsParentTitle(variant, pointerString(mediaTitle)),
		}
	}
	return item, nil
}

func scanFeedComment(row pgx.Row) (feed.Comment, error) {
	var comment feed.Comment
	var replyID *string
	var replyUsername *string
	var replyAvatar *string
	var replyRole *string
	var replyIsCritic *bool
	if err := row.Scan(
		&comment.ID,
		&comment.ParentCommentID,
		&comment.Body,
		&comment.CreatedAt,
		&comment.Author.ID,
		&comment.Author.Username,
		&comment.Author.AvatarURL,
		&comment.Author.Role,
		&comment.Author.IsCritic,
		&replyID,
		&replyUsername,
		&replyAvatar,
		&replyRole,
		&replyIsCritic,
	); err != nil {
		return feed.Comment{}, err
	}
	comment.Author.IsActive = true
	if replyID != nil {
		comment.ReplyToUserID = replyID
		comment.ReplyToUser = &feed.Actor{
			ID:        *replyID,
			Username:  pointerString(replyUsername),
			AvatarURL: replyAvatar,
			Role:      defaultString(pointerString(replyRole), "user"),
			IsCritic:  replyIsCritic != nil && *replyIsCritic,
			IsActive:  true,
		}
	}
	return comment, nil
}
