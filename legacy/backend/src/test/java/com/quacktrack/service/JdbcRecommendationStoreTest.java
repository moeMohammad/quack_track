package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import java.util.List;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;

class JdbcRecommendationStoreTest {

    @Test
    @SuppressWarnings({"unchecked", "rawtypes"})
    void socialCandidatesOnlyReadCompletedFavoriteOrHighScoredFollowedTitles() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        when(jdbc.query(anyString(), any(RowMapper.class), any(Object[].class))).thenReturn(List.of());
        JdbcRecommendationStore store = new JdbcRecommendationStore(jdbc);

        store.loadSocialCandidates(UUID.randomUUID());

        ArgumentCaptor<String> sql = ArgumentCaptor.forClass(String.class);
        verify(jdbc).query(sql.capture(), any(RowMapper.class), any(Object[].class));

        assertTrue(sql.getValue().contains("le.status = 'completed'::public.library_status"));
        assertTrue(sql.getValue().contains("le.is_favorite = true"));
        assertTrue(sql.getValue().contains("le.score >= 7"));
    }

    @Test
    @SuppressWarnings({"unchecked", "rawtypes"})
    void socialCandidatesExcludeInactiveFollowees() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        when(jdbc.query(anyString(), any(RowMapper.class), any(Object[].class))).thenReturn(List.of());
        JdbcRecommendationStore store = new JdbcRecommendationStore(jdbc);

        store.loadSocialCandidates(UUID.randomUUID());

        ArgumentCaptor<String> sql = ArgumentCaptor.forClass(String.class);
        verify(jdbc).query(sql.capture(), any(RowMapper.class), any(Object[].class));

        assertTrue(sql.getValue().contains("u.is_active = true"));
    }
}
