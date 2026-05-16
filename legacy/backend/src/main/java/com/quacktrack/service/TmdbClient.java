package com.quacktrack.service;

import tools.jackson.databind.JsonNode;
import com.quacktrack.config.TmdbProperties;
import com.quacktrack.exception.UpstreamApiException;
import java.net.URI;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.http.HttpEntity;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.stereotype.Component;
import org.springframework.util.LinkedMultiValueMap;
import org.springframework.util.MultiValueMap;
import org.springframework.web.client.HttpStatusCodeException;
import org.springframework.web.client.RestTemplate;
import org.springframework.web.util.UriComponentsBuilder;

@Component
public class TmdbClient implements TmdbGateway {

    private static final Logger log = LoggerFactory.getLogger(TmdbClient.class);

    private final RestTemplate restTemplate;
    private final TmdbProperties properties;

    public TmdbClient(RestTemplate restTemplate, TmdbProperties properties) {
        this.restTemplate = restTemplate;
        this.properties = properties;
    }

    @Override
    public JsonNode searchMulti(String query, int page) {
        MultiValueMap<String, String> params = baseParams(page);
        params.add("query", query);
        return get("/search/multi", params);
    }

    @Override
    public JsonNode getTrending(String mediaType, String window, int page) {
        MultiValueMap<String, String> params = baseParams(page);
        return get("/trending/" + mediaType + "/" + window, params);
    }

    @Override
    public JsonNode discover(String mediaType, String sort, Integer genre, Integer year, int page) {
        MultiValueMap<String, String> params = baseParams(page);
        params.add("sort_by", sort == null || sort.isBlank() ? "popularity.desc" : sort);
        if (genre != null) {
            params.add("with_genres", String.valueOf(genre));
        }
        if (year != null) {
            params.add("movie".equals(mediaType) ? "primary_release_year" : "first_air_date_year", String.valueOf(year));
        }
        return get("/discover/" + mediaType, params);
    }

    @Override
    public JsonNode getMediaDetail(String mediaType, int tmdbId) {
        MultiValueMap<String, String> params = baseParams(null);
        if ("movie".equals(mediaType)) {
            params.add("append_to_response", "credits,keywords,release_dates");
            return get("/movie/" + tmdbId, params);
        }
        params.add("append_to_response", "credits,keywords,content_ratings");
        return get("/tv/" + tmdbId, params);
    }

    @Override
    public JsonNode getCollectionDetail(int collectionId) {
        return get("/collection/" + collectionId, baseParams(null));
    }

    @Override
    public JsonNode getSeasonDetail(int tmdbId, int seasonNumber) {
        return get("/tv/" + tmdbId + "/season/" + seasonNumber, baseParams(null));
    }

    @Override
    public JsonNode getPersonDetail(int personId) {
        MultiValueMap<String, String> params = baseParams(null);
        params.add("append_to_response", "combined_credits");
        return get("/person/" + personId, params);
    }

    @Override
    public JsonNode getGenres(String mediaType) {
        return get("/genre/" + mediaType + "/list", baseParams(null));
    }

    private JsonNode get(String path, MultiValueMap<String, String> params) {
        if (properties.readAccessToken() == null || properties.readAccessToken().isBlank()) {
            throw new IllegalArgumentException("TMDB read access token is not configured");
        }

        URI uri = UriComponentsBuilder.fromUriString(properties.baseUrl())
                .path(path)
                .queryParams(params)
                .encode()
                .build()
                .toUri();

        HttpHeaders headers = new HttpHeaders();
        headers.setBearerAuth(properties.readAccessToken());
        headers.setAccept(java.util.List.of(MediaType.APPLICATION_JSON));

        long started = System.nanoTime();
        try {
            ResponseEntity<JsonNode> response = restTemplate.exchange(
                    uri,
                    HttpMethod.GET,
                    new HttpEntity<>(headers),
                    JsonNode.class
            );
            logTmdbTiming(path, started, response.getStatusCode().value());
            return response.getBody();
        } catch (HttpStatusCodeException exception) {
            logTmdbTiming(path, started, exception.getStatusCode().value());
            HttpStatus status = HttpStatus.resolve(exception.getStatusCode().value());
            throw new UpstreamApiException(
                    status == null ? HttpStatus.BAD_GATEWAY : status,
                    "TMDB request failed: " + exception.getStatusText()
            );
        }
    }

    private void logTmdbTiming(String path, long started, int status) {
        long elapsedMillis = java.time.Duration.ofNanos(System.nanoTime() - started).toMillis();
        if (elapsedMillis >= 750) {
            log.warn("Slow TMDB call path={} status={} durationMs={}", path, status, elapsedMillis);
        } else {
            log.debug("TMDB call path={} status={} durationMs={}", path, status, elapsedMillis);
        }
    }

    private MultiValueMap<String, String> baseParams(Integer page) {
        LinkedMultiValueMap<String, String> params = new LinkedMultiValueMap<>();
        params.add("language", properties.language());
        if (page != null) {
            params.add("page", String.valueOf(page));
        }
        return params;
    }
}
