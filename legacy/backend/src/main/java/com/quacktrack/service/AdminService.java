package com.quacktrack.service;

import com.quacktrack.dto.request.AdminReportGroupActionRequest;
import com.quacktrack.dto.response.ActorSummaryResponse;
import com.quacktrack.dto.response.AdminAuditLogResponse;
import com.quacktrack.dto.response.AdminMetricCountsResponse;
import com.quacktrack.dto.response.AdminModerationSummaryResponse;
import com.quacktrack.dto.response.AdminReportEntryResponse;
import com.quacktrack.dto.response.AdminReportGroupResponse;
import com.quacktrack.dto.response.AdminReportTargetResponse;
import com.quacktrack.dto.response.AdminStatsResponse;
import com.quacktrack.dto.response.AdminTopMediaResponse;
import com.quacktrack.dto.response.AdminTopReportTargetResponse;
import com.quacktrack.dto.response.AdminTopUserResponse;
import com.quacktrack.dto.response.AdminUserDetailResponse;
import com.quacktrack.dto.response.FeedMediaSummaryResponse;
import com.quacktrack.dto.response.PagedResponse;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.UUID;
import org.springframework.dao.EmptyResultDataAccessException;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
public class AdminService {

    private static final int MAX_PREVIEW_LENGTH = 160;
    private static final List<String> PERIODS = List.of("lifetime", "365d", "30d", "7d");
    private static final List<String> USER_ROLES = List.of("user", "moderator", "admin");

    private final JdbcTemplate jdbc;
    private final SessionService sessionService;
    private final ModerationEmailSender emailSender;

    public AdminService(JdbcTemplate jdbc, SessionService sessionService, ModerationEmailSender emailSender) {
        this.jdbc = jdbc;
        this.sessionService = sessionService;
        this.emailSender = emailSender;
    }

    public AdminStatsResponse stats(String rawPeriod) {
        String period = normalizePeriod(rawPeriod);
        PeriodWindow window = window(period);
        AdminMetricCountsResponse counts = new AdminMetricCountsResponse(
                count("public.users", "created_at", window),
                count("public.users", "created_at", window, "account_status = 'active'::public.account_status and is_active = true"),
                count("public.users", "created_at", window, "account_status = 'suspended'::public.account_status"),
                count("public.users", "created_at", window, "account_status = 'banned'::public.account_status"),
                count("public.users", "created_at", window, "email_verified_at is not null"),
                count("public.posts", "created_at", window, "deleted_at is null"),
                count("public.reviews", "created_at", window, "deleted_at is null"),
                count("public.comments", "created_at", window, "deleted_at is null"),
                count("private.reports", "created_at", window),
                count("public.library_entries", "created_at", window),
                count("public.library_entries", "favorited_at", window, "favorited_at is not null"),
                count("public.collections", "created_at", window),
                count("private.user_sessions", "created_at", window, "revoked_at is null and expires_at > now()"),
                count("public.announcements", "created_at", window)
        );

        AdminModerationSummaryResponse moderation = new AdminModerationSummaryResponse(
                count("private.reports", "created_at", window, "status = 'open'"),
                count("private.reports", "created_at", window, "status = 'actioned'"),
                count("private.reports", "created_at", window, "status = 'dismissed'"),
                count("private.moderation_warnings", "created_at", window),
                count("private.admin_audit_log", "created_at", window, "action_type = 'suspend_user'"),
                count("private.admin_audit_log", "created_at", window, "action_type = 'ban_user'"),
                count("private.admin_audit_log", "created_at", window, "action_type = 'clear_restriction'"),
                count("public.users", "ban_delete_after", PeriodWindow.lifetime(), "account_status = 'banned'::public.account_status and ban_delete_after <= now()")
        );

        return new AdminStatsResponse(
                period,
                counts,
                topReviewed("tv", window),
                topReviewed("movie", window),
                topFavorited("tv", window),
                topFavorited("movie", window),
                topPostedMedia(window),
                topActiveUsers(window),
                highestReportTargets(window),
                moderation
        );
    }

    public AdminUserDetailResponse lookupUser(String rawIdentifier, String actorRole) {
        requireAdminRole(actorRole);
        String identifier = normalizeIdentifier(rawIdentifier);
        List<AdminUserDetailResponse> users = jdbc.query("""
                select
                  u.id, u.username, u.email, u.role::text as role, u.account_status::text as account_status,
                  u.email_verified_at is not null as email_verified,
                  u.created_at, u.suspended_until, u.ban_delete_after, u.moderation_reason,
                  (select count(*) from private.moderation_warnings w where w.user_id = u.id) as warning_count,
                  (select count(*) from private.user_sessions s where s.user_id = u.id and s.revoked_at is null and s.expires_at > now()) as active_session_count
                from public.users u
                where lower(u.email) = lower(?)
                   or lower(u.username) = lower(?)
                limit 1
                """,
                (rs, rowNum) -> mapUser(rs),
                identifier,
                identifier
        );
        if (users == null || users.isEmpty()) {
            return null;
        }
        return users.getFirst();
    }

    @Transactional
    public void warnUser(UUID actorId, String actorRole, UUID targetId, String rawReason) {
        String reason = normalizeReason(rawReason);
        AdminTargetUser target = requireTargetUser(targetId);
        ensureCanAct(actorRole, target.role());
        jdbc.update("""
                insert into private.moderation_warnings (
                  user_id, issued_by, source_type, reason
                )
                values (?, ?, 'user', ?)
                """, target.id(), actorId, reason);
        createAccountNotification(target.id(), "account_warning", reason);
        trySendWarningEmail(target, reason);
        recordAudit(actorId, actorRole, "warn_user", "user", target.id(), reason, "{}");
    }

    @Transactional
    public void suspendUser(UUID actorId, String actorRole, UUID targetId, String rawReason, OffsetDateTime suspendedUntil) {
        String reason = normalizeReason(rawReason);
        AdminTargetUser target = requireTargetUser(targetId);
        ensureCanAct(actorRole, target.role());
        OffsetDateTime until = suspendedUntil == null
                ? OffsetDateTime.now(ZoneOffset.UTC).plusDays(7)
                : suspendedUntil;
        if (!until.isAfter(OffsetDateTime.now(ZoneOffset.UTC))) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Suspension must end in the future");
        }
        int updated = jdbc.update("""
                update public.users
                set account_status = 'suspended'::public.account_status,
                    suspended_until = ?,
                    moderation_reason = ?,
                    restriction_started_at = now(),
                    restriction_actioned_by = ?,
                    ban_delete_after = null,
                    updated_at = now()
                where id = ?
                """, until, reason, actorId, target.id());
        if (updated == 0) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found");
        }
        sessionService.revokeAllForUser(target.id());
        createAccountNotification(target.id(), "account_suspended", reason);
        trySendSuspensionEmail(target, reason, until);
        recordAudit(actorId, actorRole, "suspend_user", "user", target.id(), reason, "{\"suspendedUntil\":\"" + until + "\"}");
    }

    @Transactional
    public void banUser(UUID actorId, String actorRole, UUID targetId, String rawReason) {
        String reason = normalizeReason(rawReason);
        AdminTargetUser target = requireTargetUser(targetId);
        ensureCanAct(actorRole, target.role());
        OffsetDateTime deleteAfter = OffsetDateTime.now(ZoneOffset.UTC).plusDays(30);
        int updated = jdbc.update("""
                update public.users
                set account_status = 'banned'::public.account_status,
                    suspended_until = null,
                    moderation_reason = ?,
                    restriction_started_at = now(),
                    restriction_actioned_by = ?,
                    ban_delete_after = ?,
                    updated_at = now()
                where id = ?
                """, reason, actorId, deleteAfter, target.id());
        if (updated == 0) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found");
        }
        sessionService.revokeAllForUser(target.id());
        createAccountNotification(target.id(), "account_banned", reason);
        trySendBanEmail(target, reason, deleteAfter);
        recordAudit(actorId, actorRole, "ban_user", "user", target.id(), reason, "{\"banDeleteAfter\":\"" + deleteAfter + "\"}");
    }

    @Transactional
    public void clearRestriction(UUID actorId, String actorRole, UUID targetId, String rawReason) {
        String reason = normalizeReason(rawReason);
        AdminTargetUser target = requireTargetUser(targetId);
        ensureCanAct(actorRole, target.role());
        int updated = jdbc.update("""
                update public.users
                set account_status = 'active'::public.account_status,
                    suspended_until = null,
                    moderation_reason = null,
                    restriction_started_at = null,
                    restriction_actioned_by = null,
                    ban_delete_after = null,
                    updated_at = now()
                where id = ?
                """, target.id());
        if (updated == 0) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found");
        }
        createAccountNotification(target.id(), "account_reinstated", reason);
        recordAudit(actorId, actorRole, "clear_restriction", "user", target.id(), reason, "{}");
    }

    @Transactional
    public void anonymizeAfterBan(UUID actorId, String actorRole, UUID targetId, String rawReason) {
        String reason = normalizeReason(rawReason);
        AdminTargetUser target = requireTargetUser(targetId);
        ensureCanAct(actorRole, target.role());
        if (!"banned".equals(target.accountStatus())) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Only banned users can be anonymized");
        }
        int updated = jdbc.update("""
                update public.users
                set username = concat('deleted_', left(replace(id::text, '-', ''), 12)),
                    email = concat('deleted-', id::text, '@quacktrack.local'),
                    bio = '',
                    avatar_url = null,
                    banner_url = null,
                    is_active = false,
                    updated_at = now()
                where id = ?
                """, target.id());
        if (updated == 0) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found");
        }
        sessionService.revokeAllForUser(target.id());
        recordAudit(actorId, actorRole, "anonymize_after_ban", "user", target.id(), reason, "{}");
    }

    @Transactional
    public void changeRole(UUID actorId, String actorRole, UUID targetId, String rawRole, String rawReason) {
        if (!"owner".equals(normalizeRole(actorRole))) {
            throw new ResponseStatusException(HttpStatus.FORBIDDEN, "Owner role is required");
        }
        String newRole = normalizeRole(rawRole);
        if (!USER_ROLES.contains(newRole)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported role");
        }
        String reason = normalizeReason(rawReason);
        AdminTargetUser target = requireTargetUser(targetId);
        ensureCanAct(actorRole, target.role());
        jdbc.update("""
                update public.users
                set role = ?::public.user_role,
                    updated_at = now()
                where id = ?
                """, newRole, target.id());
        recordAudit(actorId, actorRole, "change_role", "user", target.id(), reason, "{\"role\":\"" + newRole + "\"}");
    }

    public PagedResponse<AdminReportGroupResponse> reportGroups(String rawStatus, String rawTargetType, int page, int size) {
        String status = normalizeOptionalStatus(rawStatus);
        String targetType = normalizeOptionalTargetType(rawTargetType);
        int safePage = Math.max(0, page);
        int safeSize = size <= 0 ? 20 : Math.min(size, 100);
        int offset = safePage * safeSize;
        SqlFilter filter = reportGroupFilter(status, targetType);
        long total = jdbc.queryForObject("""
                select count(*)
                from (
                  select r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id) as target_id
                  from private.reports r
                """ + filter.whereSql() + """
                  group by r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id)
                ) grouped
                """, Long.class, filter.argsArray());

        List<AdminReportGroupResponse> groups = jdbc.query("""
                select
                  r.target_type,
                  coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id) as target_id,
                  min(r.status) as status,
                  count(*) as report_count,
                  min(r.created_at) as first_reported_at,
                  max(r.created_at) as latest_reported_at,
                  max(left(r.reason, 160)) as target_preview
                from private.reports r
                """ + filter.whereSql() + """
                group by r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id)
                order by max(r.created_at) desc
                limit ? offset ?
                """,
                (rs, rowNum) -> mapReportGroup(rs),
                filter.argsWith(safeSize, offset)
        ).stream()
                .map(group -> {
                    AdminReportTargetResponse target = resolveReportTarget(group.targetType(), group.targetId());
                    return new AdminReportGroupResponse(
                            group.targetType(),
                            group.targetId(),
                            group.status(),
                            group.reportCount(),
                            group.firstReportedAt(),
                            group.latestReportedAt(),
                            group.targetPreview(),
                            target,
                            target == null ? resolveTargetOwner(group.targetType(), group.targetId()) : target.author(),
                            reportEntries(group.targetType(), group.targetId())
                    );
                })
                .toList();
        int totalPages = safeSize == 0 ? 0 : (int) Math.ceil(total / (double) safeSize);
        return new PagedResponse<>(groups, safePage, safeSize, total, totalPages, safePage + 1 >= totalPages);
    }

    @Transactional
    public void actionReportGroup(UUID actorId, String actorRole, AdminReportGroupActionRequest request) {
        String targetType = normalizeTargetType(request.targetType());
        String action = normalizeAction(request.action());
        String reason = normalizeReason(request.reason());
        UUID targetId = request.targetId();
        if ("delete_content".equals(action)) {
            deleteTargetContent(actorId, targetType, targetId, reason);
        } else if ("warn_user".equals(action) || "suspend_user".equals(action) || "ban_user".equals(action)) {
            UUID userId = resolveReportedUser(targetType, targetId);
            if ("warn_user".equals(action)) {
                warnUser(actorId, actorRole, userId, reason);
            } else if ("suspend_user".equals(action)) {
                suspendUser(actorId, actorRole, userId, reason, request.suspendedUntil());
            } else {
                banUser(actorId, actorRole, userId, reason);
            }
        }

        String status = switch (action) {
            case "dismiss" -> "dismissed";
            case "mark_reviewed" -> "reviewed";
            default -> "actioned";
        };
        jdbc.update("""
                update private.reports
                set status = ?, updated_at = now()
                where target_type = ?
                  and coalesce(post_id, review_id, reported_user_id, comment_id) = ?
                  and status = 'open'
                """, status, targetType, targetId);
        recordAudit(actorId, actorRole, "report_group_" + action, targetType, targetId, reason, "{}");
    }

    public PagedResponse<AdminAuditLogResponse> auditLog(
            String actorRole,
            String actionType,
            String targetType,
            int page,
            int size
    ) {
        int safePage = Math.max(0, page);
        int safeSize = size <= 0 ? 25 : Math.min(size, 100);
        int offset = safePage * safeSize;
        SqlFilter filter = auditLogFilter(cleanFilter(actionType), cleanFilter(targetType));
        long total = jdbc.queryForObject("""
                select count(*)
                from private.admin_audit_log a
                """ + filter.whereSql() + """
                """, Long.class, filter.argsArray());
        boolean owner = "owner".equals(normalizeRole(actorRole));
        List<AdminAuditLogResponse> rows = jdbc.query("""
                select a.id, a.actor_id, actor.username as actor_username, a.actor_role,
                  a.action_type, a.target_type, a.target_id,
                  a.reason, a.metadata::text as metadata, a.ip_address, a.user_agent, a.created_at
                from private.admin_audit_log a
                left join public.users actor on actor.id = a.actor_id
                """ + filter.whereSql() + """
                order by a.created_at desc, a.id desc
                limit ? offset ?
                """,
                (rs, rowNum) -> new AdminAuditLogResponse(
                        (UUID) rs.getObject("id"),
                        (UUID) rs.getObject("actor_id"),
                        rs.getString("actor_username"),
                        rs.getString("actor_role"),
                        rs.getString("action_type"),
                        rs.getString("target_type"),
                        (UUID) rs.getObject("target_id"),
                        rs.getString("reason"),
                        Map.of(),
                        owner ? rs.getString("ip_address") : null,
                        owner ? rs.getString("user_agent") : null,
                        offset(rs.getTimestamp("created_at"))
                ),
                filter.argsWith(safeSize, offset)
        );
        int totalPages = safeSize == 0 ? 0 : (int) Math.ceil(total / (double) safeSize);
        return new PagedResponse<>(rows, safePage, safeSize, total, totalPages, safePage + 1 >= totalPages);
    }

    private List<AdminTopMediaResponse> topReviewed(String mediaType, PeriodWindow window) {
        return jdbc.query("""
                select m.media_type::text as media_type, m.tmdb_id, m.title, m.poster_path, count(*) as count
                from public.reviews r
                join public.media m on m.id = r.media_id
                where r.deleted_at is null
                  and m.media_type::text = ?
                """ + window.andClause("r.created_at") + """
                group by m.media_type, m.tmdb_id, m.title, m.poster_path
                order by count(*) desc, m.title asc
                limit 10
                """,
                (rs, rowNum) -> mapTopMedia(rs),
                mediaType
        );
    }

    private List<AdminTopMediaResponse> topFavorited(String mediaType, PeriodWindow window) {
        return jdbc.query("""
                select m.media_type::text as media_type, m.tmdb_id, m.title, m.poster_path, count(*) as count
                from public.library_entries le
                join public.media m on m.id = le.media_id
                where le.is_favorite = true
                  and le.favorited_at is not null
                  and m.media_type::text = ?
                """ + window.andClause("le.favorited_at") + """
                group by m.media_type, m.tmdb_id, m.title, m.poster_path
                order by count(*) desc, m.title asc
                limit 10
                """,
                (rs, rowNum) -> mapTopMedia(rs),
                mediaType
        );
    }

    private List<AdminTopMediaResponse> topPostedMedia(PeriodWindow window) {
        return jdbc.query("""
                select m.media_type::text as media_type, m.tmdb_id, m.title, m.poster_path, count(*) as count
                from public.posts p
                join public.media m on m.id = p.media_id
                where p.deleted_at is null
                """ + window.andClause("p.created_at") + """
                group by m.media_type, m.tmdb_id, m.title, m.poster_path
                order by count(*) desc, m.title asc
                limit 10
                """,
                (rs, rowNum) -> mapTopMedia(rs)
        );
    }

    private List<AdminTopUserResponse> topActiveUsers(PeriodWindow window) {
        return jdbc.query("""
                select u.id, u.username, u.role::text as role, u.avatar_url, count(*) as count
                from (
                  select user_id, created_at from public.posts where deleted_at is null
                  union all
                  select user_id, created_at from public.reviews where deleted_at is null
                  union all
                  select author_id as user_id, created_at from public.comments where deleted_at is null
                ) activity
                join public.users u on u.id = activity.user_id
                where u.is_active = true
                """ + window.andClause("activity.created_at") + """
                group by u.id, u.username, u.role, u.avatar_url
                order by count(*) desc, u.username asc
                limit 10
                """,
                (rs, rowNum) -> new AdminTopUserResponse(
                        (UUID) rs.getObject("id"),
                        rs.getString("username"),
                        rs.getString("role"),
                        rs.getString("avatar_url"),
                        rs.getLong("count")
                )
        );
    }

    private List<AdminTopReportTargetResponse> highestReportTargets(PeriodWindow window) {
        return jdbc.query("""
                select r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id) as target_id,
                  count(*) as report_count, max(left(r.reason, 160)) as preview
                from private.reports r
                where 1 = 1
                """ + window.andClause("r.created_at") + """
                group by r.target_type, coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id)
                order by count(*) desc, max(r.created_at) desc
                limit 10
                """,
                (rs, rowNum) -> new AdminTopReportTargetResponse(
                        rs.getString("target_type"),
                        (UUID) rs.getObject("target_id"),
                        rs.getLong("report_count"),
                        rs.getString("preview")
                )
        );
    }

    private void deleteTargetContent(UUID actorId, String targetType, UUID targetId, String reason) {
        int updated = switch (targetType) {
            case "post" -> jdbc.update("""
                    update public.posts
                    set deleted_at = now(), deleted_by = ?, deletion_reason = ?, updated_at = now()
                    where id = ? and deleted_at is null
                    """, actorId, reason, targetId);
            case "review" -> jdbc.update("""
                    update public.reviews
                    set deleted_at = now(), deleted_by = ?, deletion_reason = ?, updated_at = now()
                    where id = ? and deleted_at is null
                    """, actorId, reason, targetId);
            case "comment" -> jdbc.update("""
                    update public.comments
                    set deleted_at = now(), deleted_by = ?, deletion_reason = ?, updated_at = now()
                    where id = ? and deleted_at is null
                    """, actorId, reason, targetId);
            default -> throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Target is not content");
        };
        if (updated == 0) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Target not found");
        }
    }

    private UUID resolveReportedUser(String targetType, UUID targetId) {
        String sql = switch (targetType) {
            case "user" -> "select id from public.users where id = ?";
            case "post" -> "select user_id from public.posts where id = ?";
            case "review" -> "select user_id from public.reviews where id = ?";
            case "comment" -> "select author_id from public.comments where id = ?";
            default -> throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported target type");
        };
        try {
            return jdbc.queryForObject(sql, UUID.class, targetId);
        } catch (EmptyResultDataAccessException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Target not found");
        }
    }

    private AdminTargetUser requireTargetUser(UUID targetId) {
        try {
            return jdbc.queryForObject("""
                    select id, email, username, role::text as role, account_status::text as account_status
                    from public.users
                    where id = ?
                    """,
                    targetUserMapper(),
                    targetId
            );
        } catch (EmptyResultDataAccessException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found");
        }
    }

    private RowMapper<AdminTargetUser> targetUserMapper() {
        return (rs, rowNum) -> new AdminTargetUser(
                (UUID) rs.getObject("id"),
                rs.getString("email"),
                rs.getString("username"),
                rs.getString("role"),
                rs.getString("account_status")
        );
    }

    private void createAccountNotification(UUID recipientId, String type, String reason) {
        jdbc.update("""
                insert into public.notifications (
                  recipient_id, actor_id, notification_type, preview
                )
                values (?, null, ?::public.notification_type, ?)
                """, recipientId, type, preview(reason));
    }

    private void recordAudit(
            UUID actorId,
            String actorRole,
            String actionType,
            String targetType,
            UUID targetId,
            String reason,
            String metadata
    ) {
        jdbc.update("""
                insert into private.admin_audit_log (
                  actor_id, actor_role, action_type, target_type, target_id, reason, metadata
                )
                values (?, ?, ?, ?, ?, ?, ?::jsonb)
                """, actorId, normalizeRole(actorRole), actionType, targetType, targetId, reason, metadata);
    }

    private long count(String table, String column, PeriodWindow window) {
        return count(table, column, window, null);
    }

    private long count(String table, String column, PeriodWindow window, String extraWhere) {
        String where = " where 1 = 1 " + window.andClause(column);
        if (extraWhere != null && !extraWhere.isBlank()) {
            where += " and " + extraWhere;
        }
        Long value = jdbc.queryForObject("select count(*) from " + table + where, Long.class);
        return value == null ? 0L : value;
    }

    private SqlFilter reportGroupFilter(String status, String targetType) {
        StringBuilder where = new StringBuilder("where 1 = 1");
        List<Object> args = new ArrayList<>();
        if (status != null) {
            where.append(" and r.status = ?");
            args.add(status);
        }
        if (targetType != null) {
            where.append(" and r.target_type = ?");
            args.add(targetType);
        }
        return new SqlFilter(where.toString(), args);
    }

    private SqlFilter auditLogFilter(String actionType, String targetType) {
        StringBuilder where = new StringBuilder("where 1 = 1");
        List<Object> args = new ArrayList<>();
        if (actionType != null) {
            where.append(" and a.action_type = ?");
            args.add(actionType);
        }
        if (targetType != null) {
            where.append(" and a.target_type = ?");
            args.add(targetType);
        }
        return new SqlFilter(where.toString(), args);
    }

    private AdminUserDetailResponse mapUser(ResultSet rs) throws SQLException {
        return new AdminUserDetailResponse(
                (UUID) rs.getObject("id"),
                rs.getString("username"),
                rs.getString("email"),
                rs.getString("role"),
                rs.getString("account_status"),
                rs.getBoolean("email_verified"),
                offset(rs.getTimestamp("created_at")),
                offset(rs.getTimestamp("suspended_until")),
                offset(rs.getTimestamp("ban_delete_after")),
                rs.getString("moderation_reason"),
                rs.getLong("warning_count"),
                rs.getLong("active_session_count")
        );
    }

    private AdminReportGroupResponse mapReportGroup(ResultSet rs) throws SQLException {
        return new AdminReportGroupResponse(
                rs.getString("target_type"),
                (UUID) rs.getObject("target_id"),
                rs.getString("status"),
                rs.getLong("report_count"),
                offset(rs.getTimestamp("first_reported_at")),
                offset(rs.getTimestamp("latest_reported_at")),
                rs.getString("target_preview"),
                null,
                null,
                List.of()
        );
    }

    private AdminReportTargetResponse resolveReportTarget(String targetType, UUID targetId) {
        return switch (targetType) {
            case "post" -> resolvePostReportTarget(targetId);
            case "review" -> resolveReviewReportTarget(targetId);
            case "comment" -> resolveCommentReportTarget(targetId);
            case "user" -> resolveUserReportTarget(targetId);
            default -> null;
        };
    }

    private AdminReportTargetResponse resolvePostReportTarget(UUID targetId) {
        return first(jdbc.query("""
                select
                  p.id, p.body, p.created_at, p.deleted_at,
                  u.id as author_id, u.username as author_username, u.avatar_url as author_avatar, u.role::text as author_role,
                  m.media_type::text as media_type, m.tmdb_id, m.title as media_title, m.poster_path
                from public.posts p
                join public.users u on u.id = p.user_id
                left join public.media m on m.id = p.media_id
                where p.id = ?
                """,
                (rs, rowNum) -> {
                    OffsetDateTime deletedAt = offset(rs.getTimestamp("deleted_at"));
                    String mediaTitle = rs.getString("media_title");
                    return new AdminReportTargetResponse(
                            "post",
                            (UUID) rs.getObject("id"),
                            mediaTitle == null ? "Post by " + rs.getString("author_username") : "Post about " + mediaTitle,
                            rs.getString("body"),
                            deletedAt == null ? "active" : "deleted",
                            "/posts/" + rs.getObject("id"),
                            mapAuthor(rs),
                            mapReportMedia(rs),
                            null,
                            null,
                            null,
                            offset(rs.getTimestamp("created_at")),
                            deletedAt
                    );
                },
                targetId
        ));
    }

    private AdminReportTargetResponse resolveReviewReportTarget(UUID targetId) {
        return first(jdbc.query("""
                select
                  r.id, r.body, r.target_type as review_target_type, r.season_number, r.episode_number,
                  r.created_at, r.deleted_at,
                  u.id as author_id, u.username as author_username, u.avatar_url as author_avatar, u.role::text as author_role,
                  m.media_type::text as media_type, m.tmdb_id, m.title as media_title, m.poster_path
                from public.reviews r
                join public.users u on u.id = r.user_id
                join public.media m on m.id = r.media_id
                where r.id = ?
                """,
                (rs, rowNum) -> {
                    OffsetDateTime deletedAt = offset(rs.getTimestamp("deleted_at"));
                    return new AdminReportTargetResponse(
                            "review",
                            (UUID) rs.getObject("id"),
                            reviewTitle(rs),
                            rs.getString("body"),
                            deletedAt == null ? "active" : "deleted",
                            "/reviews/" + rs.getObject("id"),
                            mapAuthor(rs),
                            mapReportMedia(rs),
                            rs.getString("review_target_type"),
                            (Integer) rs.getObject("season_number"),
                            (Integer) rs.getObject("episode_number"),
                            offset(rs.getTimestamp("created_at")),
                            deletedAt
                    );
                },
                targetId
        ));
    }

    private AdminReportTargetResponse resolveCommentReportTarget(UUID targetId) {
        return first(jdbc.query("""
                select
                  c.id, c.body, c.target_type::text as comment_target_type, c.post_id, c.review_id,
                  c.created_at, c.deleted_at,
                  u.id as author_id, u.username as author_username, u.avatar_url as author_avatar, u.role::text as author_role,
                  coalesce(pm.media_type::text, rm.media_type::text) as media_type,
                  coalesce(pm.tmdb_id, rm.tmdb_id) as tmdb_id,
                  coalesce(pm.title, rm.title) as media_title,
                  coalesce(pm.poster_path, rm.poster_path) as poster_path
                from public.comments c
                join public.users u on u.id = c.author_id
                left join public.posts p on p.id = c.post_id
                left join public.media pm on pm.id = p.media_id
                left join public.reviews rv on rv.id = c.review_id
                left join public.media rm on rm.id = rv.media_id
                where c.id = ?
                """,
                (rs, rowNum) -> {
                    OffsetDateTime deletedAt = offset(rs.getTimestamp("deleted_at"));
                    String commentTargetType = rs.getString("comment_target_type");
                    UUID postId = (UUID) rs.getObject("post_id");
                    UUID reviewId = (UUID) rs.getObject("review_id");
                    return new AdminReportTargetResponse(
                            "comment",
                            (UUID) rs.getObject("id"),
                            commentTitle(commentTargetType, rs.getString("media_title")),
                            rs.getString("body"),
                            deletedAt == null ? "active" : "deleted",
                            commentUrl(commentTargetType, postId, reviewId, (UUID) rs.getObject("id")),
                            mapAuthor(rs),
                            mapReportMedia(rs),
                            null,
                            null,
                            null,
                            offset(rs.getTimestamp("created_at")),
                            deletedAt
                    );
                },
                targetId
        ));
    }

    private AdminReportTargetResponse resolveUserReportTarget(UUID targetId) {
        return first(jdbc.query("""
                select id, username, avatar_url, role::text as role, account_status::text as account_status, created_at
                from public.users
                where id = ?
                """,
                (rs, rowNum) -> {
                    String username = rs.getString("username");
                    return new AdminReportTargetResponse(
                            "user",
                            (UUID) rs.getObject("id"),
                            "User @" + username,
                            null,
                            rs.getString("account_status"),
                            "/u/" + encodePathSegment(username),
                            new ActorSummaryResponse(
                                    (UUID) rs.getObject("id"),
                                    username,
                                    rs.getString("avatar_url"),
                                    rs.getString("role")
                            ),
                            null,
                            null,
                            null,
                            null,
                            offset(rs.getTimestamp("created_at")),
                            null
                    );
                },
                targetId
        ));
    }

    private List<AdminReportEntryResponse> reportEntries(String targetType, UUID targetId) {
        return jdbc.query("""
                select
                  r.id, r.reason, r.status, r.created_at,
                  u.id as reporter_id, u.username as reporter_username, u.avatar_url as reporter_avatar, u.role::text as reporter_role
                from private.reports r
                join public.users u on u.id = r.reporter_id
                where r.target_type = ?
                  and coalesce(r.post_id, r.review_id, r.reported_user_id, r.comment_id) = ?
                order by r.created_at desc
                """,
                (rs, rowNum) -> new AdminReportEntryResponse(
                        (UUID) rs.getObject("id"),
                        new ActorSummaryResponse(
                                (UUID) rs.getObject("reporter_id"),
                                rs.getString("reporter_username"),
                                rs.getString("reporter_avatar"),
                                rs.getString("reporter_role")
                        ),
                        rs.getString("reason"),
                        rs.getString("status"),
                        offset(rs.getTimestamp("created_at"))
                ),
                targetType,
                targetId
        );
    }

    private <T> T first(List<T> rows) {
        return rows.isEmpty() ? null : rows.getFirst();
    }

    private ActorSummaryResponse mapAuthor(ResultSet rs) throws SQLException {
        return new ActorSummaryResponse(
                (UUID) rs.getObject("author_id"),
                rs.getString("author_username"),
                rs.getString("author_avatar"),
                rs.getString("author_role")
        );
    }

    private FeedMediaSummaryResponse mapReportMedia(ResultSet rs) throws SQLException {
        String mediaType = rs.getString("media_type");
        if (mediaType == null) {
            return null;
        }
        return new FeedMediaSummaryResponse(
                mediaType,
                rs.getLong("tmdb_id"),
                rs.getString("media_title"),
                rs.getString("poster_path")
        );
    }

    private String reviewTitle(ResultSet rs) throws SQLException {
        String mediaTitle = rs.getString("media_title");
        String reviewTargetType = rs.getString("review_target_type");
        Integer seasonNumber = (Integer) rs.getObject("season_number");
        Integer episodeNumber = (Integer) rs.getObject("episode_number");
        if ("episode".equals(reviewTargetType) && seasonNumber != null && episodeNumber != null) {
            return "Episode review of " + mediaTitle + " S" + seasonNumber + "E" + episodeNumber;
        }
        if ("season".equals(reviewTargetType) && seasonNumber != null) {
            return "Season review of " + mediaTitle + " S" + seasonNumber;
        }
        return "Review of " + mediaTitle;
    }

    private String commentTitle(String commentTargetType, String mediaTitle) {
        String targetLabel = "review".equals(commentTargetType) ? "review" : "post";
        return mediaTitle == null ? "Comment on " + targetLabel : "Comment on " + targetLabel + " about " + mediaTitle;
    }

    private String commentUrl(String commentTargetType, UUID postId, UUID reviewId, UUID commentId) {
        if ("review".equals(commentTargetType) && reviewId != null) {
            return "/reviews/" + reviewId + "#comment-" + commentId;
        }
        if (postId != null) {
            return "/posts/" + postId + "#comment-" + commentId;
        }
        return null;
    }

    private String encodePathSegment(String value) {
        return URLEncoder.encode(value, StandardCharsets.UTF_8).replace("+", "%20");
    }

    private ActorSummaryResponse resolveTargetOwner(String targetType, UUID targetId) {
        String sql = switch (targetType) {
            case "user" -> """
                    select id, username, avatar_url, role::text as role
                    from public.users
                    where id = ?
                    """;
            case "post" -> """
                    select u.id, u.username, u.avatar_url, u.role::text as role
                    from public.posts p
                    join public.users u on u.id = p.user_id
                    where p.id = ?
                    """;
            case "review" -> """
                    select u.id, u.username, u.avatar_url, u.role::text as role
                    from public.reviews r
                    join public.users u on u.id = r.user_id
                    where r.id = ?
                    """;
            case "comment" -> """
                    select u.id, u.username, u.avatar_url, u.role::text as role
                    from public.comments c
                    join public.users u on u.id = c.author_id
                    where c.id = ?
                    """;
            default -> null;
        };
        if (sql == null) {
            return null;
        }
        try {
            return jdbc.queryForObject(sql,
                    (rs, rowNum) -> new ActorSummaryResponse(
                            (UUID) rs.getObject("id"),
                            rs.getString("username"),
                            rs.getString("avatar_url"),
                            rs.getString("role")
                    ),
                    targetId
            );
        } catch (EmptyResultDataAccessException exception) {
            return null;
        }
    }

    private AdminTopMediaResponse mapTopMedia(ResultSet rs) throws SQLException {
        return new AdminTopMediaResponse(
                rs.getString("media_type"),
                rs.getLong("tmdb_id"),
                rs.getString("title"),
                rs.getString("poster_path"),
                rs.getLong("count")
        );
    }

    private void trySendWarningEmail(AdminTargetUser target, String reason) {
        try {
            emailSender.sendWarningEmail(target.email(), target.username(), reason, 1);
        } catch (RuntimeException ignored) {
        }
    }

    private void trySendSuspensionEmail(AdminTargetUser target, String reason, OffsetDateTime suspendedUntil) {
        try {
            emailSender.sendSuspensionEmail(target.email(), target.username(), reason, suspendedUntil, "support@quacktrack.tv");
        } catch (RuntimeException ignored) {
        }
    }

    private void trySendBanEmail(AdminTargetUser target, String reason, OffsetDateTime deleteAfter) {
        try {
            emailSender.sendBanEmail(target.email(), target.username(), reason, deleteAfter, "support@quacktrack.tv");
        } catch (RuntimeException ignored) {
        }
    }

    private void requireAdminRole(String role) {
        if (roleRank(role) < 2) {
            throw new ResponseStatusException(HttpStatus.FORBIDDEN, "Admin role is required");
        }
    }

    private void ensureCanAct(String actorRole, String targetRole) {
        if (roleRank(actorRole) <= roleRank(targetRole)) {
            throw new ResponseStatusException(HttpStatus.FORBIDDEN, "You cannot act on this user");
        }
    }

    private String normalizeIdentifier(String rawIdentifier) {
        String identifier = rawIdentifier == null ? "" : rawIdentifier.strip();
        if (identifier.isEmpty()) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "identifier is required");
        }
        if (identifier.length() > 254) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "identifier is too long");
        }
        return identifier;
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

    private String normalizePeriod(String rawPeriod) {
        String period = rawPeriod == null || rawPeriod.isBlank()
                ? "lifetime"
                : rawPeriod.strip().toLowerCase(Locale.ROOT);
        if (!PERIODS.contains(period)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported stats period");
        }
        return period;
    }

    private String normalizeRole(String role) {
        String value = role == null ? "user" : role.strip().toLowerCase(Locale.ROOT);
        return value.isEmpty() ? "user" : value;
    }

    private String normalizeOptionalStatus(String status) {
        String value = cleanFilter(status);
        if (value == null) {
            return null;
        }
        if (!List.of("open", "reviewed", "dismissed", "actioned").contains(value)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported report status");
        }
        return value;
    }

    private String normalizeOptionalTargetType(String targetType) {
        String value = cleanFilter(targetType);
        return value == null ? null : normalizeTargetType(value);
    }

    private String normalizeTargetType(String targetType) {
        String value = targetType == null ? "" : targetType.strip().toLowerCase(Locale.ROOT);
        if (!List.of("post", "review", "user", "comment").contains(value)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported report target");
        }
        return value;
    }

    private String normalizeAction(String action) {
        String value = action == null ? "" : action.strip().toLowerCase(Locale.ROOT);
        if (!List.of("dismiss", "mark_reviewed", "delete_content", "warn_user", "suspend_user", "ban_user").contains(value)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported report action");
        }
        return value;
    }

    private String cleanFilter(String value) {
        if (value == null || value.isBlank()) {
            return null;
        }
        return value.strip().toLowerCase(Locale.ROOT);
    }

    private int roleRank(String role) {
        return switch (normalizeRole(role)) {
            case "owner" -> 3;
            case "admin" -> 2;
            case "moderator" -> 1;
            default -> 0;
        };
    }

    private String preview(String value) {
        String compact = value.replaceAll("\\s+", " ").strip();
        if (compact.length() <= MAX_PREVIEW_LENGTH) {
            return compact;
        }
        return compact.substring(0, MAX_PREVIEW_LENGTH - 1).stripTrailing() + "...";
    }

    private OffsetDateTime offset(Timestamp timestamp) {
        return timestamp == null ? null : timestamp.toInstant().atOffset(ZoneOffset.UTC);
    }

    private PeriodWindow window(String period) {
        return switch (period) {
            case "365d" -> new PeriodWindow("365 days");
            case "30d" -> new PeriodWindow("30 days");
            case "7d" -> new PeriodWindow("7 days");
            default -> PeriodWindow.lifetime();
        };
    }

    private record AdminTargetUser(UUID id, String email, String username, String role, String accountStatus) {
    }

    private record PeriodWindow(String interval) {
        static PeriodWindow lifetime() {
            return new PeriodWindow(null);
        }

        String andClause(String column) {
            if (interval == null) {
                return "";
            }
            return " and " + column + " >= now() - interval '" + interval + "' ";
        }
    }

    private record SqlFilter(String whereSql, List<Object> args) {
        @Override
        public String whereSql() {
            return whereSql + System.lineSeparator();
        }

        Object[] argsArray() {
            return args.toArray();
        }

        Object[] argsWith(Object... tail) {
            List<Object> values = new ArrayList<>(args);
            for (Object value : tail) {
                values.add(value);
            }
            return values.toArray();
        }
    }
}
