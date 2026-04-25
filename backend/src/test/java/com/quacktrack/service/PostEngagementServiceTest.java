package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.mockito.Mockito.mock;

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
}
