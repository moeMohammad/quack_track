package com.quacktrack.service;

import com.quacktrack.dto.request.AnnouncementRequest;
import com.quacktrack.dto.response.AnnouncementResponse;
import java.sql.Array;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.util.Arrays;
import java.util.List;
import java.util.Locale;
import java.util.UUID;
import org.springframework.dao.EmptyResultDataAccessException;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
public class AnnouncementService {

    private static final List<String> ALLOWED_PLACEMENTS = List.of("home", "social");
    private static final List<String> ALLOWED_STATUSES = List.of("draft", "scheduled", "published", "unpublished");

    private final JdbcTemplate jdbc;

    public AnnouncementService(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    public List<AnnouncementResponse> active(String placement) {
        String normalizedPlacement = normalizePlacement(placement);
        return jdbc.query("""
                select id, title, body, placements, status::text as status,
                  starts_at, expires_at, published_at, unpublished_at, created_at, updated_at
                from public.announcements
                where status = 'published'::public.announcement_status
                  and ? = any(placements)
                  and (starts_at is null or starts_at <= now())
                  and (expires_at is null or expires_at > now())
                  and unpublished_at is null
                order by published_at desc nulls last, starts_at desc nulls last, created_at desc
                """,
                (rs, rowNum) -> mapAnnouncement(rs),
                normalizedPlacement
        );
    }

    public List<AnnouncementResponse> listAll() {
        return jdbc.query("""
                select id, title, body, placements, status::text as status,
                  starts_at, expires_at, published_at, unpublished_at, created_at, updated_at
                from public.announcements
                order by updated_at desc, created_at desc
                """,
                (rs, rowNum) -> mapAnnouncement(rs)
        );
    }

    @Transactional
    public AnnouncementResponse create(UUID actorId, AnnouncementRequest request) {
        AnnouncementInput input = normalizeInput(request, true);
        return jdbc.queryForObject("""
                insert into public.announcements (
                  title, body, placements, status, starts_at, expires_at, created_by, updated_by
                )
                values (?, ?, ?::text[], ?::public.announcement_status, ?, ?, ?, ?)
                returning id, title, body, placements, status::text as status,
                  starts_at, expires_at, published_at, unpublished_at, created_at, updated_at
                """,
                (rs, rowNum) -> mapAnnouncement(rs),
                input.title(),
                input.body(),
                placementLiteral(input.placements()),
                input.status(),
                input.startsAt(),
                input.expiresAt(),
                actorId,
                actorId
        );
    }

    @Transactional
    public AnnouncementResponse update(UUID actorId, UUID announcementId, AnnouncementRequest request) {
        AnnouncementInput input = normalizeInput(request, false);
        try {
            return jdbc.queryForObject("""
                    update public.announcements
                    set title = coalesce(?, title),
                        body = coalesce(?, body),
                        placements = coalesce(?::text[], placements),
                        status = coalesce(?::public.announcement_status, status),
                        starts_at = ?,
                        expires_at = ?,
                        updated_by = ?,
                        updated_at = now()
                    where id = ?
                    returning id, title, body, placements, status::text as status,
                      starts_at, expires_at, published_at, unpublished_at, created_at, updated_at
                    """,
                    (rs, rowNum) -> mapAnnouncement(rs),
                    input.title(),
                    input.body(),
                    input.placements() == null ? null : placementLiteral(input.placements()),
                    input.status(),
                    input.startsAt(),
                    input.expiresAt(),
                    actorId,
                    announcementId
            );
        } catch (EmptyResultDataAccessException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Announcement not found");
        }
    }

    @Transactional
    public AnnouncementResponse publish(UUID actorId, UUID announcementId) {
        return updateStatus(actorId, announcementId, "published");
    }

    @Transactional
    public AnnouncementResponse unpublish(UUID actorId, UUID announcementId) {
        return updateStatus(actorId, announcementId, "unpublished");
    }

    private AnnouncementResponse updateStatus(UUID actorId, UUID announcementId, String status) {
        try {
            boolean publishing = "published".equals(status);
            return jdbc.queryForObject("""
                    update public.announcements
                    set status = ?::public.announcement_status,
                        published_at = case when ? then coalesce(published_at, now()) else published_at end,
                        unpublished_at = case when ? then null else now() end,
                        updated_by = ?,
                        updated_at = now()
                    where id = ?
                    returning id, title, body, placements, status::text as status,
                      starts_at, expires_at, published_at, unpublished_at, created_at, updated_at
                    """,
                    (rs, rowNum) -> mapAnnouncement(rs),
                    status,
                    publishing,
                    publishing,
                    actorId,
                    announcementId
            );
        } catch (EmptyResultDataAccessException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Announcement not found");
        }
    }

    private AnnouncementInput normalizeInput(AnnouncementRequest request, boolean create) {
        if (request == null) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Request body is required");
        }
        String title = normalizeText(request.title(), create, 120, "Title");
        String body = normalizeText(request.body(), create, 3000, "Body");
        List<String> placements = request.placements() == null
                ? (create ? List.of("home", "social") : null)
                : normalizePlacements(request.placements());
        String status = request.status() == null || request.status().isBlank()
                ? (create ? "draft" : null)
                : normalizeStatus(request.status());
        if (request.expiresAt() != null && request.startsAt() != null && !request.expiresAt().isAfter(request.startsAt())) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Expiration must be after start time");
        }
        return new AnnouncementInput(title, body, placements, status, request.startsAt(), request.expiresAt());
    }

    private String normalizeText(String raw, boolean required, int max, String label) {
        if (raw == null) {
            if (required) {
                throw new ResponseStatusException(HttpStatus.BAD_REQUEST, label + " is required");
            }
            return null;
        }
        String value = raw.strip();
        if (value.isEmpty()) {
            if (required) {
                throw new ResponseStatusException(HttpStatus.BAD_REQUEST, label + " is required");
            }
            return null;
        }
        if (value.length() > max) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, label + " is too long");
        }
        return value;
    }

    private List<String> normalizePlacements(List<String> rawPlacements) {
        List<String> placements = rawPlacements.stream()
                .map(this::normalizePlacement)
                .distinct()
                .toList();
        if (placements.isEmpty()) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "At least one placement is required");
        }
        return placements;
    }

    private String normalizePlacement(String placement) {
        String value = placement == null ? "" : placement.strip().toLowerCase(Locale.ROOT);
        if (!ALLOWED_PLACEMENTS.contains(value)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported announcement placement");
        }
        return value;
    }

    private String normalizeStatus(String rawStatus) {
        String status = rawStatus.strip().toLowerCase(Locale.ROOT);
        if (!ALLOWED_STATUSES.contains(status)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported announcement status");
        }
        return status;
    }

    private String placementLiteral(List<String> placements) {
        return "{" + String.join(",", placements) + "}";
    }

    private AnnouncementResponse mapAnnouncement(ResultSet rs) throws SQLException {
        return new AnnouncementResponse(
                (UUID) rs.getObject("id"),
                rs.getString("title"),
                rs.getString("body"),
                stringArray(rs.getArray("placements")),
                rs.getString("status"),
                offset(rs.getTimestamp("starts_at")),
                offset(rs.getTimestamp("expires_at")),
                offset(rs.getTimestamp("published_at")),
                offset(rs.getTimestamp("unpublished_at")),
                offset(rs.getTimestamp("created_at")),
                offset(rs.getTimestamp("updated_at"))
        );
    }

    private List<String> stringArray(Array array) throws SQLException {
        if (array == null) {
            return List.of();
        }
        Object value = array.getArray();
        if (value instanceof String[] strings) {
            return List.of(strings);
        }
        if (value instanceof Object[] objects) {
            return Arrays.stream(objects).map(String::valueOf).toList();
        }
        return List.of();
    }

    private OffsetDateTime offset(Timestamp timestamp) {
        return timestamp == null ? null : timestamp.toInstant().atOffset(ZoneOffset.UTC);
    }

    private record AnnouncementInput(
            String title,
            String body,
            List<String> placements,
            String status,
            OffsetDateTime startsAt,
            OffsetDateTime expiresAt
    ) {
    }
}
