package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.contains;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.ArgumentMatchers.isNull;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.when;

import com.quacktrack.config.ModerationProperties;
import java.sql.ResultSet;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.web.server.ResponseStatusException;

class ModerationServiceTest {

    @Test
    void selfPostDeletionAllowsMissingReason() {
        UUID userId = UUID.randomUUID();
        UUID postId = UUID.randomUUID();
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        SessionService sessionService = mock(SessionService.class);
        ModerationEmailSender emailSender = mock(ModerationEmailSender.class);
        ModerationService service = service(jdbc, sessionService, emailSender);
        stubPostTarget(jdbc, userId);
        when(jdbc.update(contains("update public.posts"), eq(userId), isNull(), eq(postId))).thenReturn(1);

        service.deletePost(userId, "user", postId, null, false);

        verify(jdbc).update(contains("update public.posts"), eq(userId), isNull(), eq(postId));
        verifyNoInteractions(sessionService, emailSender);
    }

    @Test
    void staffPostDeletionStillRequiresReason() {
        UUID moderatorId = UUID.randomUUID();
        UUID authorId = UUID.randomUUID();
        UUID postId = UUID.randomUUID();
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        ModerationService service = service(jdbc, mock(SessionService.class), mock(ModerationEmailSender.class));
        stubPostTarget(jdbc, authorId);

        ResponseStatusException exception = assertThrows(
                ResponseStatusException.class,
                () -> service.deletePost(moderatorId, "moderator", postId, " ", false)
        );

        assertEquals(HttpStatus.BAD_REQUEST, exception.getStatusCode());
        verify(jdbc, never()).update(contains("update public.posts"), any(), any(), any());
    }

    @Test
    void selfReviewDeletionAllowsMissingReason() {
        UUID userId = UUID.randomUUID();
        UUID reviewId = UUID.randomUUID();
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        SessionService sessionService = mock(SessionService.class);
        ModerationEmailSender emailSender = mock(ModerationEmailSender.class);
        ModerationService service = service(jdbc, sessionService, emailSender);
        stubReviewTarget(jdbc, userId);
        when(jdbc.update(contains("update public.reviews"), eq(userId), isNull(), eq(reviewId))).thenReturn(1);

        service.deleteReview(userId, "user", reviewId, null, false);

        verify(jdbc).update(contains("update public.reviews"), eq(userId), isNull(), eq(reviewId));
        verifyNoInteractions(sessionService, emailSender);
    }

    @Test
    void staffReviewDeletionStillRequiresReason() {
        UUID moderatorId = UUID.randomUUID();
        UUID authorId = UUID.randomUUID();
        UUID reviewId = UUID.randomUUID();
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        ModerationService service = service(jdbc, mock(SessionService.class), mock(ModerationEmailSender.class));
        stubReviewTarget(jdbc, authorId);

        ResponseStatusException exception = assertThrows(
                ResponseStatusException.class,
                () -> service.deleteReview(moderatorId, "moderator", reviewId, " ", false)
        );

        assertEquals(HttpStatus.BAD_REQUEST, exception.getStatusCode());
        verify(jdbc, never()).update(contains("update public.reviews"), any(), any(), any());
    }

    @Test
    void generatedPostDeletionIsRejected() {
        UUID moderatorId = UUID.randomUUID();
        UUID authorId = UUID.randomUUID();
        UUID postId = UUID.randomUUID();
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        ModerationService service = service(jdbc, mock(SessionService.class), mock(ModerationEmailSender.class));
        stubPostTarget(jdbc, authorId, true);

        ResponseStatusException exception = assertThrows(
                ResponseStatusException.class,
                () -> service.deletePost(moderatorId, "moderator", postId, "Cleanup", false)
        );

        assertEquals(HttpStatus.BAD_REQUEST, exception.getStatusCode());
        verify(jdbc, never()).update(contains("update public.posts"), any(), any(), any());
    }

    private ModerationService service(
            JdbcTemplate jdbc,
            SessionService sessionService,
            ModerationEmailSender emailSender
    ) {
        return new ModerationService(
                jdbc,
                sessionService,
                emailSender,
                new ModerationProperties(7, 30, "support@quacktrack.tv")
        );
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private void stubPostTarget(JdbcTemplate jdbc, UUID userId) {
        stubPostTarget(jdbc, userId, false);
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private void stubPostTarget(JdbcTemplate jdbc, UUID userId, boolean generated) {
        when(jdbc.queryForObject(anyString(), any(RowMapper.class), any(Object[].class))).thenAnswer(invocation -> {
            RowMapper mapper = invocation.getArgument(1);
            ResultSet resultSet = mock(ResultSet.class);
            when(resultSet.getObject("id")).thenReturn(userId);
            when(resultSet.getString("email")).thenReturn("duck@example.com");
            when(resultSet.getString("username")).thenReturn("Duck Fan");
            when(resultSet.getBoolean("generated")).thenReturn(generated);
            return mapper.mapRow(resultSet, 0);
        });
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private void stubReviewTarget(JdbcTemplate jdbc, UUID userId) {
        when(jdbc.queryForObject(anyString(), any(RowMapper.class), any(Object[].class))).thenAnswer(invocation -> {
            RowMapper mapper = invocation.getArgument(1);
            ResultSet resultSet = mock(ResultSet.class);
            when(resultSet.getObject("id")).thenReturn(userId);
            when(resultSet.getString("email")).thenReturn("duck@example.com");
            when(resultSet.getString("username")).thenReturn("Duck Fan");
            return mapper.mapRow(resultSet, 0);
        });
    }
}
