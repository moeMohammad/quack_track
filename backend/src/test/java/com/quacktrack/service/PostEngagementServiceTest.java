package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.quacktrack.dto.response.FeedItemResponse;
import java.util.UUID;
import org.mockito.ArgumentCaptor;
import org.springframework.jdbc.core.RowMapper;
import org.junit.jupiter.api.Test;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.test.util.ReflectionTestUtils;

class PostEngagementServiceTest {

    @Test
    void notificationPreviewPreservesMarkdownSyntax() {
        PostEngagementService service = new PostEngagementService(mock(JdbcTemplate.class));

        String preview = ReflectionTestUtils.invokeMethod(
                service,
                "preview",
                "  **bold** and ||secret|| with `code`  "
        );

        assertEquals("**bold** and ||secret|| with `code`", preview);
    }

    @Test
    void getPostSelectsGeneratedPostActivityType() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        FeedItemResponse response = mock(FeedItemResponse.class);
        when(jdbc.queryForObject(anyString(), any(RowMapper.class), any(Object[].class))).thenReturn(response);
        PostEngagementService service = new PostEngagementService(jdbc);

        service.getPost(UUID.randomUUID(), UUID.randomUUID());

        ArgumentCaptor<String> sqlCaptor = ArgumentCaptor.forClass(String.class);
        verify(jdbc).queryForObject(sqlCaptor.capture(), any(RowMapper.class), any(Object[].class));
        String sql = sqlCaptor.getValue();
        assertTrue(sql.contains("generated_post_activity.activity_type as activity_type"));
        assertTrue(sql.contains("ae.post_id = p.id"));
    }
}
