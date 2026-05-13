package com.quacktrack.service;

import com.quacktrack.dto.response.CollectionDetailResponse;
import com.quacktrack.dto.response.CollectionItemResponse;
import com.quacktrack.dto.response.EpisodeDetailResponse;
import com.quacktrack.dto.response.MediaCastResponse;
import com.quacktrack.dto.response.MediaDetailResponse;
import com.quacktrack.dto.response.ReviewResponse;
import com.quacktrack.dto.response.SeoRenderResponse;
import com.quacktrack.dto.response.SeoSnapshotLinkResponse;
import com.quacktrack.dto.response.SeoSnapshotResponse;
import com.quacktrack.dto.response.UserProfileResponse;
import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.entity.enums.MediaVariant;
import com.quacktrack.repository.MediaRepository;
import java.math.BigDecimal;
import java.math.RoundingMode;
import java.net.URLDecoder;
import java.nio.charset.StandardCharsets;
import java.text.Normalizer;
import java.time.LocalDate;
import java.time.format.DateTimeFormatter;
import java.time.format.DateTimeParseException;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.web.server.ResponseStatusException;

@Service
public class SeoService {

    private static final String SITE_NAME = "QuackTrack";
    private static final String INDEX_ROBOTS = "index,follow";
    private static final String NOINDEX_ROBOTS = "noindex,follow";
    private static final String TMDB_IMAGE_BASE = "https://image.tmdb.org/t/p";

    private final CatalogService catalogService;
    private final UserProfileService userProfileService;
    private final ReviewService reviewService;
    private final CollectionService collectionService;
    private final MediaRepository mediaRepository;

    public SeoService(
            CatalogService catalogService,
            UserProfileService userProfileService,
            ReviewService reviewService,
            CollectionService collectionService,
            MediaRepository mediaRepository
    ) {
        this.catalogService = catalogService;
        this.userProfileService = userProfileService;
        this.reviewService = reviewService;
        this.collectionService = collectionService;
        this.mediaRepository = mediaRepository;
    }

    public SeoRenderResponse renderForPath(String rawPath) {
        String canonicalPath = normalizePath(rawPath);
        if ("/".equals(canonicalPath) || "/browse".equals(canonicalPath)) {
            return browse(canonicalPath);
        }

        List<String> segments = pathSegments(canonicalPath);
        if (segments.isEmpty()) {
            return browse("/browse");
        }

        if (segments.size() == 3
                && "tv".equals(segments.get(0))
                && "specials".equals(segments.get(2))) {
            return specials(parseIdSlug(segments.get(1), "tmdbId"), canonicalPath);
        }

        if (segments.size() == 5
                && "tv".equals(segments.get(0))
                && "specials".equals(segments.get(2))
                && "episode".equals(segments.get(3))) {
            return episode(
                    parseIdSlug(segments.get(1), "tmdbId"),
                    0,
                    parseIdSlug(segments.get(4), "episode"),
                    canonicalPath
            );
        }

        if (segments.size() == 2 && isPublicMediaType(segments.get(0))) {
            return media(segments.get(0), parseIdSlug(segments.get(1), "tmdbId"), canonicalPath);
        }

        if (segments.size() == 3 && "media".equals(segments.get(0))) {
            return media(segments.get(1), parsePositiveInt(segments.get(2), "tmdbId"), canonicalPath);
        }

        if (segments.size() == 6
                && "tv".equals(segments.get(0))
                && "season".equals(segments.get(2))
                && "episode".equals(segments.get(4))) {
            return episode(
                    parseIdSlug(segments.get(1), "tmdbId"),
                    parseNonNegativeInt(segments.get(3), "season"),
                    parseIdSlug(segments.get(5), "episode"),
                    canonicalPath
            );
        }

        if (segments.size() == 7
                && "media".equals(segments.get(0))
                && "tv".equals(segments.get(1))
                && "seasons".equals(segments.get(3))
                && "episodes".equals(segments.get(5))) {
            return episode(
                    parsePositiveInt(segments.get(2), "tmdbId"),
                    parseNonNegativeInt(segments.get(4), "season"),
                    parsePositiveInt(segments.get(6), "episode"),
                    canonicalPath
            );
        }

        if (segments.size() == 2 && ("user".equals(segments.get(0)) || "u".equals(segments.get(0)))) {
            return profile(decode(segments.get(1)), canonicalPath);
        }

        if (segments.size() == 3
                && ("user".equals(segments.get(0)) || "u".equals(segments.get(0)))
                && "reviews".equals(segments.get(2))) {
            return profileReviews(decode(segments.get(1)), canonicalPath, reviewPageNumber(rawPath));
        }

        if (segments.size() == 4 && "user".equals(segments.get(0)) && "collection".equals(segments.get(2))) {
            return collection(decode(segments.get(1)), decode(segments.get(3)), canonicalPath);
        }

        if (segments.size() == 4 && "u".equals(segments.get(0)) && "collections".equals(segments.get(2))) {
            return collection(decode(segments.get(1)), decode(segments.get(3)), canonicalPath);
        }

        if (segments.size() == 2 && "reviews".equals(segments.get(0))) {
            return review(parseUuid(segments.get(1)), canonicalPath);
        }

        throw new ResponseStatusException(HttpStatus.NOT_FOUND, "SEO payload not available for this route");
    }

    private SeoRenderResponse browse(String canonicalPath) {
        String title = "QuackTrack | Track Movies, TV Shows & Discover What to Watch";
        String description = "Track movies and TV shows on QuackTrack, discover what to watch next, follow community reviews, and keep your watchlist in one place.";
        Map<String, Object> website = orderedMap();
        website.put("@context", "https://schema.org");
        website.put("@type", "WebSite");
        website.put("name", SITE_NAME);
        website.put("description", description);
        return new SeoRenderResponse(
                title,
                description,
                "/browse".equals(canonicalPath) ? canonicalPath : "/browse",
                INDEX_ROBOTS,
                "/favicon.svg",
                List.of(website),
                new SeoSnapshotResponse(
                        "website",
                        "Movies and TV",
                        SITE_NAME,
                        description,
                        "/favicon.svg",
                        "QuackTrack",
                        List.of("Movies", "TV Shows", "Reviews", "Watchlists"),
                        List.of(new SeoSnapshotLinkResponse("Browse movies and TV", "/browse"))
                )
        );
    }

    private SeoRenderResponse media(String mediaType, int tmdbId, String requestedPath) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaDetailResponse detail = catalogService.getMediaDetail(kind.name(), tmdbId);
        MediaEntity localMedia = ensureLocalMedia(kind, tmdbId, MediaVariant.main, detail);
        Integer year = localMedia.getReleaseYear();
        String titleWithYear = year == null ? detail.title() : "%s (%d)".formatted(detail.title(), year);
        String title = "%s - Cast, Reviews & Watchlist | %s".formatted(titleWithYear, SITE_NAME);
        String description = summaryOrFallback(
                detail.overview(),
                "Track %s on %s. View cast, ratings, community reviews, and watchlist details."
                        .formatted(detail.title(), SITE_NAME)
        );
        String imageUrl = tmdbImage(detail.posterPath(), "w500");
        String canonicalPath = canonicalMediaPath(kind, tmdbId, detail.title());

        Map<String, Object> schema = mediaSchema(detail, kind, canonicalPath, imageUrl);
        return new SeoRenderResponse(
                title,
                description,
                canonicalPath,
                redirectPath(requestedPath, canonicalPath),
                INDEX_ROBOTS,
                imageUrl,
                List.of(schema, breadcrumb("Home", "/browse", detail.title(), canonicalPath)),
                mediaSnapshot(kind, detail, description, imageUrl)
        );
    }

    private SeoRenderResponse specials(int tmdbId, String requestedPath) {
        MediaDetailResponse detail = catalogService.getSpecialsDetail(tmdbId);
        ensureLocalMedia(MediaKind.tv, tmdbId, MediaVariant.specials, detail);
        String parentTitle = detail.parentTitle() == null || detail.parentTitle().isBlank()
                ? detail.title().replaceFirst(": Specials$", "")
                : detail.parentTitle();
        String title = "%s: Specials - Reviews & Watchlist | %s".formatted(parentTitle, SITE_NAME);
        String description = summaryOrFallback(
                detail.overview(),
                "Track %s specials on %s. Review, watchlist, and log special episodes separately from the main show."
                        .formatted(parentTitle, SITE_NAME)
        );
        String imageUrl = tmdbImage(detail.posterPath(), "w500");
        String parentPath = canonicalMediaPath(MediaKind.tv, tmdbId, parentTitle);
        String canonicalPath = canonicalSpecialsPath(tmdbId, parentTitle);

        Map<String, Object> schema = orderedMap();
        schema.put("@context", "https://schema.org");
        schema.put("@type", "TVSeason");
        schema.put("name", detail.title());
        schema.put("description", description);
        schema.put("seasonNumber", 0);
        schema.put("url", canonicalPath);
        schema.put("partOfSeries", Map.of("@type", "TVSeries", "name", parentTitle, "url", parentPath));
        if (detail.episodeCount() != null) {
            schema.put("numberOfEpisodes", detail.episodeCount());
        }
        if (imageUrl != null) {
            schema.put("image", imageUrl);
        }

        return new SeoRenderResponse(
                title,
                description,
                canonicalPath,
                redirectPath(requestedPath, canonicalPath),
                INDEX_ROBOTS,
                imageUrl,
                List.of(schema, breadcrumb("Home", "/browse", parentTitle, parentPath, "Specials", canonicalPath)),
                new SeoSnapshotResponse(
                        "media",
                        "TV Specials",
                        detail.title(),
                        description,
                        imageUrl,
                        detail.title() + " Poster",
                        compactFacts(
                                "TV Season",
                                "Season 0",
                                detail.episodeCount() == null ? null : detail.episodeCount() + " special episodes",
                                detail.communityRating10() == null ? null : "Community rating " + detail.communityRating10() + "/10"
                        ),
                        List.of(new SeoSnapshotLinkResponse(parentTitle, parentPath))
                )
        );
    }

    private SeoRenderResponse episode(int tmdbId, int seasonNumber, int episodeNumber, String requestedPath) {
        MediaDetailResponse show = catalogService.getMediaDetail("tv", tmdbId);
        ensureLocalMedia(MediaKind.tv, tmdbId, MediaVariant.main, show);
        EpisodeDetailResponse episode = catalogService.getSeasonEpisode("tv", tmdbId, seasonNumber, episodeNumber);
        String showTitle = show.title();
        String sectionLabel = seasonNumber == 0 ? "Specials" : "Season " + seasonNumber;
        String title = "%s - %s S%d E%d | %s".formatted(
                episode.title(),
                showTitle,
                seasonNumber,
                episodeNumber,
                SITE_NAME
        );
        String description = summaryOrFallback(
                episode.overview(),
                seasonNumber == 0
                        ? "Track %s special episode %d on %s.".formatted(showTitle, episodeNumber, SITE_NAME)
                        : "Track %s season %d episode %d on %s.".formatted(showTitle, seasonNumber, episodeNumber, SITE_NAME)
        );
        String imageUrl = tmdbImage(episode.stillPath(), "w780");
        Map<String, Object> schema = orderedMap();
        schema.put("@context", "https://schema.org");
        schema.put("@type", "TVEpisode");
        schema.put("name", episode.title());
        schema.put("description", description);
        schema.put("episodeNumber", episodeNumber);
        schema.put("partOfSeason", Map.of("@type", "TVSeason", "seasonNumber", seasonNumber));
        schema.put("partOfSeries", Map.of("@type", "TVSeries", "name", showTitle));
        if (imageUrl != null) {
            schema.put("image", imageUrl);
        }
        String showPath = canonicalMediaPath(MediaKind.tv, tmdbId, showTitle);
        String canonicalPath = canonicalEpisodePath(tmdbId, showTitle, seasonNumber, episodeNumber, episode.title());
        String parentPath = seasonNumber == 0 ? canonicalSpecialsPath(tmdbId, showTitle) : showPath;
        String parentLabel = seasonNumber == 0 ? showTitle + ": Specials" : showTitle;
        return new SeoRenderResponse(
                title,
                description,
                canonicalPath,
                redirectPath(requestedPath, canonicalPath),
                INDEX_ROBOTS,
                imageUrl != null ? imageUrl : tmdbImage(show.posterPath(), "w500"),
                List.of(schema, breadcrumb("Home", "/browse", parentLabel, parentPath, episode.title(), canonicalPath)),
                new SeoSnapshotResponse(
                        "episode",
                        "TV Episode",
                        episode.title(),
                        description,
                        imageUrl,
                        episode.title() + " Episode Still",
                        compactFacts(
                                sectionLabel,
                                "Episode " + episodeNumber,
                                episode.airDate(),
                                episode.runtime() == null ? null : episode.runtime() + " min"
                        ),
                        List.of(new SeoSnapshotLinkResponse(parentLabel, parentPath))
                )
        );
    }

    private SeoRenderResponse profile(String username, String requestedPath) {
        UserProfileResponse profile = userProfileService.getProfile(username, null);
        long loggedTitles = profile.stats().totalMovies() + profile.stats().totalShows();
        String title = "%s's Movie & TV Profile | %s".formatted(profile.username(), SITE_NAME);
        String description = summaryOrFallback(
                profile.bio(),
                "%s tracks %d movies and TV shows on %s.".formatted(profile.username(), loggedTitles, SITE_NAME)
        );
        Map<String, Object> schema = orderedMap();
        schema.put("@context", "https://schema.org");
        schema.put("@type", "Person");
        schema.put("name", profile.username());
        if (profile.avatarUrl() != null && !profile.avatarUrl().isBlank()) {
            schema.put("image", profile.avatarUrl());
        }
        String canonicalPath = canonicalProfilePath(profile.username());
        return new SeoRenderResponse(
                title,
                description,
                canonicalPath,
                redirectPath(requestedPath, canonicalPath),
                profileRobots(profile),
                profile.avatarUrl(),
                List.of(schema, breadcrumb("Home", "/browse", profile.username(), canonicalPath)),
                new SeoSnapshotResponse(
                        "profile",
                        "Profile",
                        profile.username(),
                        description,
                        profile.avatarUrl(),
                        profile.username() + " Avatar",
                        compactFacts(
                                loggedTitles + " logged titles",
                                profile.followersCount() + " followers",
                                profile.followingCount() + " following"
                        ),
                        List.of(new SeoSnapshotLinkResponse(profile.username() + "'s reviews", canonicalPath + "/reviews"))
                )
        );
    }

    private SeoRenderResponse profileReviews(String username, String requestedPath, int pageNumber) {
        UserProfileResponse profile = userProfileService.getProfile(username, null);
        long loggedTitles = profile.stats().totalMovies() + profile.stats().totalShows();
        String title = "%s's Reviews | %s".formatted(profile.username(), SITE_NAME);
        String description = summaryOrFallback(
                profile.bio(),
                "%s has written %d movie and TV reviews on %s."
                        .formatted(profile.username(), profile.stats().reviewsWritten(), SITE_NAME)
        );
        Map<String, Object> schema = orderedMap();
        schema.put("@context", "https://schema.org");
        schema.put("@type", "ProfilePage");
        schema.put("name", title);
        schema.put("about", Map.of("@type", "Person", "name", profile.username()));
        String profilePath = canonicalProfilePath(profile.username());
        String canonicalPath = profilePath + "/reviews";
        String robots = pageNumber > 5 ? NOINDEX_ROBOTS : profileRobots(profile);
        return new SeoRenderResponse(
                title,
                description,
                canonicalPath,
                redirectPath(requestedPath, canonicalPath),
                robots,
                profile.avatarUrl(),
                List.of(schema, breadcrumb("Home", "/browse", profile.username(), profilePath, "Reviews", canonicalPath)),
                new SeoSnapshotResponse(
                        "profile",
                        "Reviews",
                        profile.username() + "'s Reviews",
                        description,
                        profile.avatarUrl(),
                        profile.username() + " Avatar",
                        compactFacts(
                                loggedTitles + " logged titles",
                                profile.stats().reviewsWritten() + " reviews",
                                profile.followersCount() + " followers"
                        ),
                        List.of(new SeoSnapshotLinkResponse(profile.username(), profilePath))
                )
        );
    }

    private SeoRenderResponse collection(String username, String slug, String requestedPath) {
        CollectionDetailResponse collection = collectionService.getUserCollection(username, slug, null);
        CollectionItemResponse first = collection.items().isEmpty() ? null : collection.items().getFirst();
        String title = "%s by %s | %s".formatted(collection.name(), collection.owner().username(), SITE_NAME);
        String description = summaryOrFallback(
                collection.description(),
                "%s is a %s collection with %d titles on %s."
                        .formatted(collection.name(), collection.owner().username(), collection.itemCount(), SITE_NAME)
        );
        String imageUrl = first == null ? collection.owner().avatarUrl() : tmdbImage(first.posterPath(), "w500");
        Map<String, Object> schema = orderedMap();
        schema.put("@context", "https://schema.org");
        schema.put("@type", "CollectionPage");
        schema.put("name", collection.name());
        schema.put("description", description);
        schema.put("author", Map.of("@type", "Person", "name", collection.owner().username()));
        schema.put("numberOfItems", collection.itemCount());
        String ownerPath = canonicalProfilePath(collection.owner().username());
        String canonicalPath = canonicalCollectionPath(collection.owner().username(), collection.slug());
        return new SeoRenderResponse(
                title,
                description,
                canonicalPath,
                redirectPath(requestedPath, canonicalPath),
                visibilityRobots(collection.visibility()),
                imageUrl,
                List.of(schema, breadcrumb("Home", "/browse", collection.owner().username(), ownerPath, collection.name(), canonicalPath)),
                new SeoSnapshotResponse(
                        "collection",
                        "Collection",
                        collection.name(),
                        description,
                        imageUrl,
                        collection.name() + " Collection Poster",
                        List.of(collection.itemCount() + (collection.itemCount() == 1 ? " title" : " titles")),
                        collection.items().stream()
                                .limit(8)
                                .map(item -> new SeoSnapshotLinkResponse(
                                        item.title(),
                                        canonicalMediaPath(
                                                parseMediaKind(item.mediaType()),
                                                item.tmdbId(),
                                                item.parentTitle() == null ? item.title() : item.parentTitle(),
                                                item.mediaVariant()
                                        )
                                ))
                                .toList()
                )
        );
    }

    private SeoRenderResponse review(UUID reviewId, String canonicalPath) {
        ReviewResponse review = reviewService.getReview(null, reviewId);
        String title = "%s's Review of %s | %s".formatted(review.author().username(), review.media().title(), SITE_NAME);
        String description = summaryOrFallback(
                review.body(),
                "%s reviewed %s on %s.".formatted(review.author().username(), review.media().title(), SITE_NAME)
        );
        String imageUrl = tmdbImage(review.media().posterPath(), "w500");
        Map<String, Object> schema = orderedMap();
        schema.put("@context", "https://schema.org");
        schema.put("@type", "Review");
        schema.put("author", Map.of("@type", "Person", "name", review.author().username()));
        schema.put("itemReviewed", Map.of(
                "@type", "tv".equals(review.media().mediaType()) ? "TVSeries" : "Movie",
                "name", review.media().title()
        ));
        schema.put("reviewBody", review.body());
        if (review.createdAt() != null) {
            schema.put("datePublished", DateTimeFormatter.ISO_OFFSET_DATE_TIME.format(review.createdAt()));
        }
        MediaKind reviewMediaKind = parseMediaKind(review.media().mediaType());
        String mediaPath = canonicalMediaPath(
                reviewMediaKind,
                review.media().tmdbId(),
                review.media().parentTitle() == null ? review.media().title() : review.media().parentTitle(),
                review.media().mediaVariant()
        );
        String authorPath = canonicalProfilePath(review.author().username());
        return new SeoRenderResponse(
                title,
                description,
                canonicalPath,
                visibilityRobots(review.visibility()),
                imageUrl,
                List.of(schema, breadcrumb("Home", "/browse", review.media().title(), mediaPath, "Review", canonicalPath)),
                new SeoSnapshotResponse(
                        "review",
                        "Review",
                        review.author().username() + " on " + review.media().title(),
                        description,
                        imageUrl,
                        review.media().title() + " Poster",
                        compactFacts(
                                review.sentiment() == null ? null : "Sentiment: " + review.sentiment(),
                                review.upvoteCount() + " upvotes",
                                review.downvoteCount() + " downvotes"
                        ),
                        List.of(
                                new SeoSnapshotLinkResponse(review.media().title(), mediaPath),
                                new SeoSnapshotLinkResponse(review.author().username(), authorPath)
                        )
                )
        );
    }

    private SeoSnapshotResponse mediaSnapshot(
            MediaKind kind,
            MediaDetailResponse detail,
            String description,
            String imageUrl
    ) {
        List<String> facts = compactFacts(
                kind == MediaKind.movie ? "Movie" : "TV Series",
                detail.status(),
                detail.certification(),
                detail.networkOrStudio(),
                detail.communityRating10() == null ? null : "Community rating " + detail.communityRating10() + "/10"
        );
        List<SeoSnapshotLinkResponse> links = detail.cast().stream()
                .limit(8)
                .map(person -> new SeoSnapshotLinkResponse(castLabel(person), "/people/" + person.id()))
                .toList();
        return new SeoSnapshotResponse(
                "media",
                kind == MediaKind.movie ? "Movie" : "TV",
                detail.title(),
                description,
                imageUrl,
                detail.title() + (kind == MediaKind.movie ? " Movie Poster" : " TV Poster"),
                facts.isEmpty() ? detail.genres() : facts,
                links
        );
    }

    private MediaEntity ensureLocalMedia(
            MediaKind kind,
            long tmdbId,
            MediaVariant variant,
            MediaDetailResponse detail
    ) {
        Optional<MediaEntity> existing = mediaRepository.findByMediaTypeAndTmdbIdAndMediaVariant(kind, tmdbId, variant);
        if (existing != null && existing.isPresent()) {
            return existing.get();
        }
        MediaEntity media = localMedia(kind, tmdbId, variant, detail);
        MediaEntity saved = mediaRepository.save(media);
        return saved == null ? media : saved;
    }

    private MediaEntity localMedia(
            MediaKind kind,
            long tmdbId,
            MediaVariant variant,
            MediaDetailResponse detail
    ) {
        MediaEntity media = new MediaEntity(kind, tmdbId, detail.title(), variant);
        media.setOriginalTitle(detail.originalTitle());
        media.setOverview(detail.overview());
        media.setReleaseDate(parseReleaseDate(detail.releaseDate()));
        media.setReleaseYear(detail.releaseYear());
        media.setPosterPath(detail.posterPath());
        media.setBackdropPath(detail.backdropPath());
        media.setVoteCount(detail.voteCount());
        media.setRuntimeMinutes(detail.runtime());
        if (detail.rating10() != null) {
            media.setRating10(BigDecimal.valueOf(detail.rating10()).setScale(1, RoundingMode.HALF_UP));
        }
        media.setGenres(detail.genres().toArray(String[]::new));
        if (variant == MediaVariant.specials) {
            media.setVariantSeasonNumber(0);
        }
        return media;
    }

    private LocalDate parseReleaseDate(String raw) {
        if (raw == null || raw.isBlank()) return null;
        try {
            return LocalDate.parse(raw);
        } catch (DateTimeParseException exception) {
            return null;
        }
    }

    private Map<String, Object> mediaSchema(
            MediaDetailResponse detail,
            MediaKind kind,
            String canonicalPath,
            String imageUrl
    ) {
        Map<String, Object> schema = orderedMap();
        schema.put("@context", "https://schema.org");
        schema.put("@type", kind == MediaKind.movie ? "Movie" : "TVSeries");
        schema.put("name", detail.title());
        schema.put("description", summaryOrFallback(detail.overview(), detail.title()));
        schema.put("url", canonicalPath);
        if (imageUrl != null) {
            schema.put("image", imageUrl);
        }
        if (!detail.genres().isEmpty()) {
            schema.put("genre", detail.genres());
        }
        if (detail.certification() != null && !detail.certification().isBlank()) {
            schema.put("contentRating", detail.certification());
        }
        if (detail.communityRating10() != null && detail.communityRatingCount() != null && detail.communityRatingCount() > 0) {
            schema.put("aggregateRating", Map.of(
                    "@type", "AggregateRating",
                    "ratingValue", detail.communityRating10(),
                    "ratingCount", detail.communityRatingCount(),
                    "bestRating", 10,
                    "worstRating", 1
            ));
        }
        if (!detail.cast().isEmpty()) {
            schema.put("actor", detail.cast().stream()
                    .limit(8)
                    .map(person -> Map.of("@type", "Person", "name", person.name()))
                    .toList());
        }
        if (kind == MediaKind.tv) {
            if (detail.seasonCount() != null) {
                schema.put("numberOfSeasons", detail.seasonCount());
            }
            if (detail.episodeCount() != null) {
                schema.put("numberOfEpisodes", detail.episodeCount());
            }
        }
        return schema;
    }

    private Map<String, Object> breadcrumb(String firstName, String firstHref, String currentName, String currentHref) {
        return breadcrumb(firstName, firstHref, currentName, currentHref, null, null);
    }

    private Map<String, Object> breadcrumb(
            String firstName,
            String firstHref,
            String secondName,
            String secondHref,
            String currentName,
            String currentHref
    ) {
        List<Map<String, Object>> items = new ArrayList<>();
        items.add(breadcrumbItem(1, firstName, firstHref));
        if (currentName == null) {
            items.add(breadcrumbItem(2, secondName, secondHref));
        } else {
            items.add(breadcrumbItem(2, secondName, secondHref));
            items.add(breadcrumbItem(3, currentName, currentHref));
        }
        Map<String, Object> schema = orderedMap();
        schema.put("@context", "https://schema.org");
        schema.put("@type", "BreadcrumbList");
        schema.put("itemListElement", items);
        return schema;
    }

    private Map<String, Object> breadcrumbItem(int position, String name, String href) {
        return Map.of(
                "@type", "ListItem",
                "position", position,
                "item", Map.of("@id", href, "name", name)
        );
    }

    private String profileRobots(UserProfileResponse profile) {
        long loggedTitles = profile.stats().totalMovies() + profile.stats().totalShows();
        if (!isPublicVisibility(profile.visibility()) || loggedTitles < 5 || profile.stats().reviewsWritten() <= 0) {
            return NOINDEX_ROBOTS;
        }
        return INDEX_ROBOTS;
    }

    private String visibilityRobots(String visibility) {
        return isPublicVisibility(visibility) ? INDEX_ROBOTS : NOINDEX_ROBOTS;
    }

    private boolean isPublicVisibility(String visibility) {
        return visibility == null || visibility.isBlank() || "public".equalsIgnoreCase(visibility);
    }

    private MediaKind parseMediaKind(String mediaType) {
        try {
            MediaKind kind = MediaKind.fromString(mediaType);
            if (kind == null) {
                throw new IllegalArgumentException("missing media type");
            }
            return kind;
        } catch (IllegalArgumentException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Unsupported media route");
        }
    }

    private boolean isPublicMediaType(String value) {
        return "movie".equals(value) || "tv".equals(value);
    }

    private int parseIdSlug(String raw, String label) {
        int dashIndex = raw == null ? -1 : raw.indexOf('-');
        String idPart = dashIndex >= 0 ? raw.substring(0, dashIndex) : raw;
        return parsePositiveInt(idPart, label);
    }

    private int parsePositiveInt(String raw, String label) {
        try {
            int value = Integer.parseInt(raw);
            if (value <= 0) {
                throw new NumberFormatException(label);
            }
            return value;
        } catch (NumberFormatException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Invalid " + label);
        }
    }

    private int parseNonNegativeInt(String raw, String label) {
        try {
            int value = Integer.parseInt(raw);
            if (value < 0) {
                throw new NumberFormatException(label);
            }
            return value;
        } catch (NumberFormatException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Invalid " + label);
        }
    }

    private String normalizePath(String rawPath) {
        if (rawPath == null || rawPath.isBlank()) {
            return "/browse";
        }
        String path = rawPath.strip();
        int queryIndex = path.indexOf('?');
        if (queryIndex >= 0) {
            path = path.substring(0, queryIndex);
        }
        if (!path.startsWith("/")) {
            path = "/" + path;
        }
        while (path.length() > 1 && path.endsWith("/")) {
            path = path.substring(0, path.length() - 1);
        }
        return path;
    }

    private int reviewPageNumber(String rawPath) {
        if (rawPath == null) {
            return 1;
        }
        int queryIndex = rawPath.indexOf('?');
        if (queryIndex < 0 || queryIndex + 1 >= rawPath.length()) {
            return 1;
        }
        String query = rawPath.substring(queryIndex + 1);
        for (String pair : query.split("&")) {
            int equalsIndex = pair.indexOf('=');
            String rawName = equalsIndex >= 0 ? pair.substring(0, equalsIndex) : pair;
            if (!"page".equals(decode(rawName))) {
                continue;
            }
            String rawValue = equalsIndex >= 0 ? pair.substring(equalsIndex + 1) : "";
            try {
                return Math.max(1, Integer.parseInt(decode(rawValue)));
            } catch (NumberFormatException exception) {
                return 1;
            }
        }
        return 1;
    }

    private List<String> pathSegments(String canonicalPath) {
        String trimmed = canonicalPath.startsWith("/") ? canonicalPath.substring(1) : canonicalPath;
        if (trimmed.isBlank()) {
            return List.of();
        }
        return List.of(trimmed.split("/"));
    }

    private String decode(String value) {
        try {
            return URLDecoder.decode(value, StandardCharsets.UTF_8);
        } catch (IllegalArgumentException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Invalid encoded route segment");
        }
    }

    private UUID parseUuid(String value) {
        try {
            return UUID.fromString(value);
        } catch (IllegalArgumentException exception) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Invalid review route");
        }
    }

    private String encodePathSegment(String value) {
        return java.net.URLEncoder.encode(value, StandardCharsets.UTF_8).replace("+", "%20");
    }

    private String canonicalMediaPath(MediaKind kind, long tmdbId, String title) {
        return "/" + kind.name() + "/" + tmdbId + "-" + slugify(title);
    }

    private String canonicalMediaPath(MediaKind kind, long tmdbId, String title, String mediaVariant) {
        if (kind == MediaKind.tv && "specials".equalsIgnoreCase(mediaVariant)) {
            return canonicalSpecialsPath(tmdbId, title);
        }
        return canonicalMediaPath(kind, tmdbId, title);
    }

    private String canonicalSpecialsPath(long tmdbId, String showTitle) {
        return canonicalMediaPath(MediaKind.tv, tmdbId, showTitle) + "/specials";
    }

    private String canonicalEpisodePath(
            int tmdbId,
            String showTitle,
            int seasonNumber,
            int episodeNumber,
            String episodeTitle
    ) {
        if (seasonNumber == 0) {
            return canonicalSpecialsPath(tmdbId, showTitle)
                    + "/episode/" + episodeNumber + "-" + slugify(episodeTitle);
        }
        return canonicalMediaPath(MediaKind.tv, tmdbId, showTitle)
                + "/season/" + seasonNumber
                + "/episode/" + episodeNumber + "-" + slugify(episodeTitle);
    }

    private String canonicalProfilePath(String username) {
        return "/user/" + encodePathSegment(username);
    }

    private String canonicalCollectionPath(String username, String collectionSlug) {
        return canonicalProfilePath(username) + "/collection/" + encodePathSegment(collectionSlug);
    }

    private String redirectPath(String requestedPath, String canonicalPath) {
        return requestedPath.equals(canonicalPath) ? null : canonicalPath;
    }

    private String slugify(String value) {
        String normalized = Normalizer.normalize(value == null ? "" : value, Normalizer.Form.NFD)
                .replaceAll("\\p{M}+", "")
                .replace("&", " and ")
                .toLowerCase(Locale.ROOT)
                .replaceAll("[^a-z0-9]+", "-")
                .replaceAll("^-+|-+$", "")
                .replaceAll("-{2,}", "-");
        return normalized.isBlank() ? "untitled" : normalized;
    }

    private String summaryOrFallback(String raw, String fallback) {
        String value = raw == null || raw.isBlank() ? fallback : raw.strip();
        if (value.length() <= 180) {
            return value;
        }
        return value.substring(0, 177).stripTrailing() + "...";
    }

    private String tmdbImage(String path, String size) {
        if (path == null || path.isBlank()) {
            return null;
        }
        if (path.startsWith("http://") || path.startsWith("https://")) {
            return path;
        }
        String normalized = path.startsWith("/") ? path : "/" + path;
        return TMDB_IMAGE_BASE + "/" + size + normalized;
    }

    private String castLabel(MediaCastResponse person) {
        if (person.character() == null || person.character().isBlank()) {
            return person.name();
        }
        return person.name() + " as " + person.character();
    }

    private List<String> compactFacts(String... values) {
        return java.util.Arrays.stream(values)
                .filter(value -> value != null && !value.isBlank())
                .distinct()
                .toList();
    }

    private Map<String, Object> orderedMap() {
        return new LinkedHashMap<>();
    }
}
