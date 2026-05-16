package com.quacktrack.service;

import com.quacktrack.dto.response.ActorSummaryResponse;
import com.quacktrack.dto.response.NotificationPageResponse;
import com.quacktrack.dto.response.NotificationResponse;
import java.sql.Timestamp;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.util.List;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
public class NotificationService {

    private final JdbcTemplate jdbc;

    public NotificationService(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    public NotificationPageResponse listNotifications(UUID viewerId, int page, int size) {
        int safePage = Math.max(0, page);
        int safeSize = size <= 0 ? 10 : Math.min(size, 50);
        int offset = safePage * safeSize;
        long total = jdbc.queryForObject(
                "select count(*) from public.notifications where recipient_id = ?",
                Long.class,
                viewerId
        );
        long unreadCount = jdbc.queryForObject(
                "select count(*) from public.notifications where recipient_id = ? and read_at is null",
                Long.class,
                viewerId
        );
        List<NotificationResponse> items = jdbc.query("""
                select
                  n.id, n.notification_type, n.post_id, n.review_id, n.comment_id, n.preview, n.read_at, n.created_at,
                  u.id as actor_id, u.username as actor_username, u.avatar_url as actor_avatar, u.role::text as actor_role
                from public.notifications n
                left join public.users u on u.id = n.actor_id
                where n.recipient_id = ?
                order by n.created_at desc, n.id desc
                limit ? offset ?
                """,
                (rs, idx) -> new NotificationResponse(
                        (UUID) rs.getObject("id"),
                        rs.getString("notification_type"),
                        mapActor(rs),
                        (UUID) rs.getObject("post_id"),
                        (UUID) rs.getObject("review_id"),
                        (UUID) rs.getObject("comment_id"),
                        rs.getString("preview"),
                        offset(rs.getTimestamp("read_at")),
                        offset(rs.getTimestamp("created_at"))
                ),
                viewerId,
                safeSize,
                offset
        );
        int totalPages = safeSize == 0 ? 0 : (int) Math.ceil(total / (double) safeSize);
        boolean last = safePage + 1 >= totalPages;
        return new NotificationPageResponse(items, safePage, safeSize, total, totalPages, last, unreadCount);
    }

    @Transactional
    public void markRead(UUID viewerId, UUID notificationId) {
        int updated = jdbc.update("""
                update public.notifications
                set read_at = coalesce(read_at, now())
                where id = ? and recipient_id = ?
                """, notificationId, viewerId);
        if (updated == 0) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Notification not found");
        }
    }

    @Transactional
    public void markAllRead(UUID viewerId) {
        jdbc.update("""
                update public.notifications
                set read_at = coalesce(read_at, now())
                where recipient_id = ? and read_at is null
                """, viewerId);
    }

    private OffsetDateTime offset(Timestamp timestamp) {
        return timestamp == null ? null : timestamp.toInstant().atOffset(ZoneOffset.UTC);
    }

    private ActorSummaryResponse mapActor(java.sql.ResultSet rs) throws java.sql.SQLException {
        UUID actorId = (UUID) rs.getObject("actor_id");
        if (actorId == null) {
            return null;
        }
        return new ActorSummaryResponse(
                actorId,
                rs.getString("actor_username"),
                rs.getString("actor_avatar"),
                rs.getString("actor_role")
        );
    }
}
