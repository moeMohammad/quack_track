package com.quacktrack.service;

import com.quacktrack.config.ModerationProperties;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.util.Locale;
import java.util.UUID;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.dao.EmptyResultDataAccessException;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
public class ModerationService {

    private static final Logger LOGGER = LoggerFactory.getLogger(ModerationService.class);
    private static final int MAX_PREVIEW_LENGTH = 160;

    private final JdbcTemplate jdbc;
    private final SessionService sessionService;
    private final ModerationEmailSender emailSender;
    private final ModerationProperties moderationProperties;

    public ModerationService(
            JdbcTemplate jdbc,
            SessionService sessionService,
            ModerationEmailSender emailSender,
            ModerationProperties moderationProperties
    ) {
        this.jdbc = jdbc;
        this.sessionService = sessionService;
        this.emailSender = emailSender;
        this.moderationProperties = moderationProperties;
    }

    @Transactional
    public void deletePost(UUID actorId, String actorRole, UUID postId, String rawReason, boolean warnUser) {
        ModerationTarget target = requirePostTarget(postId);
        ensureCanDelete(actorId, actorRole, target);
        String reason = actorId.equals(target.userId()) ? normalizeOptionalReason(rawReason) : normalizeReason(rawReason);

        int updated = jdbc.update("""
                update public.posts
                set deleted_at = now(),
                    deleted_by = ?,
                    deletion_reason = ?,
                    updated_at = now()
                where id = ?
                  and deleted_at is null
                """, actorId, reason, postId);
        if (updated == 0) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Post not found");
        }

        handleStaffDeletion(actorId, actorRole, target, "post", postId, null, reason, warnUser);
    }

    @Transactional
    public void deleteReview(UUID actorId, String actorRole, UUID reviewId, String rawReason, boolean warnUser) {
        ModerationTarget target = requireReviewTarget(reviewId);
        ensureCanDelete(actorId, actorRole, target);
        String reason = actorId.equals(target.userId()) ? normalizeOptionalReason(rawReason) : normalizeReason(rawReason);

        int updated = jdbc.update("""
                update public.reviews
                set deleted_at = now(),
                    deleted_by = ?,
                    deletion_reason = ?,
                    updated_at = now()
                where id = ?
                  and deleted_at is null
                """, actorId, reason, reviewId);
        if (updated == 0) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Review not found");
        }

        handleStaffDeletion(actorId, actorRole, target, "review", null, reviewId, reason, warnUser);
    }

    private void handleStaffDeletion(
            UUID actorId,
            String actorRole,
            ModerationTarget target,
            String sourceType,
            UUID postId,
            UUID reviewId,
            String reason,
            boolean warnUser
    ) {
        boolean selfDelete = actorId.equals(target.userId());
        boolean staffAction = !selfDelete && isStaff(actorRole);
        if (!staffAction) {
            return;
        }

        createDeletionNotification(target.userId(), sourceType, postId, reviewId, reason);
        if (warnUser) {
            issueWarning(actorId, target, sourceType, postId, reviewId, reason);
        }
    }

    private void issueWarning(
            UUID actorId,
            ModerationTarget target,
            String sourceType,
            UUID postId,
            UUID reviewId,
            String reason
    ) {
        jdbc.update("""
                insert into private.moderation_warnings (
                  user_id, issued_by, source_type, source_post_id, source_review_id, reason
                )
                values (?, ?, ?, ?, ?, ?)
                """, target.userId(), actorId, sourceType, postId, reviewId, reason);
        int warningCount = jdbc.queryForObject(
                "select count(*) from private.moderation_warnings where user_id = ?",
                Integer.class,
                target.userId()
        );

        trySendWarningEmail(target, reason, warningCount);

        if (warningCount >= 5) {
            banUser(actorId, target, reason);
        } else if (warningCount >= 3) {
            suspendUser(actorId, target, reason);
        }
    }

    private void suspendUser(UUID actorId, ModerationTarget target, String reason) {
        OffsetDateTime suspendedUntil = OffsetDateTime.now(ZoneOffset.UTC)
                .plusDays(moderationProperties.suspensionDays());
        jdbc.update("""
                update public.users
                set account_status = 'suspended'::public.account_status,
                    suspended_until = ?,
                    moderation_reason = ?,
                    restriction_started_at = now(),
                    restriction_actioned_by = ?,
                    ban_delete_after = null,
                    updated_at = now()
                where id = ?
                """, suspendedUntil, reason, actorId, target.userId());
        sessionService.revokeAllForUser(target.userId());
        trySendSuspensionEmail(target, reason, suspendedUntil);
    }

    private void banUser(UUID actorId, ModerationTarget target, String reason) {
        OffsetDateTime deletionAfter = OffsetDateTime.now(ZoneOffset.UTC)
                .plusDays(moderationProperties.banAppealDays());
        jdbc.update("""
                update public.users
                set account_status = 'banned'::public.account_status,
                    suspended_until = null,
                    moderation_reason = ?,
                    restriction_started_at = now(),
                    restriction_actioned_by = ?,
                    ban_delete_after = ?,
                    updated_at = now()
                where id = ?
                """, reason, actorId, deletionAfter, target.userId());
        sessionService.revokeAllForUser(target.userId());
        trySendBanEmail(target, reason, deletionAfter);
    }

    private void createDeletionNotification(
            UUID recipientId,
            String sourceType,
            UUID postId,
            UUID reviewId,
            String reason
    ) {
        jdbc.update("""
                insert into public.notifications (
                  recipient_id, actor_id, notification_type, post_id, review_id, preview
                )
                values (?, null, ?::public.notification_type, ?, ?, ?)
                """,
                recipientId,
                "post".equals(sourceType) ? "post_deleted" : "review_deleted",
                postId,
                reviewId,
                preview(reason)
        );
    }

    private void ensureCanDelete(UUID actorId, String actorRole, ModerationTarget target) {
        if (actorId.equals(target.userId())) {
            return;
        }
        if (!isStaff(actorRole)) {
            throw new ResponseStatusException(HttpStatus.FORBIDDEN, "You cannot delete this content");
        }
    }

    private ModerationTarget requirePostTarget(UUID postId) {
        try {
            return jdbc.queryForObject("""
                    select u.id, u.email, u.username,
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
                    """,
                    (rs, rowNum) -> {
                        if (rs.getBoolean("generated")) {
                            throw new ResponseStatusException(
                                    HttpStatus.BAD_REQUEST,
                                    "Generated posts cannot be deleted"
                            );
                        }
                        return new ModerationTarget(
                                (UUID) rs.getObject("id"),
                                rs.getString("email"),
                                rs.getString("username")
                        );
                    },
                    postId
            );
        } catch (EmptyResultDataAccessException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Post not found");
        }
    }

    private ModerationTarget requireReviewTarget(UUID reviewId) {
        try {
            return jdbc.queryForObject("""
                    select u.id, u.email, u.username
                    from public.reviews r
                    join public.users u on u.id = r.user_id
                    where r.id = ?
                      and r.deleted_at is null
                    """,
                    (rs, rowNum) -> new ModerationTarget(
                            (UUID) rs.getObject("id"),
                            rs.getString("email"),
                            rs.getString("username")
                    ),
                    reviewId
            );
        } catch (EmptyResultDataAccessException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Review not found");
        }
    }

    private void trySendWarningEmail(ModerationTarget target, String reason, int warningCount) {
        try {
            emailSender.sendWarningEmail(target.email(), target.username(), reason, warningCount);
        } catch (RuntimeException exception) {
            LOGGER.warn("Could not send warning email to user {}", target.userId(), exception);
        }
    }

    private void trySendSuspensionEmail(ModerationTarget target, String reason, OffsetDateTime suspendedUntil) {
        try {
            emailSender.sendSuspensionEmail(
                    target.email(),
                    target.username(),
                    reason,
                    suspendedUntil,
                    moderationProperties.supportEmail()
            );
        } catch (RuntimeException exception) {
            LOGGER.warn("Could not send suspension email to user {}", target.userId(), exception);
        }
    }

    private void trySendBanEmail(ModerationTarget target, String reason, OffsetDateTime deletionAfter) {
        try {
            emailSender.sendBanEmail(
                    target.email(),
                    target.username(),
                    reason,
                    deletionAfter,
                    moderationProperties.supportEmail()
            );
        } catch (RuntimeException exception) {
            LOGGER.warn("Could not send ban email to user {}", target.userId(), exception);
        }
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

    private String normalizeOptionalReason(String rawReason) {
        String reason = rawReason == null ? "" : rawReason.strip();
        if (reason.isEmpty()) {
            return null;
        }
        if (reason.length() > 1000) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Reason must be 1000 characters or fewer");
        }
        return reason;
    }

    private String preview(String value) {
        String compact = value.replaceAll("\\s+", " ").strip();
        if (compact.length() <= MAX_PREVIEW_LENGTH) {
            return compact;
        }
        return compact.substring(0, MAX_PREVIEW_LENGTH - 1).stripTrailing() + "…";
    }

    private boolean isStaff(String role) {
        return roleRank(role) > 0;
    }

    private int roleRank(String role) {
        return switch (role == null ? "user" : role.toLowerCase(Locale.ROOT)) {
            case "owner" -> 3;
            case "admin" -> 2;
            case "moderator" -> 1;
            default -> 0;
        };
    }

    private record ModerationTarget(UUID userId, String email, String username) {
    }
}
