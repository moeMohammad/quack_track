package com.quacktrack.service;

import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.entity.enums.MediaVariant;
import com.quacktrack.repository.MediaRepository;
import java.math.BigDecimal;
import java.math.RoundingMode;
import java.time.LocalDate;
import java.time.format.DateTimeParseException;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;
import tools.jackson.databind.JsonNode;

/**
 * Resolves a (mediaType, tmdbId) pair to a row in {@code public.media},
 * fetching from TMDB and caching locally the first time a title is referenced.
 */
@Service
public class MediaCatalogService {

    private final MediaRepository mediaRepository;
    private final TmdbGateway tmdbGateway;

    public MediaCatalogService(MediaRepository mediaRepository, TmdbGateway tmdbGateway) {
        this.mediaRepository = mediaRepository;
        this.tmdbGateway = tmdbGateway;
    }

    @Transactional
    public MediaEntity resolveOrCreate(MediaKind mediaType, long tmdbId) {
        return mediaRepository.findByMediaTypeAndTmdbId(mediaType, tmdbId)
                .orElseGet(() -> fetchAndStore(mediaType, tmdbId));
    }

    @Transactional
    public MediaEntity resolveOrCreate(MediaKind mediaType, long tmdbId, MediaVariant variant) {
        MediaVariant effectiveVariant = variant == null ? MediaVariant.main : variant;
        return mediaRepository.findByMediaTypeAndTmdbIdAndMediaVariant(mediaType, tmdbId, effectiveVariant)
                .orElseGet(() -> effectiveVariant == MediaVariant.specials
                        ? fetchAndStoreSpecials(mediaType, tmdbId)
                        : fetchAndStore(mediaType, tmdbId));
    }

    @Transactional(propagation = Propagation.REQUIRES_NEW)
    public MediaEntity refreshMissingReleaseMetadata(MediaEntity media) {
        if (media == null || (media.getReleaseDate() != null && media.getReleaseYear() != null)) {
            return media;
        }

        JsonNode root;
        try {
            root = tmdbGateway.getMediaDetail(media.getMediaType().name(), (int) media.getTmdbId());
        } catch (Exception ex) {
            return media;
        }
        if (root == null || root.isMissingNode() || root.isNull()) {
            return media;
        }

        boolean changed = false;
        if (media.getReleaseDate() == null) {
            LocalDate refreshedReleaseDate = releaseDate(root, media.getMediaType());
            if (refreshedReleaseDate != null) {
                media.setReleaseDate(refreshedReleaseDate);
                changed = true;
            }
        }
        if (media.getReleaseYear() == null) {
            Integer refreshedReleaseYear = releaseYear(root, media.getMediaType());
            if (refreshedReleaseYear != null) {
                media.setReleaseYear(refreshedReleaseYear);
                changed = true;
            }
        }

        return changed ? mediaRepository.saveAndFlush(media) : media;
    }

    private MediaEntity fetchAndStore(MediaKind mediaType, long tmdbId) {
        JsonNode root;
        try {
            root = tmdbGateway.getMediaDetail(mediaType.name(), (int) tmdbId);
        } catch (Exception ex) {
            throw new ResponseStatusException(
                    HttpStatus.BAD_GATEWAY,
                    "Could not fetch title from TMDB",
                    ex
            );
        }
        String title = mediaType == MediaKind.movie ? text(root, "title") : text(root, "name");
        if (title == null || title.isBlank()) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "TMDB title not found");
        }

        MediaEntity media = new MediaEntity(mediaType, tmdbId, title);
        media.setOriginalTitle(
                mediaType == MediaKind.movie ? text(root, "original_title") : text(root, "original_name"));
        media.setOverview(text(root, "overview"));
        media.setReleaseDate(releaseDate(root, mediaType));
        media.setReleaseYear(releaseYear(root, mediaType));
        media.setPosterPath(text(root, "poster_path"));
        media.setBackdropPath(text(root, "backdrop_path"));
        JsonNode rating = root.path("vote_average");
        if (rating.isNumber()) {
            media.setRating10(BigDecimal.valueOf(rating.doubleValue()).setScale(1, RoundingMode.HALF_UP));
        }
        JsonNode votes = root.path("vote_count");
        if (votes.isNumber()) {
            media.setVoteCount(votes.asInt());
        }
        media.setGenres(genreNames(root.path("genres")));
        media.setRuntimeMinutes(runtimeMinutes(root, mediaType));
        media.setMetadata(tmdbMetadata(root, mediaType));
        return mediaRepository.saveAndFlush(media);
    }

    private MediaEntity fetchAndStoreSpecials(MediaKind mediaType, long tmdbId) {
        if (mediaType != MediaKind.tv) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Specials are only available for TV media");
        }
        MediaEntity parent = resolveOrCreate(MediaKind.tv, tmdbId, MediaVariant.main);
        JsonNode root;
        try {
            root = tmdbGateway.getMediaDetail("tv", (int) tmdbId);
        } catch (Exception ex) {
            throw new ResponseStatusException(
                    HttpStatus.BAD_GATEWAY,
                    "Could not fetch title from TMDB",
                    ex
            );
        }
        JsonNode specials = null;
        for (JsonNode season : root.path("seasons")) {
            if (season.path("season_number").asInt(-1) == 0) {
                specials = season;
                break;
            }
        }
        if (specials == null || specials.isMissingNode() || specials.isNull()) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Specials not found");
        }
        String parentTitle = text(root, "name");
        if (parentTitle == null || parentTitle.isBlank()) {
            parentTitle = parent.getTitle();
        }
        MediaEntity media = new MediaEntity(MediaKind.tv, tmdbId, parentTitle + ": Specials", MediaVariant.specials);
        media.setParentMediaId(parent.getId());
        media.setVariantSeasonNumber(0);
        media.setOriginalTitle((text(root, "original_name") == null ? parentTitle : text(root, "original_name")) + ": Specials");
        media.setOverview(text(root, "overview"));
        media.setReleaseDate(parent.getReleaseDate());
        media.setReleaseYear(parent.getReleaseYear());
        String specialPoster = text(specials, "poster_path");
        media.setPosterPath(specialPoster == null || specialPoster.isBlank() ? parent.getPosterPath() : specialPoster);
        media.setBackdropPath(parent.getBackdropPath());
        JsonNode rating = specials.path("vote_average");
        if (!rating.isNumber() || rating.doubleValue() <= 0) {
            rating = root.path("vote_average");
        }
        if (rating.isNumber()) {
            media.setRating10(BigDecimal.valueOf(rating.doubleValue()).setScale(1, RoundingMode.HALF_UP));
        }
        media.setVoteCount(parent.getVoteCount());
        media.setGenres(parent.getGenres());
        media.setRuntimeMinutes(parent.getRuntimeMinutes());
        media.setMetadata(parent.getMetadata());
        return mediaRepository.saveAndFlush(media);
    }

    private static String tmdbMetadata(JsonNode root, MediaKind mediaType) {
        if (mediaType != MediaKind.tv) {
            return "{}";
        }
        Integer seasonCount = positiveInt(root.path("number_of_seasons"));
        Integer episodeCount = positiveInt(root.path("number_of_episodes"));
        Integer airedSeasonCount = airedSeasonCount(root.path("seasons"));
        return """
                {"seasonCount":%s,"airedSeasonCount":%s,"episodeCount":%s}
                """.formatted(jsonNumber(seasonCount), jsonNumber(airedSeasonCount), jsonNumber(episodeCount)).trim();
    }

    private static String jsonNumber(Integer value) {
        return value == null ? "null" : value.toString();
    }

    private static Integer positiveInt(JsonNode node) {
        return node != null && node.isNumber() && node.asInt() > 0 ? node.asInt() : null;
    }

    private static Integer airedSeasonCount(JsonNode seasonsNode) {
        if (seasonsNode == null || !seasonsNode.isArray()) return null;
        LocalDate today = LocalDate.now();
        int count = 0;
        for (JsonNode season : seasonsNode) {
            if (season.path("season_number").asInt(-1) <= 0) continue;
            String rawAirDate = text(season, "air_date");
            if (rawAirDate == null || rawAirDate.isBlank()) continue;
            try {
                if (!LocalDate.parse(rawAirDate).isAfter(today)) {
                    count++;
                }
            } catch (DateTimeParseException ignored) {
                // Ignore malformed TMDB dates in cached summary metadata.
            }
        }
        return count;
    }

    private static Integer runtimeMinutes(JsonNode root, MediaKind mediaType) {
        if (mediaType == MediaKind.movie) {
            JsonNode v = root.path("runtime");
            return v.isNumber() && v.asInt() > 0 ? v.asInt() : null;
        }
        JsonNode arr = root.path("episode_run_time");
        if (arr.isArray() && !arr.isEmpty()) {
            JsonNode first = arr.get(0);
            if (first.isNumber() && first.asInt() > 0) return first.asInt();
        }
        JsonNode last = root.path("last_episode_to_air").path("runtime");
        if (last.isNumber() && last.asInt() > 0) return last.asInt();
        return null;
    }

    private static String[] genreNames(JsonNode genresNode) {
        if (genresNode == null || !genresNode.isArray()) return new String[0];
        java.util.List<String> out = new java.util.ArrayList<>();
        for (JsonNode item : genresNode) {
            String name = text(item, "name");
            if (name != null && !name.isBlank()) out.add(name);
        }
        return out.toArray(new String[0]);
    }

    private static String text(JsonNode node, String field) {
        JsonNode value = node.path(field);
        return value.isMissingNode() || value.isNull() ? null : value.asText();
    }

    private static Integer releaseYear(JsonNode node, MediaKind mediaType) {
        String raw = mediaType == MediaKind.movie ? text(node, "release_date") : text(node, "first_air_date");
        if (raw == null || raw.length() < 4) return null;
        try {
            return Integer.parseInt(raw.substring(0, 4));
        } catch (NumberFormatException ex) {
            return null;
        }
    }

    private static LocalDate releaseDate(JsonNode node, MediaKind mediaType) {
        String raw = mediaType == MediaKind.movie ? text(node, "release_date") : text(node, "first_air_date");
        if (raw == null || raw.isBlank()) return null;
        try {
            return LocalDate.parse(raw);
        } catch (DateTimeParseException ex) {
            return null;
        }
    }
}
