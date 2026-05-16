package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.contains;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import java.sql.ResultSet;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.web.server.ResponseStatusException;

class ReportServiceTest {

    @Test
    void generatedPostReportIsRejected() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        ReportService service = new ReportService(jdbc);
        stubPostTarget(jdbc, UUID.randomUUID(), true);

        ResponseStatusException exception = assertThrows(
                ResponseStatusException.class,
                () -> service.report(UUID.randomUUID(), "post", UUID.randomUUID(), "Spam")
        );

        assertEquals(HttpStatus.BAD_REQUEST, exception.getStatusCode());
        verify(jdbc, never()).update(contains("insert into private.reports"), any(), any(), any());
    }

    @Test
    void postReportsRequireActiveAuthors() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        ReportService service = new ReportService(jdbc);
        stubPostTarget(jdbc, UUID.randomUUID(), false);

        service.report(UUID.randomUUID(), "post", UUID.randomUUID(), "Spam");

        ArgumentCaptor<String> sqlCaptor = ArgumentCaptor.forClass(String.class);
        verify(jdbc).queryForObject(sqlCaptor.capture(), any(RowMapper.class), any(Object[].class));
        assertTrue(sqlCaptor.getValue().contains("u.is_active = true"));
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private void stubPostTarget(JdbcTemplate jdbc, UUID userId, boolean generated) {
        when(jdbc.queryForObject(anyString(), any(RowMapper.class), any(Object[].class))).thenAnswer(invocation -> {
            RowMapper mapper = invocation.getArgument(1);
            ResultSet resultSet = mock(ResultSet.class);
            when(resultSet.getObject("user_id")).thenReturn(userId);
            when(resultSet.getBoolean("generated")).thenReturn(generated);
            return mapper.mapRow(resultSet, 0);
        });
    }
}
