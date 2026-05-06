package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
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
import java.time.OffsetDateTime;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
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
    void auditLogDoesNotUseUntypedNullableFilterParameters() {
        CapturingJdbcTemplate jdbc = new CapturingJdbcTemplate();
        AdminService service = new AdminService(jdbc, mock(SessionService.class), mock(ModerationEmailSender.class));

        service.auditLog("admin", "suspend_user", null, 0, 25);

        assertFalse(jdbc.sqlStatements.stream().anyMatch(sql -> sql.contains("? is null")));
        assertFalse(jdbc.arguments.stream().flatMap(Arrays::stream).anyMatch(argument -> argument == null));
        assertSqlKeywordsAreSeparated(jdbc.sqlStatements);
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

    private static final class CapturingJdbcTemplate extends JdbcTemplate {
        private final List<String> sqlStatements = new ArrayList<>();
        private final List<Object[]> arguments = new ArrayList<>();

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
}
