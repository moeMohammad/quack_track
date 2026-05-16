package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import java.sql.ResultSet;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.List;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;

class AnnouncementServiceTest {

    @Test
    void activeAnnouncementsAreFilteredByPlacementAndSchedule() throws Exception {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        AnnouncementService service = new AnnouncementService(jdbc);
        UUID announcementId = UUID.randomUUID();
        when(jdbc.query(anyString(), any(RowMapper.class), eq("home"))).thenAnswer(invocation -> {
            RowMapper<?> mapper = invocation.getArgument(1);
            ResultSet rs = mock(ResultSet.class);
            when(rs.getObject("id")).thenReturn(announcementId);
            when(rs.getString("title")).thenReturn("Service update");
            when(rs.getString("body")).thenReturn("New tools are live.");
            when(rs.getString("status")).thenReturn("published");
            when(rs.getArray("placements")).thenReturn(new SimpleStringArray(new String[]{"home", "social"}));
            when(rs.getTimestamp("starts_at")).thenReturn(Timestamp.from(Instant.parse("2026-05-01T00:00:00Z")));
            when(rs.getTimestamp("expires_at")).thenReturn(null);
            when(rs.getTimestamp("published_at")).thenReturn(Timestamp.from(Instant.parse("2026-05-01T00:00:00Z")));
            when(rs.getTimestamp("created_at")).thenReturn(Timestamp.from(Instant.parse("2026-05-01T00:00:00Z")));
            when(rs.getTimestamp("updated_at")).thenReturn(Timestamp.from(Instant.parse("2026-05-01T00:00:00Z")));
            return List.of(mapper.mapRow(rs, 0));
        });

        var announcements = service.active("home");

        assertEquals(1, announcements.size());
        assertEquals("Service update", announcements.get(0).title());
        verify(jdbc).query(anyString(), any(RowMapper.class), eq("home"));
    }

    private record SimpleStringArray(String[] values) implements java.sql.Array {
        @Override public String getBaseTypeName() { return "text"; }
        @Override public int getBaseType() { return java.sql.Types.VARCHAR; }
        @Override public Object getArray() { return values; }
        @Override public Object getArray(java.util.Map<String, Class<?>> map) { return values; }
        @Override public Object getArray(long index, int count) { return values; }
        @Override public Object getArray(long index, int count, java.util.Map<String, Class<?>> map) { return values; }
        @Override public java.sql.ResultSet getResultSet() { return null; }
        @Override public java.sql.ResultSet getResultSet(java.util.Map<String, Class<?>> map) { return null; }
        @Override public java.sql.ResultSet getResultSet(long index, int count) { return null; }
        @Override public java.sql.ResultSet getResultSet(long index, int count, java.util.Map<String, Class<?>> map) { return null; }
        @Override public void free() {}
    }
}
