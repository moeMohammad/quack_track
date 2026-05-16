package com.quacktrack.service;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import org.springframework.stereotype.Component;
import tools.jackson.databind.JsonNode;

@Component
class TmdbRecommendationCandidateProvider implements RecommendationCandidateProvider {

    private final TmdbGateway tmdbGateway;
    private final Map<String, Map<Integer, String>> genreCache = new ConcurrentHashMap<>();

    TmdbRecommendationCandidateProvider(TmdbGateway tmdbGateway) {
        this.tmdbGateway = tmdbGateway;
    }

    @Override
    public List<CandidateItem> discover(String mediaType, String genreName) {
        Map<Integer, String> genres = genreMap(mediaType);
        Integer genreId = genres.entrySet().stream()
                .filter(entry -> entry.getValue().equals(genreName))
                .map(Map.Entry::getKey)
                .findFirst()
                .orElse(null);
        if (genreId == null) {
            return List.of();
        }
        JsonNode root = tmdbGateway.discover(mediaType, "popularity.desc", genreId, null, 1);
        List<CandidateItem> candidates = new ArrayList<>();
        for (JsonNode item : root.path("results")) {
            String itemMediaType = text(item, "media_type");
            if (itemMediaType == null || itemMediaType.isBlank()) {
                itemMediaType = mediaType;
            }
            if (!"movie".equals(itemMediaType) && !"tv".equals(itemMediaType)) {
                continue;
            }
            candidates.add(new CandidateItem(
                    itemMediaType,
                    longValue(item, "id"),
                    mediaTitle(item, itemMediaType),
                    releaseYear(item, itemMediaType),
                    text(item, "poster_path"),
                    text(item, "backdrop_path"),
                    genreNames(item.path("genre_ids"), genres),
                    rating10(item),
                    communityScore100(item),
                    intValue(item, "vote_count")
            ));
        }
        return candidates;
    }

    private Map<Integer, String> genreMap(String mediaType) {
        return genreCache.computeIfAbsent(mediaType, this::loadGenreMap);
    }

    private Map<Integer, String> loadGenreMap(String mediaType) {
        JsonNode root = tmdbGateway.getGenres(mediaType);
        if (root == null || root.isMissingNode()) {
            return Map.of();
        }
        Map<Integer, String> genres = new LinkedHashMap<>();
        for (JsonNode item : root.path("genres")) {
            int id = intValue(item, "id");
            String name = text(item, "name");
            if (id > 0 && name != null && !name.isBlank()) {
                genres.put(id, name);
            }
        }
        return genres;
    }

    private List<String> genreNames(JsonNode ids, Map<Integer, String> genres) {
        if (ids == null || !ids.isArray()) {
            return List.of();
        }
        List<String> names = new ArrayList<>();
        for (JsonNode id : ids) {
            String name = genres.get(id.asInt());
            if (name != null) {
                names.add(name);
            }
        }
        return names;
    }

    private String mediaTitle(JsonNode node, String mediaType) {
        return "movie".equals(mediaType) ? text(node, "title") : text(node, "name");
    }

    private Integer releaseYear(JsonNode node, String mediaType) {
        String raw = "movie".equals(mediaType) ? text(node, "release_date") : text(node, "first_air_date");
        if (raw == null || raw.length() < 4) {
            return null;
        }
        try {
            return Integer.parseInt(raw.substring(0, 4));
        } catch (NumberFormatException ex) {
            return null;
        }
    }

    private Double rating10(JsonNode node) {
        JsonNode value = node.path("vote_average");
        return value.isNumber() ? Math.round(value.doubleValue() * 10.0) / 10.0 : null;
    }

    private Integer communityScore100(JsonNode node) {
        JsonNode value = node.path("vote_average");
        return value.isNumber() ? (int) Math.round(value.doubleValue() * 10.0) : null;
    }

    private String text(JsonNode node, String field) {
        JsonNode value = node.path(field);
        return value.isMissingNode() || value.isNull() ? null : value.asText();
    }

    private int intValue(JsonNode node, String field) {
        JsonNode value = node.path(field);
        return value.isNumber() ? value.asInt() : 0;
    }

    private long longValue(JsonNode node, String field) {
        JsonNode value = node.path(field);
        return value.isNumber() ? value.asLong() : 0L;
    }
}
