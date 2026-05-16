package com.quacktrack.service;

import java.util.List;
import java.util.Locale;
import java.util.UUID;
import org.springframework.dao.EmptyResultDataAccessException;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
public class ReportService {

    private final JdbcTemplate jdbc;

    public ReportService(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    @Transactional
    public void report(UUID reporterId, String rawTargetType, UUID targetId, String rawReason) {
        String targetType = normalizeTargetType(rawTargetType);
        String reason = normalizeReason(rawReason);

        switch (targetType) {
            case "post" -> reportPost(reporterId, targetId, reason);
            case "review" -> reportReview(reporterId, targetId, reason);
            case "comment" -> reportComment(reporterId, targetId, reason);
            case "user" -> reportUser(reporterId, targetId, reason);
            default -> throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported report target");
        }
    }

    private void reportPost(UUID reporterId, UUID postId, String reason) {
        PostReportTarget target = queryRequiredPostTarget(postId);
        if (target.generated()) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Generated posts cannot be reported");
        }
        if (reporterId.equals(target.authorId())) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "You cannot report your own post");
        }
        jdbc.update("""
                insert into private.reports (reporter_id, target_type, post_id, reason)
                values (?, 'post', ?, ?)
                on conflict do nothing
                """, reporterId, postId, reason);
    }

    private PostReportTarget queryRequiredPostTarget(UUID postId) {
        try {
            return jdbc.queryForObject("""
                    select p.user_id,
                      exists (
                        select 1
                        from public.activity_events ae
                        where ae.post_id = p.id
                          and ae.activity_type <> 'post_created'::public.activity_type
                      ) as generated
                    from public.posts p
                    join public.users u on u.id = p.user_id
                    where p.id = ?
                      and p.deleted_at is null
                      and u.is_active = true
                    """,
                    (rs, rowNum) -> new PostReportTarget(
                            (UUID) rs.getObject("user_id"),
                            rs.getBoolean("generated")
                    ),
                    postId
            );
        } catch (EmptyResultDataAccessException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Post not found");
        }
    }

    private void reportReview(UUID reporterId, UUID reviewId, String reason) {
        UUID authorId = queryRequiredUserId("""
                select r.user_id
                from public.reviews r
                join public.users u on u.id = r.user_id
                where r.id = ?
                  and r.deleted_at is null
                  and u.is_active = true
                """, reviewId, "Review not found");
        if (reporterId.equals(authorId)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "You cannot report your own review");
        }
        jdbc.update("""
                insert into private.reports (reporter_id, target_type, review_id, reason)
                values (?, 'review', ?, ?)
                on conflict do nothing
                """, reporterId, reviewId, reason);
    }

    private void reportUser(UUID reporterId, UUID reportedUserId, String reason) {
        UUID targetUserId = queryRequiredUserId("""
                select id
                from public.users
                where id = ? and is_active = true
                """, reportedUserId, "User not found");
        if (reporterId.equals(targetUserId)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "You cannot report yourself");
        }
        jdbc.update("""
                insert into private.reports (reporter_id, target_type, reported_user_id, reason)
                values (?, 'user', ?, ?)
                on conflict do nothing
                """, reporterId, reportedUserId, reason);
    }

    private void reportComment(UUID reporterId, UUID commentId, String reason) {
        UUID authorId = queryRequiredUserId("""
                select c.author_id
                from public.comments c
                join public.users u on u.id = c.author_id
                where c.id = ?
                  and c.deleted_at is null
                  and u.is_active = true
                """, commentId, "Comment not found");
        if (reporterId.equals(authorId)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "You cannot report your own comment");
        }
        jdbc.update("""
                insert into private.reports (reporter_id, target_type, comment_id, reason)
                values (?, 'comment', ?, ?)
                on conflict do nothing
                """, reporterId, commentId, reason);
    }

    private UUID queryRequiredUserId(String sql, UUID id, String notFoundMessage) {
        try {
            return jdbc.queryForObject(sql, UUID.class, id);
        } catch (EmptyResultDataAccessException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, notFoundMessage);
        }
    }

    private String normalizeTargetType(String rawTargetType) {
        String targetType = rawTargetType == null ? "" : rawTargetType.strip().toLowerCase(Locale.ROOT);
        if (!List.of("post", "review", "comment", "user").contains(targetType)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported report target");
        }
        return targetType;
    }

    private String normalizeReason(String rawReason) {
        String reason = rawReason == null ? "" : rawReason.strip();
        if (reason.isEmpty()) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Reason is required");
        }
        if (reason.length() > 1000) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Reason must be 1000 characters or fewer");
        }
        return reason;
    }

    private record PostReportTarget(UUID authorId, boolean generated) {
    }
}
