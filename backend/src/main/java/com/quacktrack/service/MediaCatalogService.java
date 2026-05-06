package com.quacktrack.service;

import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.repository.MediaRepository;
import java.math.BigDecimal;
import java.math.RoundingMode;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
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
        return mediaRepository.saveAndFlush(media);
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
}
