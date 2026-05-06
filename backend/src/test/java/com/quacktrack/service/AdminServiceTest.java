package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.contains;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.OffsetDateTime;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.regex.Pattern;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.web.server.ResponseStatusException;

class AdminServiceTest {

    @Test
    void exactUserLookupDoesNotUsePartialSearch() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        AdminService service = new AdminService(jdbc, mock(SessionService.class), mock(ModerationEmailSender.class));

        service.lookupUser("duck@example.com", "admin");

        verify(jdbc).query(
                contains("email_verified_at is not null as email_verified"),
                any(RowMapper.class),
                eq("duck@example.com"),
                eq("duck@example.com")
        );
    }

    @Test
    void statsCountVerifiedUsersByVerifiedTimestamp() {
        CapturingJdbcTemplate jdbc = new CapturingJdbcTemplate();
        AdminService service = new AdminService(jdbc, mock(SessionService.class), mock(ModerationEmailSender.class));

        service.stats("lifetime");

        assertTrue(jdbc.sqlStatements.stream().anyMatch(sql -> sql.contains("email_verified_at is not null")));
        assertFalse(jdbc.sqlStatements.stream().anyMatch(sql -> sql.contains("email_verified = true")));
        assertSqlKeywordsAreSeparated(jdbc.sqlStatements);
    }

    @Test
    void reportGroupsDoNotUseUntypedNullableFilterParameters() {
        CapturingJdbcTemplate jdbc = new CapturingJdbcTemplate();
        AdminService service = new AdminService(jdbc, mock(SessionService.class), mock(ModerationEmailSender.class));

        service.reportGroups("open", null, 0, 20);

        assertFalse(jdbc.sqlStatements.stream().anyMatch(sql -> sql.contains("? is null")));
        assertFalse(jdbc.arguments.stream().flatMap(Arrays::stream).anyMatch(argument -> argument == null));
        assertSqlKeywordsAreSeparated(jdbc.sqlStatements);
    }

    @Test
    void reportGroupsIncludeReportedPostTargetDetails() {
        ReportTargetJdbcTemplate jdbc = new ReportTargetJdbcTemplate();
        AdminService service = new AdminService(jdbc, mock(SessionService.class), mock(ModerationEmailSender.class));

        var page = service.reportGroups("open", "post", 0, 20);
        var group = page.content().getFirst();

        assertNotNull(group.target());
        assertEquals("Reported post body", group.target().body());
        assertEquals("/posts/" + jdbc.postId, group.target().url());
        assertEquals("Duck Fan", group.target().author().username());
        assertEquals("Northwind", group.target().media().title());
    }

    @Test
    void auditLogDoesNotUseUntypedNullableFilterParameters() {
        CapturingJdbcTemplate jdbc = new CapturingJdbcTemplate();
        AdminService service = new AdminService(jdbc, mock(SessionService.class), mock(ModerationEmailSender.class));

        service.auditLog("admin", "suspend_user", null, 0, 25);

        assertFalse(jdbc.sqlStatements.stream().anyMatch(sql -> sql.contains("? is null")));
        assertFalse(jdbc.arguments.stream().flatMap(Arrays::stream).anyMatch(argument -> argument == null));
        assertSqlKeywordsAreSeparated(jdbc.sqlStatements);
    }

    @Test
    void auditLogIncludesActorUsername() {
        AuditLogJdbcTemplate jdbc = new AuditLogJdbcTemplate();
        AdminService service = new AdminService(jdbc, mock(SessionService.class), mock(ModerationEmailSender.class));

        var page = service.auditLog("admin", null, null, 0, 25);
        var entry = page.content().getFirst();

        assertEquals("mohammad", entry.actorUsername());
        assertTrue(jdbc.sqlStatements.stream().anyMatch(sql -> sql.contains("left join public.users actor")));
    }

    @Test
    void adminCannotSuspendAnotherAdmin() {
        UUID actorId = UUID.randomUUID();
        UUID targetId = UUID.randomUUID();
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        AdminService service = new AdminService(jdbc, mock(SessionService.class), mock(ModerationEmailSender.class));
        stubUserForAction(jdbc, targetId, "admin", "active");

        ResponseStatusException exception = assertThrows(
                ResponseStatusException.class,
                () -> service.suspendUser(
                        actorId,
                        "admin",
                        targetId,
                        "Policy violation",
                        OffsetDateTime.parse("2026-06-01T00:00:00Z")
                )
        );

        assertEquals(HttpStatus.FORBIDDEN, exception.getStatusCode());
    }

    @Test
    void suspendUserRequiresReasonAndRevokesSessions() {
        UUID actorId = UUID.randomUUID();
        UUID targetId = UUID.randomUUID();
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        SessionService sessionService = mock(SessionService.class);
        AdminService service = new AdminService(jdbc, sessionService, mock(ModerationEmailSender.class));
        stubUserForAction(jdbc, targetId, "user", "active");
        OffsetDateTime suspendedUntil = OffsetDateTime.parse("2026-06-01T00:00:00Z");
        when(jdbc.update(contains("set account_status = 'suspended'"), any(), any(), any(), any())).thenReturn(1);

        service.suspendUser(actorId, "admin", targetId, "Policy violation", suspendedUntil);

        verify(sessionService).revokeAllForUser(targetId);
        verify(jdbc).update(contains("insert into private.admin_audit_log"), eq(actorId), eq("admin"), any(), any(), eq(targetId), eq("Policy violation"), any());
    }

    @Test
    void anonymizeAfterBanUsesConstraintSafeUserFields() {
        UUID actorId = UUID.randomUUID();
        UUID targetId = UUID.randomUUID();
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        SessionService sessionService = mock(SessionService.class);
        AdminService service = new AdminService(jdbc, sessionService, mock(ModerationEmailSender.class));
        stubUserForAction(jdbc, targetId, "user", "banned");
        when(jdbc.update(contains("update public.users"), eq(targetId))).thenReturn(1);

        service.anonymizeAfterBan(actorId, "admin", targetId, "Appeal window expired");

        verify(jdbc).update(contains("username = concat('deleted_',"), eq(targetId));
        verify(jdbc).update(contains("bio = ''"), eq(targetId));
        verify(sessionService).revokeAllForUser(targetId);
        verify(jdbc).update(
                contains("insert into private.admin_audit_log"),
                eq(actorId),
                eq("admin"),
                eq("anonymize_after_ban"),
                eq("user"),
                eq(targetId),
                eq("Appeal window expired"),
                eq("{}")
        );
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private void stubUserForAction(JdbcTemplate jdbc, UUID targetId, String role, String accountStatus) {
        when(jdbc.queryForObject(anyString(), any(RowMapper.class), eq(targetId))).thenAnswer(invocation -> {
            RowMapper mapper = invocation.getArgument(1);
            ResultSet resultSet = mock(ResultSet.class);
            when(resultSet.getObject("id")).thenReturn(targetId);
            when(resultSet.getString("email")).thenReturn("duck@example.com");
            when(resultSet.getString("username")).thenReturn("Duck Fan");
            when(resultSet.getString("role")).thenReturn(role);
            when(resultSet.getString("account_status")).thenReturn(accountStatus);
            return mapper.mapRow(resultSet, 0);
        });
    }

    private void assertSqlKeywordsAreSeparated(List<String> sqlStatements) {
        Pattern gluedKeyword = Pattern.compile("(?i)(\\?|\\w)(group\\s+by|order\\s+by|limit|offset)\\b");
        assertFalse(sqlStatements.stream().anyMatch(sql -> gluedKeyword.matcher(sql).find()));
    }

    private static class CapturingJdbcTemplate extends JdbcTemplate {
        protected final List<String> sqlStatements = new ArrayList<>();
        protected final List<Object[]> arguments = new ArrayList<>();

        @Override
        public <T> T queryForObject(String sql, Class<T> requiredType) {
            sqlStatements.add(sql);
            arguments.add(new Object[0]);
            return requiredType.cast(0L);
        }

        @Override
        public <T> T queryForObject(String sql, Class<T> requiredType, Object... args) {
            sqlStatements.add(sql);
            arguments.add(args == null ? new Object[0] : args);
            return requiredType.cast(0L);
        }

        @Override
        public <T> List<T> query(String sql, RowMapper<T> rowMapper) {
            sqlStatements.add(sql);
            arguments.add(new Object[0]);
            return List.of();
        }

        @Override
        public <T> List<T> query(String sql, RowMapper<T> rowMapper, Object... args) {
            sqlStatements.add(sql);
            arguments.add(args == null ? new Object[0] : args);
            return List.of();
        }
    }

    private static final class ReportTargetJdbcTemplate extends CapturingJdbcTemplate {
        private final UUID postId = UUID.randomUUID();
        private final UUID userId = UUID.randomUUID();

        @Override
        public <T> T queryForObject(String sql, Class<T> requiredType, Object... args) {
            if (requiredType == Long.class) {
                return requiredType.cast(1L);
            }
            return super.queryForObject(sql, requiredType, args);
        }

        @Override
        public <T> List<T> query(String sql, RowMapper<T> rowMapper, Object... args) {
            if (sql.contains("report_count")) {
                return List.of(map(rowMapper, resultSet(Map.of(
                        "target_type", "post",
                        "target_id", postId,
                        "status", "open",
                        "report_count", 1L,
                        "first_reported_at", Timestamp.valueOf("2026-05-01 10:00:00"),
                        "latest_reported_at", Timestamp.valueOf("2026-05-01 10:00:00"),
                        "target_preview", "Reporter reason"
                ))));
            }
            if (sql.contains("from public.posts p")) {
                return List.of(map(rowMapper, resultSet(Map.ofEntries(
                        Map.entry("id", postId),
                        Map.entry("body", "Reported post body"),
                        Map.entry("created_at", Timestamp.valueOf("2026-04-30 12:00:00")),
                        Map.entry("author_id", userId),
                        Map.entry("author_username", "Duck Fan"),
                        Map.entry("author_avatar", ""),
                        Map.entry("author_role", "user"),
                        Map.entry("media_type", "tv"),
                        Map.entry("tmdb_id", 202L),
                        Map.entry("media_title", "Northwind"),
                        Map.entry("poster_path", "/northwind.jpg")
                ))));
            }
            if (sql.contains("from private.reports r")) {
                return List.of();
            }
            return super.query(sql, rowMapper, args);
        }
    }

    private static final class AuditLogJdbcTemplate extends CapturingJdbcTemplate {
        private final UUID actorId = UUID.randomUUID();
        private final UUID targetId = UUID.randomUUID();

        @Override
        public <T> T queryForObject(String sql, Class<T> requiredType, Object... args) {
            sqlStatements.add(sql);
            arguments.add(args == null ? new Object[0] : args);
            if (requiredType == Long.class) {
                return requiredType.cast(1L);
            }
            return super.queryForObject(sql, requiredType, args);
        }

        @Override
        public <T> List<T> query(String sql, RowMapper<T> rowMapper, Object... args) {
            sqlStatements.add(sql);
            arguments.add(args == null ? new Object[0] : args);
            if (sql.contains("private.admin_audit_log")) {
                return List.of(map(rowMapper, resultSet(Map.ofEntries(
                        Map.entry("id", UUID.randomUUID()),
                        Map.entry("actor_id", actorId),
                        Map.entry("actor_role", "owner"),
                        Map.entry("actor_username", "mohammad"),
                        Map.entry("action_type", "suspend_user"),
                        Map.entry("target_type", "user"),
                        Map.entry("target_id", targetId),
                        Map.entry("reason", "spam"),
                        Map.entry("ip_address", "127.0.0.1"),
                        Map.entry("user_agent", "JUnit"),
                        Map.entry("created_at", Timestamp.valueOf("2026-05-07 00:29:32"))
                ))));
            }
            return List.of();
        }
    }

    private static <T> T map(RowMapper<T> rowMapper, ResultSet resultSet) {
        try {
            return rowMapper.mapRow(resultSet, 0);
        } catch (SQLException exception) {
            throw new AssertionError(exception);
        }
    }

    private static ResultSet resultSet(Map<String, Object> values) {
        ResultSet resultSet = mock(ResultSet.class);
        try {
            when(resultSet.getObject(anyString())).thenAnswer(invocation -> values.get(invocation.getArgument(0)));
            when(resultSet.getString(anyString())).thenAnswer(invocation -> {
                Object value = values.get(invocation.getArgument(0));
                return value == null ? null : value.toString();
            });
            when(resultSet.getLong(anyString())).thenAnswer(invocation -> {
                Object value = values.get(invocation.getArgument(0));
                return value instanceof Number number ? number.longValue() : 0L;
            });
            when(resultSet.getTimestamp(anyString())).thenAnswer(invocation -> values.get(invocation.getArgument(0)));
        } catch (SQLException exception) {
            throw new AssertionError(exception);
        }
        return resultSet;
    }
}
