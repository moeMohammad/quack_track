package com.quacktrack.service;

import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import com.quacktrack.dto.response.EpisodeDetailResponse;
import com.quacktrack.dto.response.MediaCastResponse;
import com.quacktrack.dto.response.MediaDetailResponse;
import com.quacktrack.dto.response.MediaSeasonResponse;
import com.quacktrack.dto.response.MediaSummaryResponse;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.dto.response.PersonCreditResponse;
import com.quacktrack.dto.response.PersonDetailResponse;
import com.quacktrack.dto.response.SearchResultResponse;
import com.quacktrack.dto.response.SeasonEpisodeResponse;
import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.entity.enums.MediaVariant;
import com.quacktrack.repository.CommunityRatingRepository;
import com.quacktrack.repository.MediaRepository;
import java.time.LocalDate;
import java.time.format.DateTimeParseException;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import org.springframework.http.HttpStatus;
import org.springframework.cache.annotation.Cacheable;
import org.springframework.stereotype.Service;
import org.springframework.web.server.ResponseStatusException;

@Service
public class DefaultCatalogService implements CatalogService {

    private final TmdbGateway tmdbGateway;
    private final MediaRepository mediaRepository;
    private final CommunityRatingRepository communityRatingRepository;

    public DefaultCatalogService(
            TmdbGateway tmdbGateway,
            ObjectMapper objectMapper,
            MediaRepository mediaRepository,
            CommunityRatingRepository communityRatingRepository
    ) {
        this.tmdbGateway = tmdbGateway;
        this.mediaRepository = mediaRepository;
        this.communityRatingRepository = communityRatingRepository;
    }

    @Override
    @Cacheable(value = "catalogSearch", key = "(#query == null ? '' : #query.trim().toLowerCase()) + ':' + #page")
    public PagedResponse<SearchResultResponse> searchMulti(String query, int page) {
        JsonNode root = tmdbGateway.searchMulti(query, page);
        List<SearchResultResponse> content = new ArrayList<>();
        for (JsonNode item : root.path("results")) {
            String mediaType = text(item, "media_type");
            if ("person".equals(mediaType)) {
                content.add(new SearchResultResponse(
                        "person",
                        intValue(item, "id"),
                        null,
                        text(item, "name"),
                        null,
                        null,
                        text(item, "profile_path"),
                        null,
                        null,
                        null,
                        text(item, "known_for_department")
                ));
                continue;
            }
            if (!"movie".equals(mediaType) && !"tv".equals(mediaType)) {
                continue;
            }
            content.add(new SearchResultResponse(
                    "media",
                    intValue(item, "id"),
                    mediaType,
                    mediaTitle(item, mediaType),
                    releaseYear(item, mediaType),
                    text(item, "poster_path"),
                    null,
                    rating10(item),
                    communityScore100(item),
                    intValue(item, "vote_count"),
                    null
            ));
        }
        return pageOf(root, content);
    }

    @Override
    @Cacheable(value = "catalogTrending", key = "#mediaType + ':' + #window + ':' + #page")
    public PagedResponse<MediaSummaryResponse> getTrending(String mediaType, String window, int page) {
        validateMediaType(mediaType);
        JsonNode root = tmdbGateway.getTrending(mediaType, window, page);
        Map<Integer, String> genres = genreMap(mediaType);
        List<MediaSummaryResponse> content = mapMediaSummaries(root.path("results"), mediaType, genres);
        return pageOf(root, content);
    }

    @Override
    @Cacheable(value = "catalogDiscover", key = "#mediaType + ':' + (#sort == null ? '' : #sort) + ':' + (#genre == null ? '' : #genre) + ':' + (#year == null ? '' : #year) + ':' + #page")
    public PagedResponse<MediaSummaryResponse> discover(String mediaType, String sort, Integer genre, Integer year, int page) {
        validateMediaType(mediaType);
        JsonNode root = tmdbGateway.discover(mediaType, sort, genre, year, page);
        Map<Integer, String> genres = genreMap(mediaType);
        List<MediaSummaryResponse> content = mapMediaSummaries(root.path("results"), mediaType, genres);
        return pageOf(root, content);
    }

    @Override
    @Cacheable(value = "catalogMediaDetail", key = "#mediaType + ':' + #tmdbId")
    public MediaDetailResponse getMediaDetail(String mediaType, int tmdbId) {
        validateMediaType(mediaType);
        JsonNode root = tmdbGateway.getMediaDetail(mediaType, tmdbId);
        Optional<MediaEntity> localMedia = mediaRepository.findByMediaTypeAndTmdbId(MediaKind.fromString(mediaType), tmdbId);
        CommunityRatingRepository.RatingStats mediaStats = localMedia
                .map(media -> communityRatingRepository.forMedia(media.getId()))
                .orElseGet(CommunityRatingRepository.RatingStats::empty);
        Map<Integer, CommunityRatingRepository.RatingStats> seasonStats = localMedia
                .map(media -> communityRatingRepository.forSeasons(media.getId()))
                .orElseGet(Map::of);
        List<MediaSeasonResponse> normalSeasons = seasons(root.path("seasons"), seasonStats, false);
        MediaSeasonResponse specials = "tv".equals(mediaType)
                ? seasonByNumber(root.path("seasons"), 0, CommunityRatingRepository.RatingStats.empty())
                : null;
        MediaSummaryResponse nextMovie = "movie".equals(mediaType) ? nextLaterMovie(root) : null;
        return new MediaDetailResponse(
                intValue(root, "id"),
                mediaType,
                mediaTitle(root, mediaType),
                "movie".equals(mediaType) ? text(root, "original_title") : text(root, "original_name"),
                text(root, "overview"),
                text(root, "status"),
                mediaReleaseDate(root, mediaType),
                names(root.path("genres"), "name"),
                runtime(root, mediaType),
                "tv".equals(mediaType) ? intValue(root, "number_of_seasons") : 0,
                "tv".equals(mediaType) ? intValue(root, "number_of_episodes") : 1,
                networkOrStudio(root, mediaType),
                country(root, mediaType),
                certification(root, mediaType),
                text(root, "poster_path"),
                text(root, "backdrop_path"),
                rating10(root),
                communityScore100(root),
                intValue(root, "vote_count"),
                mediaStats.rating10(),
                mediaStats.ratingCount(),
                cast(root.path("credits").path("cast")),
                tags(root.path("keywords"), mediaType),
                normalSeasons,
                "main",
                null,
                specials,
                nextMovie
        );
    }

    @Override
    @Cacheable(value = "catalogSpecialsDetail", key = "#tmdbId")
    public MediaDetailResponse getSpecialsDetail(int tmdbId) {
        JsonNode root = tmdbGateway.getMediaDetail("tv", tmdbId);
        Optional<MediaEntity> localMedia = mediaRepository.findByMediaTypeAndTmdbIdAndMediaVariant(
                MediaKind.tv,
                tmdbId,
                MediaVariant.specials
        );
        CommunityRatingRepository.RatingStats mediaStats = localMedia
                .map(media -> communityRatingRepository.forMedia(media.getId()))
                .orElseGet(CommunityRatingRepository.RatingStats::empty);
        MediaSeasonResponse specialSeason = seasonByNumber(
                root.path("seasons"),
                0,
                CommunityRatingRepository.RatingStats.empty()
        );
        if (specialSeason == null) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "Specials not found");
        }
        String parentTitle = mediaTitle(root, "tv");
        String title = parentTitle + ": Specials";
        String specialPoster = specialSeason.posterPath() == null || specialSeason.posterPath().isBlank()
                ? text(root, "poster_path")
                : specialSeason.posterPath();
        Double specialRating = specialSeason.rating10() == null ? rating10(root) : specialSeason.rating10();
        return new MediaDetailResponse(
                intValue(root, "id"),
                "tv",
                title,
                title,
                text(root, "overview"),
                text(root, "status"),
                specialSeason.airDate(),
                names(root.path("genres"), "name"),
                runtime(root, "tv"),
                1,
                specialSeason.episodeCount(),
                networkOrStudio(root, "tv"),
                country(root, "tv"),
                certification(root, "tv"),
                specialPoster,
                text(root, "backdrop_path"),
                specialRating,
                specialRating == null ? null : (int) Math.round(specialRating * 10.0),
                intValue(root, "vote_count"),
                mediaStats.rating10(),
                mediaStats.ratingCount(),
                cast(root.path("credits").path("cast")),
                tags(root.path("keywords"), "tv"),
                List.of(specialSeason),
                "specials",
                parentTitle,
                null,
                null
        );
    }

    @Override
    @Cacheable(value = "catalogSeasonEpisodes", key = "#mediaType + ':' + #tmdbId + ':' + #seasonNumber")
    public List<SeasonEpisodeResponse> getSeasonEpisodes(String mediaType, int tmdbId, int seasonNumber) {
        if (!"tv".equals(mediaType)) {
            throw new IllegalArgumentException("Episodes are only available for TV media");
        }
        JsonNode root = tmdbGateway.getSeasonDetail(tmdbId, seasonNumber);
        List<SeasonEpisodeResponse> episodes = new ArrayList<>();
        for (JsonNode item : root.path("episodes")) {
            episodes.add(new SeasonEpisodeResponse(
                    intValue(item, "id"),
                    intValue(item, "episode_number"),
                    text(item, "name"),
                    text(item, "air_date"),
                    intValue(item, "runtime"),
                    rating10(item),
                    text(item, "still_path"),
                    text(item, "episode_type")
            ));
        }
        return episodes;
    }

    @Override
    @Cacheable(value = "catalogSeasonEpisode", key = "#mediaType + ':' + #tmdbId + ':' + #seasonNumber + ':' + #episodeNumber")
    public EpisodeDetailResponse getSeasonEpisode(String mediaType, int tmdbId, int seasonNumber, int episodeNumber) {
        if (!"tv".equals(mediaType)) {
            throw new IllegalArgumentException("Episodes are only available for TV media");
        }
        JsonNode root = tmdbGateway.getSeasonDetail(tmdbId, seasonNumber);
        for (JsonNode item : root.path("episodes")) {
            if (intValue(item, "episode_number") == episodeNumber) {
                return new EpisodeDetailResponse(
                        intValue(item, "id"),
                        seasonNumber,
                        episodeNumber,
                        text(item, "name"),
                        text(item, "overview"),
                        text(item, "air_date"),
                        intValue(item, "runtime"),
                        rating10(item),
                        text(item, "still_path"),
                        text(item, "episode_type")
                );
            }
        }
        throw new org.springframework.web.server.ResponseStatusException(
                org.springframework.http.HttpStatus.NOT_FOUND,
                "Episode not found"
        );
    }

    @Override
    @Cacheable(value = "catalogPersonDetail", key = "#personId")
    public PersonDetailResponse getPersonDetail(int personId) {
        JsonNode root = tmdbGateway.getPersonDetail(personId);
        List<PersonCreditResponse> credits = new ArrayList<>();
        for (JsonNode item : root.path("combined_credits").path("cast")) {
            String mediaType = text(item, "media_type");
            if (!"movie".equals(mediaType) && !"tv".equals(mediaType)) {
                continue;
            }
            credits.add(new PersonCreditResponse(
                    intValue(item, "id"),
                    mediaType,
                    mediaTitle(item, mediaType),
                    releaseYear(item, mediaType),
                    text(item, "poster_path"),
                    rating10(item),
                    communityScore100(item)
            ));
        }
        return new PersonDetailResponse(
                intValue(root, "id"),
                text(root, "name"),
                text(root, "profile_path"),
                text(root, "known_for_department"),
                text(root, "biography"),
                credits
        );
    }

    private List<MediaSummaryResponse> mapMediaSummaries(JsonNode results, String defaultMediaType, Map<Integer, String> genreMap) {
        List<MediaSummaryResponse> content = new ArrayList<>();
        for (JsonNode item : results) {
            String mediaType = text(item, "media_type");
            if (mediaType == null || mediaType.isBlank()) {
                mediaType = defaultMediaType;
            }
            content.add(new MediaSummaryResponse(
                    intValue(item, "id"),
                    mediaType,
                    mediaTitle(item, mediaType),
                    releaseYear(item, mediaType),
                    text(item, "poster_path"),
                    text(item, "backdrop_path"),
                    genreNames(item.path("genre_ids"), genreMap),
                    rating10(item),
                    communityScore100(item),
                    intValue(item, "vote_count")
            ));
        }
        return content;
    }

    private Map<Integer, String> genreMap(String mediaType) {
        JsonNode root = tmdbGateway.getGenres(mediaType);
        if (root == null || root.isMissingNode()) {
            return Collections.emptyMap();
        }
        Map<Integer, String> genres = new LinkedHashMap<>();
        for (JsonNode item : root.path("genres")) {
            genres.put(intValue(item, "id"), text(item, "name"));
        }
        return genres;
    }

    private List<String> genreNames(JsonNode ids, Map<Integer, String> genreMap) {
        if (ids == null || !ids.isArray()) {
            return List.of();
        }
        List<String> names = new ArrayList<>();
        for (JsonNode id : ids) {
            String name = genreMap.get(id.asInt());
            if (name != null) {
                names.add(name);
            }
        }
        return names;
    }

    private List<MediaCastResponse> cast(JsonNode castNode) {
        if (castNode == null || !castNode.isArray()) {
            return List.of();
        }
        List<MediaCastResponse> cast = new ArrayList<>();
        int count = 0;
        for (JsonNode item : castNode) {
            cast.add(new MediaCastResponse(
                    intValue(item, "id"),
                    text(item, "name"),
                    text(item, "character"),
                    text(item, "profile_path")
            ));
            count++;
            if (count == 12) {
                break;
            }
        }
        return cast;
    }

    private List<String> tags(JsonNode keywordsNode, String mediaType) {
        JsonNode results = "movie".equals(mediaType) ? keywordsNode.path("keywords") : keywordsNode.path("results");
        return names(results, "name");
    }

    private List<MediaSeasonResponse> seasons(
            JsonNode seasonsNode,
            Map<Integer, CommunityRatingRepository.RatingStats> seasonStats,
            boolean includeSpecials
    ) {
        if (seasonsNode == null || !seasonsNode.isArray()) {
            return List.of();
        }
        List<MediaSeasonResponse> seasons = new ArrayList<>();
        for (JsonNode item : seasonsNode) {
            int seasonNumber = intValue(item, "season_number");
            if (seasonNumber < 0 || (!includeSpecials && seasonNumber == 0)) {
                continue;
            }
            CommunityRatingRepository.RatingStats stats = seasonStats.getOrDefault(
                    seasonNumber,
                    CommunityRatingRepository.RatingStats.empty()
            );
            seasons.add(new MediaSeasonResponse(
                    seasonNumber,
                    text(item, "name"),
                    intValue(item, "episode_count"),
                    text(item, "poster_path"),
                    seasonRating10(item),
                    stats.rating10(),
                    stats.ratingCount(),
                    text(item, "air_date")
            ));
        }
        return seasons;
    }

    private MediaSeasonResponse seasonByNumber(
            JsonNode seasonsNode,
            int requestedSeasonNumber,
            CommunityRatingRepository.RatingStats stats
    ) {
        if (seasonsNode == null || !seasonsNode.isArray()) {
            return null;
        }
        for (JsonNode item : seasonsNode) {
            int seasonNumber = intValue(item, "season_number");
            if (seasonNumber != requestedSeasonNumber) {
                continue;
            }
            return new MediaSeasonResponse(
                    seasonNumber,
                    text(item, "name"),
                    intValue(item, "episode_count"),
                    text(item, "poster_path"),
                    seasonRating10(item),
                    stats.rating10(),
                    stats.ratingCount(),
                    text(item, "air_date")
            );
        }
        return null;
    }

    private MediaSummaryResponse nextLaterMovie(JsonNode movieRoot) {
        int currentMovieId = intValue(movieRoot, "id");
        int collectionId = intValue(movieRoot.path("belongs_to_collection"), "id");
        LocalDate currentReleaseDate = releaseDate(movieRoot, "movie");
        if (currentMovieId <= 0 || collectionId <= 0 || currentReleaseDate == null) {
            return null;
        }

        JsonNode collectionRoot;
        try {
            collectionRoot = tmdbGateway.getCollectionDetail(collectionId);
        } catch (RuntimeException exception) {
            return null;
        }

        JsonNode parts = collectionRoot == null ? null : collectionRoot.path("parts");
        if (parts == null || !parts.isArray()) {
            return null;
        }

        JsonNode next = null;
        LocalDate nextReleaseDate = null;
        for (JsonNode part : parts) {
            int partId = intValue(part, "id");
            if (partId <= 0 || partId == currentMovieId) {
                continue;
            }
            LocalDate partReleaseDate = releaseDate(part, "movie");
            if (partReleaseDate == null || !partReleaseDate.isAfter(currentReleaseDate)) {
                continue;
            }
            if (nextReleaseDate == null || partReleaseDate.isBefore(nextReleaseDate)) {
                next = part;
                nextReleaseDate = partReleaseDate;
            }
        }

        if (next == null) {
            return null;
        }

        return new MediaSummaryResponse(
                intValue(next, "id"),
                "movie",
                mediaTitle(next, "movie"),
                nextReleaseDate.getYear(),
                text(next, "poster_path"),
                text(next, "backdrop_path"),
                List.of(),
                rating10(next),
                communityScore100(next),
                intValue(next, "vote_count")
        );
    }

    private String certification(JsonNode root, String mediaType) {
        if ("movie".equals(mediaType)) {
            JsonNode results = root.path("release_dates").path("results");
            String us = firstMatching(results, "iso_3166_1", "US", "release_dates", "certification");
            return us != null ? us : firstNested(results, "release_dates", "certification");
        }
        JsonNode ratings = root.path("content_ratings").path("results");
        String us = firstMatchingSimple(ratings, "iso_3166_1", "US", "rating");
        return us != null ? us : firstSimple(ratings, "rating");
    }

    private String networkOrStudio(JsonNode root, String mediaType) {
        if ("movie".equals(mediaType)) {
            return firstSimple(root.path("production_companies"), "name");
        }
        return firstSimple(root.path("networks"), "name");
    }

    private String country(JsonNode root, String mediaType) {
        if ("movie".equals(mediaType)) {
            return firstSimple(root.path("production_countries"), "name");
        }
        JsonNode countries = root.path("origin_country");
        return countries.isArray() && !countries.isEmpty() ? countries.get(0).asText() : null;
    }

    private int runtime(JsonNode root, String mediaType) {
        if ("movie".equals(mediaType)) {
            return intValue(root, "runtime");
        }
        JsonNode runtimes = root.path("episode_run_time");
        return runtimes.isArray() && !runtimes.isEmpty() ? runtimes.get(0).asInt() : 0;
    }

    private String mediaTitle(JsonNode node, String mediaType) {
        return "movie".equals(mediaType) ? text(node, "title") : text(node, "name");
    }

    private Integer releaseYear(JsonNode node, String mediaType) {
        String rawDate = "movie".equals(mediaType) ? text(node, "release_date") : text(node, "first_air_date");
        if (rawDate == null || rawDate.length() < 4) {
            return null;
        }
        return Integer.parseInt(rawDate.substring(0, 4));
    }

    private String mediaReleaseDate(JsonNode node, String mediaType) {
        return "movie".equals(mediaType) ? text(node, "release_date") : text(node, "first_air_date");
    }

    private LocalDate releaseDate(JsonNode node, String mediaType) {
        String rawDate = mediaReleaseDate(node, mediaType);
        if (rawDate == null || rawDate.isBlank()) {
            return null;
        }
        try {
            return LocalDate.parse(rawDate);
        } catch (DateTimeParseException exception) {
            return null;
        }
    }

    private Double rating10(JsonNode node) {
        JsonNode value = node.path("vote_average");
        return value.isNumber() ? value.doubleValue() : null;
    }

    private Double seasonRating10(JsonNode node) {
        JsonNode value = node.path("vote_average");
        return value.isNumber() && value.doubleValue() > 0 ? value.doubleValue() : null;
    }

    private Integer communityScore100(JsonNode node) {
        JsonNode value = node.path("vote_average");
        return value.isNumber() ? (int) Math.round(value.doubleValue() * 10.0) : null;
    }

    private List<String> names(JsonNode arrayNode, String fieldName) {
        if (arrayNode == null || !arrayNode.isArray()) {
            return List.of();
        }
        List<String> values = new ArrayList<>();
        for (JsonNode item : arrayNode) {
            String value = text(item, fieldName);
            if (value != null && !value.isBlank()) {
                values.add(value);
            }
        }
        return values;
    }

    private String firstSimple(JsonNode arrayNode, String fieldName) {
        if (arrayNode == null || !arrayNode.isArray()) {
            return null;
        }
        for (JsonNode item : arrayNode) {
            String value = text(item, fieldName);
            if (value != null && !value.isBlank()) {
                return value;
            }
        }
        return null;
    }

    private String firstMatchingSimple(JsonNode arrayNode, String matchField, String expected, String valueField) {
        if (arrayNode == null || !arrayNode.isArray()) {
            return null;
        }
        for (JsonNode item : arrayNode) {
            if (expected.equals(text(item, matchField))) {
                String value = text(item, valueField);
                if (value != null && !value.isBlank()) {
                    return value;
                }
            }
        }
        return null;
    }

    private String firstMatching(JsonNode arrayNode, String matchField, String expected, String nestedArrayField, String valueField) {
        if (arrayNode == null || !arrayNode.isArray()) {
            return null;
        }
        for (JsonNode item : arrayNode) {
            if (expected.equals(text(item, matchField))) {
                JsonNode nested = item.path(nestedArrayField);
                if (nested.isArray()) {
                    for (JsonNode nestedItem : nested) {
                        String value = text(nestedItem, valueField);
                        if (value != null && !value.isBlank()) {
                            return value;
                        }
                    }
                }
            }
        }
        return null;
    }

    private String firstNested(JsonNode arrayNode, String nestedArrayField, String valueField) {
        if (arrayNode == null || !arrayNode.isArray()) {
            return null;
        }
        for (JsonNode item : arrayNode) {
            JsonNode nested = item.path(nestedArrayField);
            if (!nested.isArray()) {
                continue;
            }
            for (JsonNode nestedItem : nested) {
                String value = text(nestedItem, valueField);
                if (value != null && !value.isBlank()) {
                    return value;
                }
            }
        }
        return null;
    }

    private <T> PagedResponse<T> pageOf(JsonNode root, List<T> content) {
        int page = intValue(root, "page");
        int totalPages = intValue(root, "total_pages");
        long totalResults = longValue(root, "total_results");
        return new PagedResponse(content, page, content.size(), totalResults, totalPages, page >= totalPages);
    }

    private void validateMediaType(String mediaType) {
        if (!"movie".equals(mediaType) && !"tv".equals(mediaType)) {
            throw new IllegalArgumentException("Unsupported mediaType: " + mediaType);
        }
    }

    private String text(JsonNode node, String fieldName) {
        JsonNode value = node.path(fieldName);
        return value.isMissingNode() || value.isNull() ? null : value.asText();
    }

    private int intValue(JsonNode node, String fieldName) {
        JsonNode value = node.path(fieldName);
        return value.isNumber() ? value.asInt() : 0;
    }

    private long longValue(JsonNode node, String fieldName) {
        JsonNode value = node.path(fieldName);
        return value.isNumber() ? value.asLong() : 0L;
    }
}
