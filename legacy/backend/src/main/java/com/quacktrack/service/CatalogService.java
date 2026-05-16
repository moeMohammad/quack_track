package com.quacktrack.service;

import com.quacktrack.dto.response.MediaDetailResponse;
import com.quacktrack.dto.response.MediaSummaryResponse;
import com.quacktrack.dto.response.EpisodeDetailResponse;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.dto.response.PersonDetailResponse;
import com.quacktrack.dto.response.SearchResultResponse;
import com.quacktrack.dto.response.SeasonEpisodeResponse;
import java.util.List;

public interface CatalogService {

    PagedResponse<SearchResultResponse> searchMulti(String query, int page);

    PagedResponse<MediaSummaryResponse> getTrending(String mediaType, String window, int page);

    PagedResponse<MediaSummaryResponse> discover(String mediaType, String sort, Integer genre, Integer year, int page);

    MediaDetailResponse getMediaDetail(String mediaType, int tmdbId);

    MediaDetailResponse getSpecialsDetail(int tmdbId);

    List<SeasonEpisodeResponse> getSeasonEpisodes(String mediaType, int tmdbId, int seasonNumber);

    EpisodeDetailResponse getSeasonEpisode(String mediaType, int tmdbId, int seasonNumber, int episodeNumber);

    PersonDetailResponse getPersonDetail(int personId);
}
