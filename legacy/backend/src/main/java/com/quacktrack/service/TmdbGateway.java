package com.quacktrack.service;

import tools.jackson.databind.JsonNode;

public interface TmdbGateway {

    JsonNode searchMulti(String query, int page);

    JsonNode getTrending(String mediaType, String window, int page);

    JsonNode discover(String mediaType, String sort, Integer genre, Integer year, int page);

    JsonNode getMediaDetail(String mediaType, int tmdbId);

    JsonNode getCollectionDetail(int collectionId);

    JsonNode getSeasonDetail(int tmdbId, int seasonNumber);

    JsonNode getPersonDetail(int personId);

    JsonNode getGenres(String mediaType);
}
