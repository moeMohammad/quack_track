package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.quacktrack.dto.response.FeedItemResponse;
import java.util.List;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;

class FeedServiceTest {

    @Test
    void globalFeedAllowsReviewActivityEventsByDefault() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        stubFeedQuery(jdbc);
        FeedService service = new FeedService(jdbc);

        service.feed(null, "global", 0, 20);

        String sql = capturedSql(jdbc);
        assertFalse(sql.contains("<> 'review_published'"));
    }

    @Test
    void followingFeedAllowsReviewActivityEvents() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        stubFeedQuery(jdbc);
        FeedService service = new FeedService(jdbc);

        service.feed(UUID.randomUUID(), "following", 0, 20);

        String sql = capturedSql(jdbc);
        assertFalse(sql.contains("<> 'review_published'"));
    }

    @Test
    void feedSelectsReviewIdsForReviewActivityLinks() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        stubFeedQuery(jdbc);
        FeedService service = new FeedService(jdbc);

        service.feed(UUID.randomUUID(), "following", 0, 20);

        String sql = capturedSql(jdbc);
        assertTrue(sql.contains("ae.review_id as review_id"));
        assertTrue(sql.contains("left join public.activity_events ae on ae.id = f.activity_event_id"));
    }

    @Test
    void feedSelectsActorRoleForUserRoleTags() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        stubFeedQuery(jdbc);
        FeedService service = new FeedService(jdbc);

        service.feed(null, "global", 0, 20);

        String sql = capturedSql(jdbc);
        assertTrue(sql.contains("u.role::text as actor_role"));
    }

    @Test
    void feedMarksGeneratedPostActivityTypes() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        stubFeedQuery(jdbc);
        FeedService service = new FeedService(jdbc);

        service.feed(null, "global", 0, 20);

        String sql = capturedSql(jdbc);
        assertTrue(sql.contains("generated_post_activity.activity_type"));
        assertTrue(sql.contains("pae.post_id = f.post_id"));
    }

    @Test
    void anonymousFeedSeparatesLikedByViewerColumnFromFromClause() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        stubFeedQuery(jdbc);
        FeedService service = new FeedService(jdbc);

        service.feed(null, "global", 0, 20);

        String sql = capturedSql(jdbc);
        assertTrue(sql.contains("false as liked_by_viewer\n"));
        assertFalse(sql.contains("liked_by_viewerfrom"));
    }

    @Test
    void feedExcludesInactiveActors() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        stubFeedQuery(jdbc);
        FeedService service = new FeedService(jdbc);

        service.feed(null, "global", 0, 20);

        String sql = capturedSql(jdbc);
        assertTrue(sql.contains("u.is_active = true"));
    }

    @Test
    void feedCommentCountsExcludeInactiveAuthors() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        stubFeedQuery(jdbc);
        FeedService service = new FeedService(jdbc);

        service.feed(null, "global", 0, 20);

        String sql = capturedSql(jdbc);
        assertTrue(sql.contains("join public.users ca on ca.id = c.author_id"));
        assertTrue(sql.contains("ca.is_active = true"));
    }

    @Test
    void feedFiltersToSelectedCategories() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        stubFeedQuery(jdbc);
        FeedService service = new FeedService(jdbc);

        service.feed(UUID.randomUUID(), "following", 0, 20, "review,post");

        String sql = capturedSql(jdbc);
        assertTrue(sql.contains("generated_post_activity.activity_type is null"));
        assertTrue(sql.contains("coalesce(f.activity_type, generated_post_activity.activity_type)::text = 'review_published'"));
        assertFalse(sql.contains("and not (f.feed_item_type = 'post'"));
    }

    @Test
    void feedFiltersStatusesAsNonReviewGeneratedActivity() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        stubFeedQuery(jdbc);
        FeedService service = new FeedService(jdbc);

        service.feed(UUID.randomUUID(), "following", 0, 20, "status");

        String sql = capturedSql(jdbc);
        assertTrue(sql.contains("coalesce(f.activity_type, generated_post_activity.activity_type)::text is distinct from 'review_published'"));
        assertTrue(sql.contains("not (f.feed_item_type = 'post'"));
        assertFalse(sql.contains("coalesce(f.activity_type, generated_post_activity.activity_type)::text = 'review_published'"));
    }

    @Test
    void feedTreatsBlankTypesAsEmptySelection() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        stubFeedQuery(jdbc);
        FeedService service = new FeedService(jdbc);

        service.feed(UUID.randomUUID(), "following", 0, 20, "");

        String sql = capturedSql(jdbc);
        assertTrue(sql.contains("and false"));
    }

    @Test
    void feedIgnoresInvalidTypesWithoutAddingSqlArguments() {
        JdbcTemplate jdbc = mock(JdbcTemplate.class);
        stubFeedQuery(jdbc);
        FeedService service = new FeedService(jdbc);

        service.feed(UUID.randomUUID(), "following", 0, 20, "review,banana");

        String sql = capturedSql(jdbc);
        Object[] args = capturedArgs(jdbc);
        assertTrue(sql.contains("coalesce(f.activity_type, generated_post_activity.activity_type)::text = 'review_published'"));
        assertFalse(sql.contains("banana"));
        assertEquals(5, args.length);
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private void stubFeedQuery(JdbcTemplate jdbc) {
        when(jdbc.query(anyString(), any(RowMapper.class), any(Object[].class))).thenReturn(List.<FeedItemResponse>of());
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private String capturedSql(JdbcTemplate jdbc) {
        ArgumentCaptor<String> sqlCaptor = ArgumentCaptor.forClass(String.class);
        verify(jdbc).query(sqlCaptor.capture(), any(RowMapper.class), any(Object[].class));
        return sqlCaptor.getValue();
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private Object[] capturedArgs(JdbcTemplate jdbc) {
        ArgumentCaptor<Object[]> argsCaptor = ArgumentCaptor.forClass(Object[].class);
        verify(jdbc).query(anyString(), any(RowMapper.class), argsCaptor.capture());
        return argsCaptor.getValue();
    }
}
