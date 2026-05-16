package com.quacktrack.service;

import com.quacktrack.dto.response.ActorSummaryResponse;
import com.quacktrack.dto.response.FeedItemResponse;
import com.quacktrack.dto.response.FeedMediaSummaryResponse;
import com.quacktrack.dto.response.PagedResponse;
import java.sql.Timestamp;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.EnumSet;
import java.util.List;
import java.util.Locale;
import java.util.Set;
import java.util.UUID;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;

@Service
public class FeedService {

    private enum FeedType {
        status,
        review,
        post
    }

    private static final EnumSet<FeedType> ALL_FEED_TYPES = EnumSet.allOf(FeedType.class);

    private final JdbcTemplate jdbc;

    public FeedService(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    public PagedResponse<FeedItemResponse> feed(UUID viewerId, String scope, int page, int size) {
        return feed(viewerId, scope, page, size, null);
    }

    public PagedResponse<FeedItemResponse> feed(UUID viewerId, String scope, int page, int size, String rawTypes) {
        boolean following = "following".equalsIgnoreCase(scope);
        int safePage = Math.max(0, page);
        int safeSize = size <= 0 ? 20 : Math.min(size, 100);
        int offset = safePage * safeSize;
        Set<FeedType> feedTypes = parseFeedTypes(rawTypes);

        if (following && viewerId == null) {
            return new PagedResponse<>(List.of(), safePage, 0, 0L, 0, true);
        }

        List<Object> args = new ArrayList<>();
        StringBuilder sql = new StringBuilder("""
                select
                  f.feed_item_id, f.feed_item_type, f.actor_id,
                  u.username as actor_username, u.avatar_url as actor_avatar, u.role::text as actor_role,
                  m.media_type as m_type, m.tmdb_id as m_tmdb, m.title as m_title, m.poster_path as m_poster,
                  m.media_variant::text as m_variant,
                  f.post_id, f.body,
                  coalesce(f.activity_type, generated_post_activity.activity_type) as activity_type,
                  ae.review_id as review_id,
                  case
                    when f.activity_type::text = 'review_published'
                      and f.metadata ->> 'scope' in ('season', 'episode')
                    then nullif(f.metadata ->> 'seasonNumber', '')::integer
                    else f.season_number
                  end as season_number,
                  case
                    when f.activity_type::text = 'review_published'
                      and f.metadata ->> 'scope' = 'episode'
                    then nullif(f.metadata ->> 'episodeNumber', '')::integer
                    else f.episode_number
                  end as episode_number,
                  f.created_at,
                  (select count(*) from public.reactions r where r.post_id = f.post_id and r.reaction_type = 'like') as like_count,
                  (
                    select count(*)
                    from public.comments c
                    join public.users ca on ca.id = c.author_id
                    where c.post_id = f.post_id
                      and c.deleted_at is null
                      and ca.is_active = true
                  ) as comment_count,
                """);
        if (viewerId == null) {
            sql.append(" false as liked_by_viewer\n");
        } else {
            sql.append("""
                    exists (
                      select 1
                      from public.reactions vr
                      where vr.post_id = f.post_id
                        and vr.user_id = ?
                        and vr.reaction_type = 'like'
                    ) as liked_by_viewer
                    """);
            args.add(viewerId);
        }
        sql.append("""
                from public.feed_items_v f
                join public.users u on u.id = f.actor_id
                left join public.media m on m.id = f.media_id
                left join public.activity_events ae on ae.id = f.activity_event_id
                left join lateral (
                  select pae.activity_type
                  from public.activity_events pae
                  where pae.post_id = f.post_id
                    and f.feed_item_type = 'post'
                    and pae.activity_type <> 'post_created'::public.activity_type
                  order by pae.created_at desc
                  limit 1
                ) generated_post_activity on true
                left join public.reviews rv on rv.id = ae.review_id
                where (f.feed_item_type = 'post' or f.post_id is null)
                  and u.is_active = true
                  and (
                    f.activity_type::text is distinct from 'review_published'
                    or (rv.id is not null and rv.deleted_at is null)
                  )
                """);
        if (following) {
            sql.append(" and (f.actor_id = ? or f.actor_id in (select followee_id from public.follows where follower_id = ?))");
            args.add(viewerId);
            args.add(viewerId);
        }
        appendTypeFilter(sql, feedTypes);
        sql.append(" order by f.created_at desc limit ? offset ?");
        args.add(safeSize);
        args.add(offset);

        List<FeedItemResponse> items = jdbc.query(sql.toString(), (rs, idx) -> mapRow(rs), args.toArray());

        // We don't compute total here to avoid an extra query. UI paginates until empty.
        boolean last = items.size() < safeSize;
        return new PagedResponse<>(items, safePage, items.size(), (long) items.size(), last ? safePage + 1 : safePage + 2, last);
    }

    private Set<FeedType> parseFeedTypes(String rawTypes) {
        if (rawTypes == null) {
            return EnumSet.copyOf(ALL_FEED_TYPES);
        }
        if (rawTypes.isBlank()) {
            return EnumSet.noneOf(FeedType.class);
        }
        EnumSet<FeedType> parsed = EnumSet.noneOf(FeedType.class);
        Arrays.stream(rawTypes.split(","))
                .map(String::strip)
                .filter(token -> !token.isEmpty())
                .map(token -> token.toLowerCase(Locale.ROOT))
                .forEach(token -> {
                    if ("all".equals(token)) {
                        parsed.addAll(ALL_FEED_TYPES);
                        return;
                    }
                    try {
                        parsed.add(FeedType.valueOf(token));
                    } catch (IllegalArgumentException ignored) {
                        // Ignore unknown values so malformed URLs cannot alter SQL shape.
                    }
                });
        return parsed;
    }

    private void appendTypeFilter(StringBuilder sql, Set<FeedType> feedTypes) {
        if (feedTypes.containsAll(ALL_FEED_TYPES)) {
            return;
        }
        if (feedTypes.isEmpty()) {
            sql.append(" and false");
            return;
        }

        List<String> predicates = new ArrayList<>();
        if (feedTypes.contains(FeedType.post)) {
            predicates.add("(f.feed_item_type = 'post' and generated_post_activity.activity_type is null)");
        }
        if (feedTypes.contains(FeedType.review)) {
            predicates.add("(coalesce(f.activity_type, generated_post_activity.activity_type)::text = 'review_published')");
        }
        if (feedTypes.contains(FeedType.status)) {
            predicates.add("""
                    (
                      coalesce(f.activity_type, generated_post_activity.activity_type)::text is distinct from 'review_published'
                      and not (f.feed_item_type = 'post' and generated_post_activity.activity_type is null)
                    )
                    """);
        }

        sql.append(" and (").append(String.join(" or ", predicates)).append(")");
    }

    private FeedItemResponse mapRow(java.sql.ResultSet rs) throws java.sql.SQLException {
        UUID feedId = (UUID) rs.getObject("feed_item_id");
        String type = rs.getString("feed_item_type");
        UUID actorId = (UUID) rs.getObject("actor_id");
        ActorSummaryResponse actor = new ActorSummaryResponse(
                actorId,
                rs.getString("actor_username"),
                rs.getString("actor_avatar"),
                rs.getString("actor_role")
        );
        FeedMediaSummaryResponse media = null;
        String mediaType = rs.getString("m_type");
        if (mediaType != null) {
            media = new FeedMediaSummaryResponse(
                    mediaType,
                    rs.getLong("m_tmdb"),
                    rs.getString("m_title"),
                    rs.getString("m_poster"),
                    mediaVariant(rs),
                    parentTitle(rs)
            );
        }
        String body = rs.getString("body");
        String activityType = rs.getString("activity_type");
        Integer seasonNumber = (Integer) rs.getObject("season_number");
        Integer episodeNumber = (Integer) rs.getObject("episode_number");
        Timestamp createdAt = rs.getTimestamp("created_at");
        OffsetDateTime createdOffset = createdAt == null
                ? null
                : createdAt.toInstant().atOffset(ZoneOffset.UTC);
        long likeCount = rs.getLong("like_count");
        long commentCount = rs.getLong("comment_count");
        boolean likedByViewer = rs.getBoolean("liked_by_viewer");

        return new FeedItemResponse(
                feedId,
                type,
                actor,
                media,
                body,
                activityType,
                (UUID) rs.getObject("review_id"),
                seasonNumber,
                episodeNumber,
                createdOffset,
                likeCount,
                commentCount,
                likedByViewer
        );
    }

    private String mediaVariant(java.sql.ResultSet rs) throws java.sql.SQLException {
        String raw = rs.getString("m_variant");
        return raw == null || raw.isBlank() ? "main" : raw;
    }

    private String parentTitle(java.sql.ResultSet rs) throws java.sql.SQLException {
        if (!"specials".equals(mediaVariant(rs))) {
            return null;
        }
        String title = rs.getString("m_title");
        if (title == null) {
            return null;
        }
        String suffix = ": Specials";
        return title.endsWith(suffix) ? title.substring(0, title.length() - suffix.length()) : null;
    }
}
