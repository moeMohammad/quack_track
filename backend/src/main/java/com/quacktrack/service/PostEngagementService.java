package com.quacktrack.service;

import com.quacktrack.dto.response.ActorSummaryResponse;
import com.quacktrack.dto.response.FeedItemResponse;
import com.quacktrack.dto.response.FeedMediaSummaryResponse;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.dto.response.PostCommentResponse;
import java.sql.Timestamp;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.util.ArrayList;
import java.util.List;
import java.util.UUID;
import org.springframework.dao.EmptyResultDataAccessException;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
public class PostEngagementService {

    private static final int MAX_COMMENT_LENGTH = 1000;
    private static final int MAX_PREVIEW_LENGTH = 160;

    private final JdbcTemplate jdbc;

    public PostEngagementService(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    public FeedItemResponse getPost(UUID viewerId, UUID postId) {
        List<Object> args = new ArrayList<>();
        StringBuilder sql = new StringBuilder("""
                select
                  p.id as feed_item_id, 'post' as feed_item_type, p.user_id as actor_id,
                  u.username as actor_username, u.avatar_url as actor_avatar, u.role::text as actor_role,
                  m.media_type as m_type, m.tmdb_id as m_tmdb, m.title as m_title, m.poster_path as m_poster,
                  m.media_variant::text as m_variant,
                  p.body, generated_post_activity.activity_type as activity_type,
                  null as season_number, null as episode_number, p.created_at,
                  (select count(*) from public.reactions r where r.post_id = p.id and r.reaction_type = 'like') as like_count,
                  (
                    select count(*)
                    from public.comments c
                    join public.users ca on ca.id = c.author_id
                    where c.post_id = p.id
                      and c.deleted_at is null
                      and ca.is_active = true
                  ) as comment_count,
                """);
        if (viewerId == null) {
            sql.append(" false as liked_by_viewer\n");
        } else {
            sql.append("""
                    exists (
                      select 1
                      from public.reactions vr
                      where vr.post_id = p.id
                        and vr.user_id = ?
                        and vr.reaction_type = 'like'
                    ) as liked_by_viewer
                    """);
            args.add(viewerId);
        }
        sql.append("""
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
                where p.id = ?
                  and p.deleted_at is null
                  and u.is_active = true
                """);
        args.add(postId);

        try {
            return jdbc.queryForObject(sql.toString(), (rs, idx) -> mapFeedItem(rs), args.toArray());
        } catch (EmptyResultDataAccessException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Post not found");
        }
    }

    @Transactional
    public FeedItemResponse likePost(UUID viewerId, UUID postId) {
        PostTarget post = requirePostTarget(postId);
        int inserted = jdbc.update("""
                insert into public.reactions (user_id, target_type, post_id, reaction_type)
                values (?, 'post'::public.content_target_type, ?, 'like'::public.reaction_type)
                on conflict do nothing
                """, viewerId, postId);
        if (inserted > 0) {
            createNotification(post.authorId(), viewerId, "post_liked", postId, null, null);
        }
        return getPost(viewerId, postId);
    }

    @Transactional
    public FeedItemResponse unlikePost(UUID viewerId, UUID postId) {
        requirePostTarget(postId);
        jdbc.update("""
                delete from public.reactions
                where user_id = ?
                  and post_id = ?
                  and reaction_type = 'like'::public.reaction_type
                """, viewerId, postId);
        return getPost(viewerId, postId);
    }

    public PagedResponse<PostCommentResponse> listComments(UUID postId, int page, int size, String sort) {
        requirePostTarget(postId);
        int safePage = Math.max(0, page);
        int safeSize = size <= 0 ? 20 : Math.min(size, 100);
        int offset = safePage * safeSize;
        String direction = "recent".equalsIgnoreCase(sort) ? "desc" : "asc";

        long total = jdbc.queryForObject(
                """
                select count(*)
                from public.comments c
                join public.users a on a.id = c.author_id
                where c.post_id = ?
                  and c.deleted_at is null
                  and a.is_active = true
                """,
                Long.class,
                postId
        );
        String sql = """
                select
                  c.id, c.parent_comment_id, c.body, c.created_at,
                  a.id as author_id, a.username as author_username, a.avatar_url as author_avatar, a.role::text as author_role,
                  r.id as reply_to_id, r.username as reply_to_username, r.avatar_url as reply_to_avatar, r.role::text as reply_to_role
                from public.comments c
                join public.users a on a.id = c.author_id
                left join public.users r on r.id = c.reply_to_user_id
                where c.post_id = ?
                  and c.deleted_at is null
                  and a.is_active = true
                order by c.created_at %s, c.id %s
                limit ? offset ?
                """.formatted(direction, direction);

        List<PostCommentResponse> comments = jdbc.query(
                sql,
                (rs, idx) -> mapComment(rs),
                postId,
                safeSize,
                offset
        );
        int totalPages = safeSize == 0 ? 0 : (int) Math.ceil(total / (double) safeSize);
        boolean last = safePage + 1 >= totalPages;
        return new PagedResponse<>(comments, safePage, safeSize, total, totalPages, last);
    }

    @Transactional
    public PostCommentResponse createComment(UUID viewerId, UUID postId, String rawBody, UUID parentCommentId) {
        String body = rawBody == null ? "" : rawBody.strip();
        if (body.isEmpty()) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "body must not be blank");
        }
        if (body.length() > MAX_COMMENT_LENGTH) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "body must be 1000 characters or fewer");
        }

        PostTarget post = requirePostTarget(postId);
        ActorSummaryResponse replyToUser = null;
        UUID replyToUserId = null;
        if (parentCommentId != null) {
            replyToUser = findReplyTarget(postId, parentCommentId);
            replyToUserId = replyToUser.id();
        }

        CommentInsertResult inserted = jdbc.queryForObject("""
                insert into public.comments (
                  author_id, target_type, post_id, parent_comment_id, reply_to_user_id, body
                )
                values (?, 'post'::public.content_target_type, ?, ?, ?, ?)
                returning id, created_at
                """,
                (rs, idx) -> new CommentInsertResult(
                        (UUID) rs.getObject("id"),
                        offset(rs.getTimestamp("created_at"))
                ),
                viewerId,
                postId,
                parentCommentId,
                replyToUserId,
                body
        );

        String preview = preview(body);
        if (!post.authorId().equals(viewerId) && !post.authorId().equals(replyToUserId)) {
            createNotification(post.authorId(), viewerId, "post_commented", postId, inserted.id(), preview);
        }
        if (replyToUserId != null && !replyToUserId.equals(viewerId)) {
            createNotification(replyToUserId, viewerId, "comment_replied", postId, inserted.id(), preview);
        }

        return new PostCommentResponse(
                inserted.id(),
                requireActor(viewerId),
                replyToUser,
                parentCommentId,
                body,
                inserted.createdAt()
        );
    }

    private PostTarget requirePostTarget(UUID postId) {
        try {
            return jdbc.queryForObject("""
                    select p.id, p.user_id, p.body
                    from public.posts p
                    join public.users u on u.id = p.user_id
                    where p.id = ?
                      and p.deleted_at is null
                      and u.is_active = true
                    """,
                    (rs, idx) -> new PostTarget(
                            (UUID) rs.getObject("id"),
                            (UUID) rs.getObject("user_id"),
                            rs.getString("body")
                    ),
                    postId
            );
        } catch (EmptyResultDataAccessException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Post not found");
        }
    }

    private ActorSummaryResponse findReplyTarget(UUID postId, UUID parentCommentId) {
        try {
            return jdbc.queryForObject("""
                    select u.id, u.username, u.avatar_url, u.role::text as role
                    from public.comments c
                    join public.users u on u.id = c.author_id
                    where c.id = ?
                      and c.post_id = ?
                      and c.deleted_at is null
                      and u.is_active = true
                    """,
                    (rs, idx) -> new ActorSummaryResponse(
                            (UUID) rs.getObject("id"),
                            rs.getString("username"),
                            rs.getString("avatar_url"),
                            rs.getString("role")
                    ),
                    parentCommentId,
                    postId
            );
        } catch (EmptyResultDataAccessException exception) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "parent comment must belong to this post");
        }
    }

    private ActorSummaryResponse requireActor(UUID userId) {
        try {
            return jdbc.queryForObject("""
                    select id, username, avatar_url, role::text as role
                    from public.users
                    where id = ?
                    """,
                    (rs, idx) -> new ActorSummaryResponse(
                            (UUID) rs.getObject("id"),
                            rs.getString("username"),
                            rs.getString("avatar_url"),
                            rs.getString("role")
                    ),
                    userId
            );
        } catch (EmptyResultDataAccessException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found");
        }
    }

    private void createNotification(
            UUID recipientId,
            UUID actorId,
            String notificationType,
            UUID postId,
            UUID commentId,
            String preview
    ) {
        if (recipientId == null || recipientId.equals(actorId)) {
            return;
        }
        jdbc.update("""
                insert into public.notifications (
                  recipient_id, actor_id, notification_type, post_id, comment_id, preview
                )
                values (?, ?, ?::public.notification_type, ?, ?, ?)
                """, recipientId, actorId, notificationType, postId, commentId, preview);
    }

    private FeedItemResponse mapFeedItem(java.sql.ResultSet rs) throws java.sql.SQLException {
        FeedMediaSummaryResponse media = null;
        String mediaType = rs.getString("m_type");
        if (mediaType != null) {
            media = new FeedMediaSummaryResponse(
                    mediaType,
                    rs.getLong("m_tmdb"),
                    rs.getString("m_title"),
                    rs.getString("m_poster"),
                    mediaVariant(rs),
                    parentTitle(rs)
            );
        }
        return new FeedItemResponse(
                (UUID) rs.getObject("feed_item_id"),
                rs.getString("feed_item_type"),
                new ActorSummaryResponse(
                        (UUID) rs.getObject("actor_id"),
                        rs.getString("actor_username"),
                        rs.getString("actor_avatar"),
                        rs.getString("actor_role")
                ),
                media,
                rs.getString("body"),
                rs.getString("activity_type"),
                null,
                (Integer) rs.getObject("season_number"),
                (Integer) rs.getObject("episode_number"),
                offset(rs.getTimestamp("created_at")),
                rs.getLong("like_count"),
                rs.getLong("comment_count"),
                rs.getBoolean("liked_by_viewer")
        );
    }

    private PostCommentResponse mapComment(java.sql.ResultSet rs) throws java.sql.SQLException {
        ActorSummaryResponse replyTo = null;
        UUID replyToId = (UUID) rs.getObject("reply_to_id");
        if (replyToId != null) {
            replyTo = new ActorSummaryResponse(
                    replyToId,
                    rs.getString("reply_to_username"),
                    rs.getString("reply_to_avatar"),
                    rs.getString("reply_to_role")
            );
        }
        return new PostCommentResponse(
                (UUID) rs.getObject("id"),
                new ActorSummaryResponse(
                        (UUID) rs.getObject("author_id"),
                        rs.getString("author_username"),
                        rs.getString("author_avatar"),
                        rs.getString("author_role")
                ),
                replyTo,
                (UUID) rs.getObject("parent_comment_id"),
                rs.getString("body"),
                offset(rs.getTimestamp("created_at"))
        );
    }

    private OffsetDateTime offset(Timestamp timestamp) {
        return timestamp == null ? null : timestamp.toInstant().atOffset(ZoneOffset.UTC);
    }

    private String mediaVariant(java.sql.ResultSet rs) throws java.sql.SQLException {
        String raw = rs.getString("m_variant");
        return raw == null || raw.isBlank() ? "main" : raw;
    }

    private String parentTitle(java.sql.ResultSet rs) throws java.sql.SQLException {
        if (!"specials".equals(mediaVariant(rs))) {
            return null;
        }
        String title = rs.getString("m_title");
        if (title == null) {
            return null;
        }
        String suffix = ": Specials";
        return title.endsWith(suffix) ? title.substring(0, title.length() - suffix.length()) : null;
    }

    private String preview(String body) {
        String compact = body
                .replaceAll("\\s+", " ")
                .strip();
        if (compact.length() <= MAX_PREVIEW_LENGTH) {
            return compact;
        }
        return compact.substring(0, MAX_PREVIEW_LENGTH - 1).stripTrailing() + "…";
    }

    private record PostTarget(UUID id, UUID authorId, String body) {
    }

    private record CommentInsertResult(UUID id, OffsetDateTime createdAt) {
    }
}
