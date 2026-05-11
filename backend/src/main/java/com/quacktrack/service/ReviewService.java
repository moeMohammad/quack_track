package com.quacktrack.service;

import com.quacktrack.dto.response.ActorSummaryResponse;
import com.quacktrack.dto.response.FeedMediaSummaryResponse;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.dto.response.ReviewResponse;
import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.entity.enums.MediaVariant;
import com.quacktrack.repository.MediaRepository;
import com.quacktrack.repository.UserRepository;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.LocalDate;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.time.format.DateTimeParseException;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.dao.EmptyResultDataAccessException;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
public class ReviewService {

    private static final int MAX_REVIEW_LENGTH = 5000;

    private final JdbcTemplate jdbc;
    private final MediaCatalogService mediaCatalogService;
    private final MediaRepository mediaRepository;
    private final UserRepository userRepository;
    private final CatalogService catalogService;

    public ReviewService(
            JdbcTemplate jdbc,
            MediaCatalogService mediaCatalogService,
            MediaRepository mediaRepository,
            UserRepository userRepository,
            CatalogService catalogService
    ) {
        this.jdbc = jdbc;
        this.mediaCatalogService = mediaCatalogService;
        this.mediaRepository = mediaRepository;
        this.userRepository = userRepository;
        this.catalogService = catalogService;
    }

    public PagedResponse<ReviewResponse> listReviews(
            UUID viewerId,
            String mediaType,
            long tmdbId,
            String target,
            Integer seasonNumber,
            Integer episodeNumber,
            String sort,
            int page,
            int size
    ) {
        return listReviews(viewerId, mediaType, tmdbId, target, seasonNumber, episodeNumber, sort, page, size, MediaVariant.main.name());
    }

    public PagedResponse<ReviewResponse> listReviews(
            UUID viewerId,
            String mediaType,
            long tmdbId,
            String target,
            Integer seasonNumber,
            Integer episodeNumber,
            String sort,
            int page,
            int size,
            String rawVariant
    ) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaVariant variant = parseMediaVariant(rawVariant);
        seasonNumber = normalizeSeasonForVariant(variant, seasonNumber);
        ReviewTarget reviewTarget = parseTarget(kind, target, seasonNumber, episodeNumber);
        Optional<MediaEntity> media = findMedia(kind, tmdbId, variant);
        if (media.isEmpty()) {
            return emptyPage(page, size);
        }
        List<ReviewResponse> reviews = listForTarget(viewerId, media.get().getId(), reviewTarget);
        sortReviews(reviews, sort);
        return page(reviews, page, size);
    }

    public PagedResponse<ReviewResponse> listUserReviews(UUID viewerId, String username, int page, int size) {
        UserEntity user = userRepository.findByUsernameIgnoreCase(username)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found"));
        if (!user.isActive()) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found");
        }
        UUID userId = user.getId();
        List<ReviewResponse> reviews = jdbc.query("""
                select
                  r.id, r.target_type, r.season_number, r.episode_number, r.sentiment, r.body,
                  r.created_at, r.updated_at,
                  coalesce(r.visibility::text, 'public') as visibility,
                  u.id as author_id, u.username as author_username, u.avatar_url as author_avatar, u.role::text as author_role,
                  m.media_type as media_type, m.tmdb_id, m.title, m.poster_path, m.media_variant::text as media_variant,
                  count(ur.id) filter (where ur.reaction_type::text = 'upvote') as upvote_count,
                  count(ur.id) filter (where ur.reaction_type::text = 'downvote') as downvote_count,
                  (
                    select vr.reaction_type::text
                    from public.reactions vr
                    where vr.review_id = r.id
                      and vr.user_id = ?
                      and vr.reaction_type::text in ('upvote', 'downvote')
                    limit 1
                  ) as viewer_vote
                from public.reviews r
                join public.users u on u.id = r.user_id
                join public.media m on m.id = r.media_id
                left join public.reactions ur on ur.review_id = r.id
                  and ur.reaction_type::text in ('upvote', 'downvote')
                where r.user_id = ?
                  and r.deleted_at is null
                  and u.is_active = true
                group by r.id, u.id, m.id
                order by r.updated_at desc, r.created_at desc
                """,
                (rs, rowNum) -> mapReview(rs, viewerId),
                viewerId,
                userId
        );
        return page(reviews, page, size);
    }

    @Transactional
    public ReviewResponse upsertReview(
            UUID viewerId,
            String mediaType,
            long tmdbId,
            String target,
            Integer seasonNumber,
            Integer episodeNumber,
            String rawBody,
            String rawSentiment
    ) {
        return upsertReview(viewerId, mediaType, tmdbId, target, seasonNumber, episodeNumber, rawBody, rawSentiment, MediaVariant.main.name());
    }

    @Transactional
    public ReviewResponse upsertReview(
            UUID viewerId,
            String mediaType,
            long tmdbId,
            String target,
            Integer seasonNumber,
            Integer episodeNumber,
            String rawBody,
            String rawSentiment,
            String rawVariant
    ) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaVariant variant = parseMediaVariant(rawVariant);
        seasonNumber = normalizeSeasonForVariant(variant, seasonNumber);
        ReviewTarget reviewTarget = parseTarget(kind, target, seasonNumber, episodeNumber);
        validateTargetExists(mediaType, (int) tmdbId, reviewTarget, variant);
        requireReviewTargetReleased(kind, (int) tmdbId, reviewTarget, variant);
        String body = normalizeBody(rawBody);
        String sentiment = normalizeSentiment(rawSentiment);
        MediaEntity media = resolveOrCreate(kind, tmdbId, variant);

        Optional<UUID> existing = findExistingReview(viewerId, media.getId(), reviewTarget);
        UUID reviewId;
        boolean created = existing.isEmpty();
        if (created) {
            reviewId = jdbc.queryForObject("""
                    insert into public.reviews (
                      user_id, media_id, target_type, season_number, episode_number, sentiment, body
                    )
                    values (?, ?, ?, ?, ?, ?, ?)
                    returning id
                    """,
                    UUID.class,
                    viewerId,
                    media.getId(),
                    reviewTarget.targetType(),
                    reviewTarget.seasonNumber(),
                    reviewTarget.episodeNumber(),
                    sentiment,
                    body
            );
            createReviewActivity(viewerId, media.getId(), reviewId, reviewTarget);
        } else {
            reviewId = existing.get();
            jdbc.update("""
                    update public.reviews
                    set body = ?, sentiment = ?, updated_at = now()
                    where id = ? and user_id = ?
                      and deleted_at is null
                    """,
                    body,
                    sentiment,
                    reviewId,
                    viewerId
            );
        }
        return getReview(viewerId, reviewId);
    }

    @Transactional
    public void deleteReview(UUID viewerId, UUID reviewId) {
        int deleted = jdbc.update("""
                delete from public.reviews
                where id = ? and user_id = ?
                """, reviewId, viewerId);
        if (deleted == 0) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Review not found");
        }
    }

    @Transactional
    public ReviewResponse voteReview(UUID viewerId, UUID reviewId, String rawVote) {
        String vote = normalizeVote(rawVote);
        ReviewOwner owner = requireReviewOwner(reviewId);
        if (owner.userId().equals(viewerId)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "You cannot vote on your own review");
        }
        jdbc.update("""
                delete from public.reactions
                where user_id = ?
                  and review_id = ?
                  and reaction_type::text in ('upvote', 'downvote')
                """, viewerId, reviewId);
        jdbc.update("""
                insert into public.reactions (user_id, target_type, review_id, reaction_type)
                values (?, 'review'::public.content_target_type, ?, ?::public.reaction_type)
                """, viewerId, reviewId, vote);
        return getReview(viewerId, reviewId);
    }

    @Transactional
    public void clearVote(UUID viewerId, UUID reviewId) {
        requireReviewOwner(reviewId);
        jdbc.update("""
                delete from public.reactions
                where user_id = ?
                  and review_id = ?
                  and reaction_type::text in ('upvote', 'downvote')
                """, viewerId, reviewId);
    }

    public ReviewResponse getReview(UUID viewerId, UUID reviewId) {
        try {
            return jdbc.queryForObject("""
                    select
                      r.id, r.target_type, r.season_number, r.episode_number, r.sentiment, r.body,
                      r.created_at, r.updated_at,
                      coalesce(r.visibility::text, 'public') as visibility,
                      u.id as author_id, u.username as author_username, u.avatar_url as author_avatar, u.role::text as author_role,
                      m.media_type as media_type, m.tmdb_id, m.title, m.poster_path, m.media_variant::text as media_variant,
                      count(ur.id) filter (where ur.reaction_type::text = 'upvote') as upvote_count,
                      count(ur.id) filter (where ur.reaction_type::text = 'downvote') as downvote_count,
                      (
                        select vr.reaction_type::text
                        from public.reactions vr
                        where vr.review_id = r.id
                          and vr.user_id = ?
                          and vr.reaction_type::text in ('upvote', 'downvote')
                        limit 1
                      ) as viewer_vote
                    from public.reviews r
                    join public.users u on u.id = r.user_id
                    join public.media m on m.id = r.media_id
                    left join public.reactions ur on ur.review_id = r.id
                      and ur.reaction_type::text in ('upvote', 'downvote')
                    where r.id = ?
                      and r.deleted_at is null
                      and u.is_active = true
                    group by r.id, u.id, m.id
                    """,
                    (rs, rowNum) -> mapReview(rs, viewerId),
                    viewerId,
                    reviewId
            );
        } catch (EmptyResultDataAccessException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Review not found");
        }
    }

    static double wilsonLowerBound(long upvotes, long downvotes) {
        long total = upvotes + downvotes;
        if (total == 0) {
            return 0.0;
        }
        double z = 1.96;
        double phat = upvotes / (double) total;
        double numerator = phat + z * z / (2 * total)
                - z * Math.sqrt((phat * (1 - phat) + z * z / (4 * total)) / total);
        double denominator = 1 + z * z / total;
        return numerator / denominator;
    }

    private List<ReviewResponse> listForTarget(UUID viewerId, UUID mediaId, ReviewTarget target) {
        return jdbc.query("""
                select
                  r.id, r.target_type, r.season_number, r.episode_number, r.sentiment, r.body,
                  r.created_at, r.updated_at,
                  coalesce(r.visibility::text, 'public') as visibility,
                  u.id as author_id, u.username as author_username, u.avatar_url as author_avatar, u.role::text as author_role,
                  m.media_type as media_type, m.tmdb_id, m.title, m.poster_path, m.media_variant::text as media_variant,
                  count(ur.id) filter (where ur.reaction_type::text = 'upvote') as upvote_count,
                  count(ur.id) filter (where ur.reaction_type::text = 'downvote') as downvote_count,
                  (
                    select vr.reaction_type::text
                    from public.reactions vr
                    where vr.review_id = r.id
                      and vr.user_id = ?
                      and vr.reaction_type::text in ('upvote', 'downvote')
                    limit 1
                  ) as viewer_vote
                from public.reviews r
                join public.users u on u.id = r.user_id
                join public.media m on m.id = r.media_id
                left join public.reactions ur on ur.review_id = r.id
                  and ur.reaction_type::text in ('upvote', 'downvote')
                where r.media_id = ?
                  and r.target_type = ?
                  and coalesce(r.season_number, 0) = ?
                  and coalesce(r.episode_number, 0) = ?
                  and r.deleted_at is null
                  and u.is_active = true
                group by r.id, u.id, m.id
                """,
                (rs, rowNum) -> mapReview(rs, viewerId),
                viewerId,
                mediaId,
                target.targetType(),
                target.seasonNumber() == null ? 0 : target.seasonNumber(),
                target.episodeNumber() == null ? 0 : target.episodeNumber()
        );
    }

    private ReviewResponse mapReview(ResultSet rs, UUID viewerId) throws SQLException {
        long upvotes = rs.getLong("upvote_count");
        long downvotes = rs.getLong("downvote_count");
        UUID authorId = (UUID) rs.getObject("author_id");
        return new ReviewResponse(
                (UUID) rs.getObject("id"),
                new ActorSummaryResponse(
                        authorId,
                        rs.getString("author_username"),
                        rs.getString("author_avatar"),
                        rs.getString("author_role")
                ),
                new FeedMediaSummaryResponse(
                        rs.getString("media_type"),
                        rs.getLong("tmdb_id"),
                        rs.getString("title"),
                        rs.getString("poster_path"),
                        mediaVariant(rs),
                        parentTitle(rs)
                ),
                rs.getString("target_type"),
                (Integer) rs.getObject("season_number"),
                (Integer) rs.getObject("episode_number"),
                rs.getString("sentiment"),
                rs.getString("body"),
                offset(rs.getTimestamp("created_at")),
                offset(rs.getTimestamp("updated_at")),
                upvotes,
                downvotes,
                wilsonLowerBound(upvotes, downvotes),
                rs.getString("viewer_vote"),
                viewerId != null && viewerId.equals(authorId),
                rs.getString("visibility")
        );
    }

    private Optional<UUID> findExistingReview(UUID userId, UUID mediaId, ReviewTarget target) {
        List<UUID> ids = jdbc.query("""
                select id
                from public.reviews
                where user_id = ?
                  and media_id = ?
                  and target_type = ?
                  and coalesce(season_number, 0) = ?
                  and coalesce(episode_number, 0) = ?
                  and deleted_at is null
                limit 1
                """,
                (rs, rowNum) -> (UUID) rs.getObject("id"),
                userId,
                mediaId,
                target.targetType(),
                target.seasonNumber() == null ? 0 : target.seasonNumber(),
                target.episodeNumber() == null ? 0 : target.episodeNumber()
        );
        return ids.stream().findFirst();
    }

    private void createReviewActivity(UUID userId, UUID mediaId, UUID reviewId, ReviewTarget target) {
        String metadata = switch (target.targetType()) {
            case "season" -> "{\"scope\":\"season\",\"seasonNumber\":" + target.seasonNumber() + "}";
            case "episode" -> "{\"scope\":\"episode\",\"seasonNumber\":" + target.seasonNumber()
                    + ",\"episodeNumber\":" + target.episodeNumber() + "}";
            default -> "{\"scope\":\"media\"}";
        };
        jdbc.update("""
                insert into public.activity_events (
                  actor_id, activity_type, media_id, review_id, season_number, episode_number, metadata
                )
                values (?, 'review_published'::public.activity_type, ?, ?, ?, ?, ?::jsonb)
                """,
                userId,
                mediaId,
                reviewId,
                "episode".equals(target.targetType()) ? target.seasonNumber() : null,
                "episode".equals(target.targetType()) ? target.episodeNumber() : null,
                metadata
        );
    }

    private ReviewOwner requireReviewOwner(UUID reviewId) {
        try {
            return jdbc.queryForObject("""
                    select r.user_id
                    from public.reviews r
                    join public.users u on u.id = r.user_id
                    where r.id = ?
                      and r.deleted_at is null
                      and u.is_active = true
                    """,
                    (rs, rowNum) -> new ReviewOwner((UUID) rs.getObject("user_id")),
                    reviewId
            );
        } catch (EmptyResultDataAccessException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Review not found");
        }
    }

    private void validateTargetExists(String mediaType, int tmdbId, ReviewTarget target) {
        validateTargetExists(mediaType, tmdbId, target, MediaVariant.main);
    }

    private void validateTargetExists(String mediaType, int tmdbId, ReviewTarget target, MediaVariant variant) {
        if ("media".equals(target.targetType())) {
            if (variant == MediaVariant.specials) {
                catalogService.getSpecialsDetail(tmdbId);
            }
            return;
        }
        if ("season".equals(target.targetType())) {
            if (variant == MediaVariant.specials) {
                if (target.seasonNumber() != 0) {
                    throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Season not found");
                }
                catalogService.getSpecialsDetail(tmdbId);
                return;
            }
            boolean exists = catalogService.getMediaDetail(mediaType, tmdbId)
                    .seasons()
                    .stream()
                    .anyMatch(season -> season.seasonNumber() == target.seasonNumber());
            if (!exists) {
                throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Season not found");
            }
            return;
        }
        catalogService.getSeasonEpisode(mediaType, tmdbId, target.seasonNumber(), target.episodeNumber());
    }

    private void requireReviewTargetReleased(MediaKind kind, int tmdbId, ReviewTarget target, MediaVariant variant) {
        if ("media".equals(target.targetType())) {
            if (kind == MediaKind.movie) {
                requireReleasedDate(
                        catalogService.getMediaDetail(kind.name(), tmdbId).releaseDate(),
                        "This movie has not been released yet"
                );
                return;
            }
            if (variant == MediaVariant.specials) {
                requireReleasedDate(
                        catalogService.getSpecialsDetail(tmdbId).releaseDate(),
                        "These specials have not premiered yet"
                );
                return;
            }
            requireReleasedDate(
                    catalogService.getMediaDetail(kind.name(), tmdbId).releaseDate(),
                    "This show has not premiered yet"
            );
            return;
        }

        if ("season".equals(target.targetType())) {
            requireSeasonPremiered(tmdbId, target.seasonNumber(), variant);
        }
    }

    private void requireSeasonPremiered(int tmdbId, int seasonNumber, MediaVariant variant) {
        var detail = variant == MediaVariant.specials
                ? catalogService.getSpecialsDetail(tmdbId)
                : catalogService.getMediaDetail(MediaKind.tv.name(), tmdbId);
        var season = detail.seasons() == null
                ? Optional.<com.quacktrack.dto.response.MediaSeasonResponse>empty()
                : detail.seasons()
                        .stream()
                        .filter(candidate -> candidate.seasonNumber() != null && candidate.seasonNumber() == seasonNumber)
                        .findFirst();
        if (season.isPresent() && hasCatalogDate(season.get().airDate())) {
            requireReleasedDate(season.get().airDate(), "This season has not premiered yet");
            return;
        }

        boolean airedEpisodeExists = catalogService.getSeasonEpisodes(MediaKind.tv.name(), tmdbId, seasonNumber)
                .stream()
                .map(com.quacktrack.dto.response.SeasonEpisodeResponse::airDate)
                .anyMatch(this::isReleasedDate);
        if (!airedEpisodeExists) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "This season has not premiered yet");
        }
    }

    private void requireReleasedDate(String rawDate, String message) {
        if (!isReleasedDate(rawDate)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, message);
        }
    }

    private boolean isReleasedDate(String rawDate) {
        LocalDate date = parseCatalogDate(rawDate);
        return date != null && !date.isAfter(LocalDate.now());
    }

    private boolean hasCatalogDate(String rawDate) {
        return rawDate != null && !rawDate.isBlank() && parseCatalogDate(rawDate) != null;
    }

    private LocalDate parseCatalogDate(String rawDate) {
        if (rawDate == null || rawDate.isBlank()) {
            return null;
        }
        try {
            return LocalDate.parse(rawDate);
        } catch (DateTimeParseException exception) {
            return null;
        }
    }

    private MediaVariant parseMediaVariant(String raw) {
        try {
            return MediaVariant.fromString(raw);
        } catch (IllegalArgumentException exception) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported media variant");
        }
    }

    private Optional<MediaEntity> findMedia(MediaKind kind, long tmdbId, MediaVariant variant) {
        if (variant == MediaVariant.main) {
            return mediaRepository.findByMediaTypeAndTmdbId(kind, tmdbId);
        }
        return mediaRepository.findByMediaTypeAndTmdbIdAndMediaVariant(kind, tmdbId, variant);
    }

    private MediaEntity resolveOrCreate(MediaKind kind, long tmdbId, MediaVariant variant) {
        if (variant == MediaVariant.main) {
            return mediaCatalogService.resolveOrCreate(kind, tmdbId);
        }
        return mediaCatalogService.resolveOrCreate(kind, tmdbId, variant);
    }

    private Integer normalizeSeasonForVariant(MediaVariant variant, Integer seasonNumber) {
        if (variant == MediaVariant.specials && seasonNumber != null) {
            return 0;
        }
        return seasonNumber;
    }

    private String mediaVariant(ResultSet rs) throws SQLException {
        String raw = rs.getString("media_variant");
        return raw == null || raw.isBlank() ? "main" : raw;
    }

    private String parentTitle(ResultSet rs) throws SQLException {
        if (!MediaVariant.specials.name().equals(mediaVariant(rs))) {
            return null;
        }
        String title = rs.getString("title");
        if (title == null) {
            return null;
        }
        String suffix = ": Specials";
        return title.endsWith(suffix) ? title.substring(0, title.length() - suffix.length()) : null;
    }

    private ReviewTarget parseTarget(MediaKind kind, String rawTarget, Integer seasonNumber, Integer episodeNumber) {
        String target = rawTarget == null || rawTarget.isBlank() ? "media" : rawTarget.toLowerCase();
        if (!List.of("media", "season", "episode").contains(target)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported review target");
        }
        if (!"media".equals(target) && kind != MediaKind.tv) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Season and episode reviews are TV-only");
        }
        if ("media".equals(target)) {
            if (seasonNumber != null || episodeNumber != null) {
                throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Media reviews cannot include season or episode");
            }
            return new ReviewTarget("media", null, null);
        }
        if ("season".equals(target)) {
            if (seasonNumber == null || seasonNumber < 0 || episodeNumber != null) {
                throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Season reviews require a non-negative season only");
            }
            return new ReviewTarget("season", seasonNumber, null);
        }
        if (seasonNumber == null || seasonNumber < 0 || episodeNumber == null || episodeNumber <= 0) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Episode reviews require a non-negative season and positive episode");
        }
        return new ReviewTarget("episode", seasonNumber, episodeNumber);
    }

    private MediaKind parseMediaKind(String mediaType) {
        try {
            MediaKind kind = MediaKind.fromString(mediaType);
            if (kind == null) {
                throw new IllegalArgumentException("missing media type");
            }
            return kind;
        } catch (IllegalArgumentException exception) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported media type");
        }
    }

    private String normalizeBody(String rawBody) {
        String body = rawBody == null ? "" : rawBody.strip();
        if (body.isEmpty()) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "body must not be blank");
        }
        if (body.length() > MAX_REVIEW_LENGTH) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "body must be 5000 characters or fewer");
        }
        return body;
    }

    private String normalizeSentiment(String rawSentiment) {
        if (rawSentiment == null || rawSentiment.isBlank()) {
            return null;
        }
        String sentiment = rawSentiment.toLowerCase();
        if (!List.of("bad", "meh", "good").contains(sentiment)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported review sentiment");
        }
        return sentiment;
    }

    private String normalizeVote(String rawVote) {
        if (rawVote == null) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "vote is required");
        }
        String vote = rawVote.toLowerCase();
        if (!List.of("upvote", "downvote").contains(vote)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported review vote");
        }
        return vote;
    }

    private void sortReviews(List<ReviewResponse> reviews, String sort) {
        if ("recent".equalsIgnoreCase(sort)) {
            reviews.sort(Comparator
                    .comparing(ReviewResponse::updatedAt, Comparator.nullsLast(Comparator.naturalOrder()))
                    .thenComparing(ReviewResponse::createdAt, Comparator.nullsLast(Comparator.naturalOrder()))
                    .reversed());
            return;
        }
        reviews.sort(Comparator
                .comparingDouble(ReviewResponse::rankingScore)
                .thenComparingLong(ReviewResponse::upvoteCount)
                .thenComparing(ReviewResponse::updatedAt, Comparator.nullsLast(Comparator.naturalOrder()))
                .reversed());
    }

    private PagedResponse<ReviewResponse> page(List<ReviewResponse> reviews, int page, int size) {
        int safePage = Math.max(0, page);
        int safeSize = size <= 0 ? 20 : Math.min(size, 100);
        int from = Math.min(reviews.size(), safePage * safeSize);
        int to = Math.min(reviews.size(), from + safeSize);
        List<ReviewResponse> content = new ArrayList<>(reviews.subList(from, to));
        int totalPages = safeSize == 0 ? 0 : (int) Math.ceil(reviews.size() / (double) safeSize);
        return new PagedResponse<>(content, safePage, safeSize, reviews.size(), totalPages, safePage + 1 >= totalPages);
    }

    private PagedResponse<ReviewResponse> emptyPage(int page, int size) {
        int safePage = Math.max(0, page);
        int safeSize = size <= 0 ? 20 : Math.min(size, 100);
        return new PagedResponse<>(List.of(), safePage, safeSize, 0L, 0, true);
    }

    private OffsetDateTime offset(Timestamp ts) {
        return ts == null ? null : ts.toInstant().atOffset(ZoneOffset.UTC);
    }

    private record ReviewTarget(String targetType, Integer seasonNumber, Integer episodeNumber) {
    }

    private record ReviewOwner(UUID userId) {
    }
}
